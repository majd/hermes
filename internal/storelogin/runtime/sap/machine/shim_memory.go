package machine

import (
	"errors"
	"fmt"
	"math"
)

const maxGuestTransfer = uint64(64 << 20)

func (s *shims) registerMemoryServices() error {
	services := []struct {
		names   []string
		handler shimHandler
	}{
		{[]string{"_malloc", "_IOMalloc", "_IOMallocData"}, s.malloc},
		{[]string{"_IOMallocAligned"}, s.mallocAligned},
		{[]string{"_IOMallocTypeImpl"}, s.mallocTyped},
		{[]string{"_IOMallocTypeVarImpl", "_OSObject_typed_operator_new"}, s.mallocTypedVariable},
		{[]string{"_IOLockAlloc", "_IORWLockAlloc"}, s.mallocLock},
		{[]string{"_malloc_good_size"}, s.mallocGoodSize},
		{[]string{"_malloc_size"}, s.mallocSize},
		{[]string{"_calloc"}, s.calloc},
		{[]string{"_realloc", "_reallocf"}, s.realloc},
		{[]string{"_free", "_IOFree", "_IOFreeAligned", "_IOFreeData", "_IOLockFree", "_IORWLockFree", "_OSObject_typed_operator_delete"}, s.free},
		{[]string{"_IOFreeTypeImpl", "_IOFreeTypeVarImpl"}, s.freeTyped},
		{[]string{"_mmap"}, s.mmap},
		{[]string{"_munmap"}, s.munmap},
		{[]string{"_vm_allocate"}, s.vmAllocate},
		{[]string{"_vm_deallocate"}, s.vmDeallocate},
		{[]string{"_memcpy", "_memmove"}, s.memmove},
		{[]string{"_memset"}, s.memset},
		{[]string{"___bzero"}, s.bzero},
		{[]string{"___memcpy_chk"}, s.checkedMemcpy},
		{[]string{"___memset_chk"}, s.checkedMemset},
		{[]string{"_memcmp"}, s.memcmp},
		{[]string{"_strcmp"}, s.strcmp},
		{[]string{"_strncmp"}, s.strncmp},
		{[]string{"_strlen"}, s.strlen},
		{[]string{"_strnlen"}, s.strnlen},
	}
	for _, service := range services {
		if err := s.addAliases(service.names, service.handler); err != nil {
			return fmt.Errorf("clear allocated guest memory: %w", err)
		}
	}
	return nil
}

func (s *shims) malloc() error {
	size, err := s.argument(0)
	if err != nil {
		return fmt.Errorf("write reallocated guest memory: %w", err)
	}
	address, err := s.allocate(size)
	if err != nil {
		return err
	}
	return s.setResult(address)
}

func (s *shims) mallocAligned() error {
	size, err := s.argument(0)
	if err != nil {
		return err
	}
	alignment, err := s.argument(1)
	if err != nil {
		return err
	}
	if alignment == 0 || alignment&(alignment-1) != 0 {
		return fmt.Errorf("invalid allocation alignment %#x", alignment)
	}
	address, err := s.allocateAligned(size, alignment)
	if err != nil {
		return err
	}
	return s.setResult(address)
}

func (s *shims) mallocTyped() error {
	view, err := s.argument(0)
	if err != nil {
		return err
	}
	size, err := s.readUint32(view + 44)
	if err != nil {
		return fmt.Errorf("read typed allocation size: %w", err)
	}
	address, err := s.allocate(uint64(size & 0x00ff_ffff))
	if err != nil {
		return err
	}
	return s.setResult(address)
}

func (s *shims) mallocTypedVariable() error {
	size, err := s.argument(1)
	if err != nil {
		return err
	}
	address, err := s.allocate(size)
	if err != nil {
		return err
	}
	return s.setResult(address)
}

func (s *shims) mallocLock() error {
	address, err := s.allocate(8)
	if err != nil {
		return err
	}
	if err := s.engine.MemWrite(address, make([]byte, 8)); err != nil {
		return fmt.Errorf("initialize malloc lock: %w", err)
	}
	return s.setResult(address)
}

func (s *shims) freeTyped() error {
	address, err := s.argument(1)
	if err != nil {
		return err
	}
	if address != 0 {
		if err := s.release(address); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) mallocGoodSize() error {
	size, err := s.argument(0)
	if err != nil {
		return err
	}
	return s.setResult(align(max(size, 1), 16))
}

func (s *shims) mallocSize() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	allocation, ok := s.allocations[address]
	if !ok {
		return s.setResult(0)
	}
	return s.setResult(allocation.reserved)
}

func (s *shims) calloc() error {
	count, err := s.argument(0)
	if err != nil {
		return err
	}
	size, err := s.argument(1)
	if err != nil {
		return err
	}
	if count != 0 && size > math.MaxUint64/count {
		return errors.New("allocation size overflows")
	}
	total := count * size
	address, err := s.allocate(total)
	if err != nil {
		return err
	}
	if total != 0 {
		if err := s.engine.MemWrite(address, make([]byte, total)); err != nil {
			_ = s.release(address)
			return fmt.Errorf("clear allocated guest memory: %w", err)
		}
	}
	return s.setResult(address)
}

func (s *shims) realloc() error {
	oldAddress, err := s.argument(0)
	if err != nil {
		return fmt.Errorf("write reallocated guest memory: %w", err)
	}
	newSize, err := s.argument(1)
	if err != nil {
		return err
	}
	if oldAddress == 0 {
		address, err := s.allocate(newSize)
		if err != nil {
			return err
		}
		return s.setResult(address)
	}
	oldAllocation, ok := s.allocations[oldAddress]
	if !ok {
		return fmt.Errorf("reallocate unknown pointer %#x", oldAddress)
	}
	if newSize <= oldAllocation.reserved {
		oldAllocation.size = newSize
		s.allocations[oldAddress] = oldAllocation
		return s.setResult(oldAddress)
	}
	newAddress, err := s.allocate(newSize)
	if err != nil {
		return err
	}
	data, err := s.engine.MemRead(oldAddress, oldAllocation.size)
	if err != nil {
		_ = s.release(newAddress)
		return fmt.Errorf("read reallocated guest memory: %w", err)
	}
	if err := s.engine.MemWrite(newAddress, data); err != nil {
		_ = s.release(newAddress)
		return fmt.Errorf("write reallocated guest memory: %w", err)
	}
	if err := s.release(oldAddress); err != nil {
		return err
	}
	return s.setResult(newAddress)
}

func (s *shims) free() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	if address != 0 {
		if err := s.release(address); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) allocate(size uint64) (uint64, error) {
	if size > maxGuestTransfer {
		return 0, fmt.Errorf("allocation size %d exceeds limit", size)
	}
	reserved := align(max(size, 1), 16)
	for index, block := range s.freeBlocks {
		if block.size < reserved {
			continue
		}
		address := block.address
		if block.size == reserved {
			s.freeBlocks = append(s.freeBlocks[:index], s.freeBlocks[index+1:]...)
		} else {
			s.freeBlocks[index].address += reserved
			s.freeBlocks[index].size -= reserved
		}
		s.allocations[address] = guestAllocation{size: size, reserved: reserved}
		return address, nil
	}
	if s.heapCursor > heapSize || reserved > heapSize-s.heapCursor {
		return 0, errors.New("guest heap exhausted")
	}
	address := heapBase + s.heapCursor
	s.heapCursor += reserved
	s.allocations[address] = guestAllocation{size: size, reserved: reserved}
	return address, nil
}

func (s *shims) allocateAligned(size, alignment uint64) (uint64, error) {
	if size > maxGuestTransfer {
		return 0, fmt.Errorf("allocation size %d exceeds limit", size)
	}
	reserved := align(max(size, 1), alignment)
	cursor := align(s.heapCursor, alignment)
	if cursor > heapSize || reserved > heapSize-cursor {
		return 0, errors.New("guest heap exhausted")
	}
	address := heapBase + cursor
	s.heapCursor = cursor + reserved
	s.allocations[address] = guestAllocation{size: size, reserved: reserved}
	return address, nil
}
