package unicorn

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

// MemoryCheckpoint records the original contents of pages modified after the
// checkpoint begins. Restore rolls those pages back and ends the checkpoint.
type MemoryCheckpoint struct {
	engine   *Engine
	pageSize uint64
	hook     *Hook

	mu     sync.Mutex
	pages  map[uint64][]byte
	fault  error
	active bool
}

// BeginMemoryCheckpoint starts a copy-on-write journal for guest and host
// writes without copying untouched emulator memory.
func (e *Engine) BeginMemoryCheckpoint(pageSize uint64) (*MemoryCheckpoint, error) {
	if e == nil {
		return nil, errors.New("unicorn engine is nil")
	}
	if pageSize == 0 || pageSize&(pageSize-1) != 0 {
		return nil, errors.New("unicorn checkpoint page size must be a power of two")
	}
	checkpoint := &MemoryCheckpoint{
		engine:   e,
		pageSize: pageSize,
		pages:    make(map[uint64][]byte),
		active:   true,
	}
	e.checkpointMu.Lock()
	if e.checkpoint != nil {
		e.checkpointMu.Unlock()
		return nil, errors.New("unicorn memory checkpoint is already active")
	}
	e.checkpoint = checkpoint
	e.checkpointMu.Unlock()
	hook, err := e.AddMemoryWriteHook(1, 0, func(address uint64, size int32, _ int64) {
		if size <= 0 {
			return
		}
		if captureErr := checkpoint.capture(address, uint64(size)); captureErr != nil {
			checkpoint.mu.Lock()
			checkpoint.fault = errors.Join(checkpoint.fault, captureErr)
			checkpoint.mu.Unlock()
		}
	})
	if err != nil {
		e.checkpointMu.Lock()
		if e.checkpoint == checkpoint {
			e.checkpoint = nil
		}
		e.checkpointMu.Unlock()
		return nil, fmt.Errorf("install Unicorn memory checkpoint: %w", err)
	}
	checkpoint.hook = hook
	return checkpoint, nil
}

func (c *MemoryCheckpoint) capture(address, size uint64) error {
	if c == nil || size == 0 {
		return nil
	}
	if address > ^uint64(0)-(size-1) {
		return errors.New("unicorn checkpoint write range overflows")
	}
	first := address &^ (c.pageSize - 1)
	last := (address + size - 1) &^ (c.pageSize - 1)
	for page := first; ; page += c.pageSize {
		c.mu.Lock()
		if !c.active {
			c.mu.Unlock()
			return nil
		}
		_, exists := c.pages[page]
		c.mu.Unlock()
		if !exists {
			data, err := c.engine.MemRead(page, c.pageSize)
			if err != nil {
				return fmt.Errorf("capture Unicorn page at %#x: %w", page, err)
			}
			c.mu.Lock()
			if c.active {
				if _, exists := c.pages[page]; !exists {
					c.pages[page] = data
				}
			}
			c.mu.Unlock()
		}
		if page == last {
			break
		}
	}
	return nil
}

// Restore ends the checkpoint and restores every modified page.
func (c *MemoryCheckpoint) Restore() error {
	if c == nil || c.engine == nil {
		return errors.New("unicorn memory checkpoint is unavailable")
	}
	engine := c.engine
	pages, fault, err := c.end()
	if err != nil {
		return err
	}
	if fault != nil {
		return fault
	}
	addresses := make([]uint64, 0, len(pages))
	for address := range pages {
		addresses = append(addresses, address)
	}
	slices.Sort(addresses)
	for _, address := range addresses {
		if err := engine.MemWrite(address, pages[address]); err != nil {
			return fmt.Errorf("restore Unicorn page at %#x: %w", address, err)
		}
	}
	return nil
}

// Discard ends the checkpoint without restoring modified pages.
func (c *MemoryCheckpoint) Discard() error {
	if c == nil || c.engine == nil {
		return nil
	}
	_, fault, err := c.end()
	return errors.Join(fault, err)
}

func (c *MemoryCheckpoint) end() (map[uint64][]byte, error, error) {
	c.engine.checkpointMu.Lock()
	if c.engine.checkpoint == c {
		c.engine.checkpoint = nil
	}
	c.engine.checkpointMu.Unlock()
	var closeErr error
	if c.hook != nil {
		closeErr = c.hook.Close()
		c.hook = nil
	}
	c.mu.Lock()
	c.active = false
	pages := c.pages
	fault := c.fault
	c.pages = nil
	c.mu.Unlock()
	c.engine = nil
	return pages, fault, closeErr
}
