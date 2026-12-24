package machine

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
)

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

func (s *shims) strncmp() error {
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
	for offset := uint64(0); offset < length; {
		if left > math.MaxUint64-offset || right > math.MaxUint64-offset {
			return errors.New("string comparison address overflows")
		}
		leftAddress := left + offset
		rightAddress := right + offset
		chunk := min(
			length-offset,
			pageSize-leftAddress%pageSize,
			pageSize-rightAddress%pageSize,
		)
		a, err := s.engine.MemRead(leftAddress, chunk)
		if err != nil {
			return fmt.Errorf("read left memory page: %w", err)
		}
		b, err := s.engine.MemRead(rightAddress, chunk)
		if err != nil {
			return fmt.Errorf("read right memory page: %w", err)
		}
		for index := range a {
			if a[index] != b[index] {
				return s.setResult(uint64(int64(int(a[index]) - int(b[index]))))
			}
			if a[index] == 0 {
				return s.setResult(0)
			}
		}
		offset += chunk
	}
	return s.setResult(0)
}

func (s *shims) strlen() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	value, err := s.readCString(address)
	if err != nil {
		return err
	}
	return s.setResult(uint64(len(value)))
}
