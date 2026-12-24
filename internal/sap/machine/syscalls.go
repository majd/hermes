package machine

import (
	"errors"
	"fmt"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (s *shims) callbackComplete() error {
	if len(s.callbackReturns) == 0 {
		return errors.New("guest callback completion has no return address")
	}
	last := len(s.callbackReturns) - 1
	returnAddress := s.callbackReturns[last]
	s.callbackReturns = s.callbackReturns[:last]
	if err := s.engine.RegWrite(unicorn.RegLR, returnAddress); err != nil {
		return fmt.Errorf("restore guest return register: %w", err)
	}
	return s.setResult(0)
}

func (s *shims) read() error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	buffer, err := s.argument(1)
	if err != nil {
		return err
	}
	requested, err := s.argument(2)
	if err != nil {
		return err
	}
	if descriptor != coreFPFile {
		return s.returnMinusOne()
	}
	size, err := checkedSize(requested)
	if err != nil {
		return err
	}
	remaining := len(s.icxs) - s.icxsOffset
	if size > remaining {
		size = remaining
	}
	if size != 0 {
		if err := s.engine.MemWrite(buffer, s.icxs[s.icxsOffset:s.icxsOffset+size]); err != nil {
			return fmt.Errorf("write guest ICXS data: %w", err)
		}
		s.icxsOffset += size
	}
	return s.setResult(uint64(size))
}

func (s *shims) sysctlbyname() error {
	lengthAddress, err := s.argument(2)
	if err != nil {
		return err
	}
	if lengthAddress != 0 {
		if err := s.writeUint64(lengthAddress, 0); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) sysconf() error {
	name, err := s.argument(0)
	if err != nil {
		return err
	}
	switch name {
	case 29: // _SC_PAGESIZE
		return s.setResult(pageSize)
	case 57, 58: // _SC_NPROCESSORS_CONF, _SC_NPROCESSORS_ONLN
		return s.setResult(1)
	case 200: // _SC_PHYS_PAGES
		return s.setResult(heapSize / pageSize)
	default:
		return s.returnMinusOne()
	}
}
