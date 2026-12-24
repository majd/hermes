package machine

import (
	"encoding/binary"
	"fmt"

	"github.com/majd/hermes/internal/pins"
)

func (s *shims) unlink() error {
	pathAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	path, err := s.readCString(pathAddress)
	if err != nil {
		return err
	}
	if isADIStatePath(path) {
		delete(s.adiFiles, path)
		s.adiOffset = 0
		return s.setResult(0)
	}
	return s.returnMinusOne()
}

func isADIStatePath(path string) bool {
	return path == "/var/db/fpsd/adi/adi.pb"
}

func (s *shims) sysctlbyname() error {
	nameAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	name, err := s.readCString(nameAddress)
	if err != nil {
		return err
	}
	output, err := s.argument(1)
	if err != nil {
		return err
	}
	lengthAddress, err := s.argument(2)
	if err != nil {
		return err
	}
	value, ok := s.sysctlValue(name)
	if !ok {
		return s.returnMinusOne()
	}
	if lengthAddress != 0 {
		return s.writeSysctlValue(output, lengthAddress, value)
	}
	return s.setResult(0)
}

func (s *shims) sysctlValue(name string) ([]byte, bool) {
	switch name {
	case "kern.monotonicclock", "hw.ncpu", "hw.logicalcpu", "hw.physicalcpu", "hw.optional.arm64":
		value := make([]byte, 4)
		binary.LittleEndian.PutUint32(value, 1)
		return value, true
	case "hw.memsize":
		value := make([]byte, 8)
		binary.LittleEndian.PutUint64(value, 8<<30)
		return value, true
	case "hw.machine":
		return []byte(pins.StoreMachineArchitecture + "\x00"), true
	case "hw.model":
		return append([]byte(s.productType), 0), true
	case "kern.osversion":
		return append([]byte(s.productBuild), 0), true
	default:
		return nil, false
	}
}

func (s *shims) writeSysctlValue(output, lengthAddress uint64, value []byte) error {
	requested, err := s.readUint64(lengthAddress)
	if err != nil {
		return err
	}
	if output != 0 && requested < uint64(len(value)) {
		return s.returnMinusOne()
	}
	if output != 0 {
		if err := s.engine.MemWrite(output, value); err != nil {
			return fmt.Errorf("write sysctl output: %w", err)
		}
	}
	if err := s.writeUint64(lengthAddress, uint64(len(value))); err != nil {
		return err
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
