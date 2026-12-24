package machine

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/majd/hermes/internal/pins"
)

func (s *shims) abort() error {
	return errors.New("guest aborted")
}

func (s *shims) arc4random() error {
	var value [4]byte
	if _, err := rand.Read(value[:]); err != nil {
		return fmt.Errorf("generate guest random value: %w", err)
	}
	return s.setResult(uint64(binary.LittleEndian.Uint32(value[:])))
}

func (s *shims) random31() error {
	var value [4]byte
	if _, err := rand.Read(value[:]); err != nil {
		return fmt.Errorf("generate guest random value: %w", err)
	}
	return s.setResult(uint64(binary.LittleEndian.Uint32(value[:]) & math.MaxInt32))
}

func (s *shims) arc4randomUniform() error {
	upper, err := s.argument(0)
	if err != nil {
		return err
	}
	if upper < 2 {
		return s.setResult(0)
	}
	limit := uint64(math.MaxUint32) + 1
	limit -= limit % upper
	for {
		var data [4]byte
		if _, err := rand.Read(data[:]); err != nil {
			return fmt.Errorf("generate bounded guest random value: %w", err)
		}
		value := uint64(binary.LittleEndian.Uint32(data[:]))
		if value < limit {
			return s.setResult(value % upper)
		}
	}
}

func (s *shims) readRandom() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	length, err := s.argument(1)
	if err != nil {
		return err
	}
	if length > maxGuestTransfer {
		return fmt.Errorf("random request size %d exceeds limit", length)
	}
	data := make([]byte, length)
	if _, err := rand.Read(data); err != nil {
		return fmt.Errorf("generate guest random bytes: %w", err)
	}
	if err := s.engine.MemWrite(address, data); err != nil {
		return fmt.Errorf("write guest random bytes: %w", err)
	}
	return s.setResult(0)
}

func (s *shims) notifyRegisterCheck() error {
	token, err := s.argument(1)
	if err != nil {
		return err
	}
	if token != 0 {
		if err := s.writeUint32(token, 1); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) notifyCheck() error {
	changed, err := s.argument(1)
	if err != nil {
		return err
	}
	if changed != 0 {
		if err := s.writeUint32(changed, 0); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) notifyGetState() error {
	state, err := s.argument(1)
	if err != nil {
		return err
	}
	if state != 0 {
		if err := s.writeUint64(state, 0); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) auditTokenToAU32() error {
	values := [...]uint32{0, 0, 0, 0, 0, 123, 100000, 1}
	for index, value := range values {
		address, err := s.argument(index + 1)
		if err != nil {
			return err
		}
		if address != 0 {
			if err := s.writeUint32(address, value); err != nil {
				return err
			}
		}
	}
	return s.setResult(0)
}

func (s *shims) basename() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	value, err := s.readCString(address)
	if err != nil {
		return err
	}
	value = strings.TrimRight(value, "/")
	if index := strings.LastIndexByte(value, '/'); index >= 0 {
		address += uint64(index + 1)
	}
	return s.setResult(address)
}

func (s *shims) lstat() error {
	pathAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	path, err := s.readCString(pathAddress)
	if err != nil {
		return err
	}
	isDirectory := path == "/var/db/fpsd/adi" || path == "/var/db" || path == "/var/setup"
	_, isFile := s.adiFiles[path]
	if !isDirectory && (!isADIStatePath(path) || !isFile) {
		return s.returnMinusOne()
	}
	result, err := s.argument(1)
	if err != nil {
		return err
	}
	mode := []byte{0xed, 0x41}
	if isFile {
		mode = []byte{0x80, 0x81}
	}
	if err := s.engine.MemWrite(result+4, mode); err != nil {
		return fmt.Errorf("write guest stat mode: %w", err)
	}
	return s.setResult(0)
}

func (s *shims) bootstrapLookUp() error {
	service, err := s.argument(2)
	if err != nil {
		return err
	}
	if service != 0 {
		if err := s.writeUint32(service, 0); err != nil {
			return err
		}
	}
	return s.setResult(5) // KERN_FAILURE
}

func (s *shims) bootstrapCheckIn() error {
	port, err := s.argument(2)
	if err != nil {
		return err
	}
	if port != 0 {
		if err := s.writeUint32(port, 1); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) dlopen() error {
	pathAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	path, err := s.readCString(pathAddress)
	if err != nil {
		return err
	}
	if path == pins.CoreFPVirtualPath {
		return s.setResult(fakeHandle)
	}
	return s.setResult(0)
}

func (s *shims) dlsym() error {
	nameAddress, err := s.argument(1)
	if err != nil {
		return err
	}
	name, err := s.readCString(nameAddress)
	if err != nil {
		return err
	}
	address := s.coreExports["_"+name]
	return s.setResult(address)
}

func (s *shims) currentTime() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	seconds := uint64(time.Now().Unix())
	if address != 0 {
		if err := s.writeUint64(address, seconds); err != nil {
			return err
		}
	}
	return s.setResult(seconds)
}

func (s *shims) clockGetCalendarMicrotime() error {
	secondsAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	microsecondsAddress, err := s.argument(1)
	if err != nil {
		return err
	}
	now := time.Now()
	if err := s.writeUint32(secondsAddress, uint32(now.Unix())); err != nil {
		return err
	}
	if err := s.writeUint32(microsecondsAddress, uint32(now.Nanosecond()/1000)); err != nil {
		return err
	}
	return s.setResult(0)
}

func (s *shims) gettimeofday() error {
	timeAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	zoneAddress, err := s.argument(1)
	if err != nil {
		return err
	}
	now := time.Now()
	if timeAddress != 0 {
		var value [16]byte
		binary.LittleEndian.PutUint64(value[0:8], uint64(now.Unix()))
		binary.LittleEndian.PutUint32(value[8:12], uint32(now.Nanosecond()/1000))
		if err := s.engine.MemWrite(timeAddress, value[:]); err != nil {
			return fmt.Errorf("write guest time value: %w", err)
		}
	}
	if zoneAddress != 0 {
		if err := s.engine.MemWrite(zoneAddress, make([]byte, 8)); err != nil {
			return fmt.Errorf("clear guest time zone: %w", err)
		}
	}
	return s.setResult(0)
}

func (s *shims) gethostuuid() error {
	if s.hostUUID == [16]byte{} {
		return errors.New("guest host UUID is unavailable")
	}
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	if address != 0 {
		if err := s.engine.MemWrite(address, s.hostUUID[:]); err != nil {
			return fmt.Errorf("write guest host UUID: %w", err)
		}
	}
	return s.setResult(0)
}
