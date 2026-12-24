package machine

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
)

func (s *shims) mmap() error {
	length, err := s.argument(1)
	if err != nil {
		return err
	}
	address, err := s.allocateAligned(length, pageSize)
	if err != nil {
		return s.returnMinusOne()
	}
	if err := s.engine.MemWrite(address, make([]byte, length)); err != nil {
		_ = s.release(address)
		return fmt.Errorf("clear mapped guest memory: %w", err)
	}
	return s.setResult(address)
}

func (s *shims) munmap() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	if err := s.release(address); err != nil {
		return s.setResult(math.MaxUint64)
	}
	return s.setResult(0)
}

func (s *shims) vmAllocate() error {
	field, err := s.argument(1)
	if err != nil {
		return err
	}
	size, err := s.argument(2)
	if err != nil {
		return err
	}
	address, err := s.allocateAligned(size, pageSize)
	if err != nil {
		return s.setResult(3) // KERN_NO_SPACE
	}
	if err := s.engine.MemWrite(address, make([]byte, size)); err != nil {
		_ = s.release(address)
		return fmt.Errorf("clear allocated VM memory: %w", err)
	}
	if err := s.writeUint64(field, address); err != nil {
		_ = s.release(address)
		return err
	}
	return s.setResult(0)
}

func (s *shims) vmDeallocate() error {
	address, err := s.argument(1)
	if err != nil {
		return err
	}
	if err := s.release(address); err != nil {
		return s.setResult(1) // KERN_INVALID_ADDRESS
	}
	return s.setResult(0)
}

func (s *shims) release(address uint64) error {
	allocation, ok := s.allocations[address]
	if !ok {
		return fmt.Errorf("free unknown pointer %#x", address)
	}
	if err := s.engine.MemWrite(address, make([]byte, allocation.reserved)); err != nil {
		return fmt.Errorf("clear released guest memory: %w", err)
	}
	delete(s.allocations, address)
	s.freeBlocks = append(s.freeBlocks, freeBlock{address: address, size: allocation.reserved})
	s.coalesceFreeBlocks()
	return nil
}

func (s *shims) coalesceFreeBlocks() {
	sort.Slice(s.freeBlocks, func(left, right int) bool {
		return s.freeBlocks[left].address < s.freeBlocks[right].address
	})
	merged := s.freeBlocks[:0]
	for _, block := range s.freeBlocks {
		last := len(merged) - 1
		if last >= 0 && merged[last].address+merged[last].size == block.address {
			merged[last].size += block.size
			continue
		}
		merged = append(merged, block)
	}
	s.freeBlocks = merged
	for len(s.freeBlocks) != 0 {
		last := len(s.freeBlocks) - 1
		block := s.freeBlocks[last]
		if block.address+block.size != heapBase+s.heapCursor {
			break
		}
		s.heapCursor -= block.size
		s.freeBlocks = s.freeBlocks[:last]
	}
}

func (s *shims) memmove() error {
	destination, err := s.argument(0)
	if err != nil {
		return err
	}
	source, err := s.argument(1)
	if err != nil {
		return err
	}
	length, err := s.argument(2)
	if err != nil {
		return err
	}
	if _, err := checkedSize(length); err != nil {
		return err
	}
	data, err := s.engine.MemRead(source, length)
	if err != nil {
		return fmt.Errorf("read memmove source: %w", err)
	}
	if err := s.engine.MemWrite(destination, data); err != nil {
		return fmt.Errorf("write memmove destination: %w", err)
	}
	return s.setResult(destination)
}

func (s *shims) memset() error {
	destination, err := s.argument(0)
	if err != nil {
		return err
	}
	value, err := s.argument(1)
	if err != nil {
		return err
	}
	length, err := s.argument(2)
	if err != nil {
		return err
	}
	size, err := checkedSize(length)
	if err != nil {
		return err
	}
	if err := s.engine.MemWrite(destination, bytes.Repeat([]byte{byte(value)}, size)); err != nil {
		return fmt.Errorf("write guest memory fill: %w", err)
	}
	return s.setResult(destination)
}

func (s *shims) bzero() error {
	destination, err := s.argument(0)
	if err != nil {
		return err
	}
	length, err := s.argument(1)
	if err != nil {
		return err
	}
	size, err := checkedSize(length)
	if err != nil {
		return err
	}
	if err := s.engine.MemWrite(destination, make([]byte, size)); err != nil {
		return fmt.Errorf("clear guest memory: %w", err)
	}
	return s.setResult(destination)
}

func (s *shims) checkedMemcpy() error {
	length, err := s.argument(2)
	if err != nil {
		return err
	}
	capacity, err := s.argument(3)
	if err != nil {
		return err
	}
	if length > capacity {
		return errors.New("checked copy exceeds destination")
	}
	return s.memmove()
}

func (s *shims) checkedMemset() error {
	length, err := s.argument(2)
	if err != nil {
		return err
	}
	capacity, err := s.argument(3)
	if err != nil {
		return err
	}
	if length > capacity {
		return errors.New("checked fill exceeds destination")
	}
	return s.memset()
}

func (s *shims) memcmp() error {
	left, err := s.argument(0)
	if err != nil {
		return err
	}
	right, err := s.argument(1)
	if err != nil {
		return err
	}
	length, err := s.argument(2)
	if err != nil {
		return err
	}
	if _, err := checkedSize(length); err != nil {
		return err
	}
	a, err := s.engine.MemRead(left, length)
	if err != nil {
		return fmt.Errorf("read left memory operand: %w", err)
	}
	b, err := s.engine.MemRead(right, length)
	if err != nil {
		return fmt.Errorf("read right memory operand: %w", err)
	}
	return s.setResult(uint64(int64(bytes.Compare(a, b))))
}

func (s *shims) strcmp() error {
	left, err := s.argument(0)
	if err != nil {
		return err
	}
	right, err := s.argument(1)
	if err != nil {
		return err
	}
	a, err := s.readCString(left)
	if err != nil {
		return err
	}
	b, err := s.readCString(right)
	if err != nil {
		return err
	}
	return s.setResult(uint64(int64(bytes.Compare([]byte(a), []byte(b)))))
}
