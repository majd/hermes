package machine

import (
	"bytes"
	"errors"
	"fmt"
	"math"
)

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

func (s *shims) strnlen() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	limit, err := s.argument(1)
	if err != nil {
		return err
	}
	if limit > maxGuestTransfer {
		return fmt.Errorf("string length limit %d exceeds maximum", limit)
	}
	for offset := uint64(0); offset < limit; {
		chunk := min(limit-offset, pageSize-(address+offset)%pageSize)
		data, err := s.engine.MemRead(address+offset, chunk)
		if err != nil {
			return fmt.Errorf("read bounded guest string: %w", err)
		}
		if index := bytes.IndexByte(data, 0); index >= 0 {
			return s.setResult(offset + uint64(index))
		}
		offset += chunk
	}
	return s.setResult(limit)
}
