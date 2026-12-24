package fairplayd

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (d *Daemon) arguments() ([6]uint64, error) {
	var (
		registers = [...]int{unicorn.RegARM64X0, unicorn.RegARM64X1, unicorn.RegARM64X2, unicorn.RegARM64X3, unicorn.RegARM64X4, unicorn.RegARM64X5}
		values    [6]uint64
	)
	for index, register := range registers {
		value, err := d.engine.RegRead(register)
		if err != nil {
			return values, fmt.Errorf("read service argument %d: %w", index, err)
		}
		values[index] = value
	}
	return values, nil
}

func (d *Daemon) setCallback(callback, info, reference uint64, port uint32) {
	if callback == 0 {
		return
	}
	if info != 0 {
		if data, err := d.engine.MemRead(info+8, 8); err == nil {
			info = binary.LittleEndian.Uint64(data)
		}
	}
	d.mu.Lock()
	d.callback = callback
	d.callbackInfo = info
	d.callbacks = append(d.callbacks, registeredCallback{
		name:      d.pendingName,
		function:  callback,
		context:   info,
		reference: reference,
		port:      port,
	})
	d.pendingName = ""
	d.mu.Unlock()
}

func (d *Daemon) newPortReference(port uint32) (uint64, error) {
	data := make([]byte, 32)
	binary.LittleEndian.PutUint64(data[0:8], 1)
	binary.LittleEndian.PutUint32(data[16:20], port)
	return d.copyHeap(data)
}

func contextInfo(address uint64) uint64 {
	if address == 0 {
		return 0
	}
	return address
}

func (d *Daemon) memoryCopy(destination, source, size uint64) (uint64, error) {
	if size > maximumCopy {
		return 0, errors.New("copy exceeds fairplayd transfer limit")
	}
	data, err := d.engine.MemRead(source, size)
	if err != nil {
		return 0, fmt.Errorf("read copy source: %w", err)
	}
	d.mu.Lock()
	activeMessageID := d.activeMessageID
	d.mu.Unlock()
	if activeMessageID == 502 && destination >= heapBase && destination < heapBase+0x1_0000 && size != 0 && size <= 0x1000 {
		link, _ := d.engine.RegRead(unicorn.RegARM64LR)
		digest := sha256.Sum256(data)
		d.recordDiagnostic("FairPlay reply-region copy destination=%#x source=%#x size=%#x lr=%#x sha256=%x", destination, source, size, link-daemonBase, digest)
	}
	if bytes.Contains(data, []byte{0xb5, 0x5b, 0xff, 0xff}) {
		link, _ := d.engine.RegRead(unicorn.RegARM64LR)
		d.recordDiagnostic("copy FairPlay error destination=%#x source=%#x size=%#x lr=%#x", destination, source, size, link)
	}
	const verifierAddress = stackBase + stackSize - 0x4c00
	if destination <= verifierAddress+3 && destination+size > verifierAddress {
		if link, readErr := d.engine.RegRead(unicorn.RegARM64LR); readErr == nil {
			d.recordDiagnostic("copy CoreFP verifier source destination=%#x source=%#x size=%#x lr=%#x", destination, source, size, link-daemonBase)
		}
	}
	if err := d.writeMemory(destination, data); err != nil {
		return 0, fmt.Errorf("write copy destination: %w", err)
	}
	return destination, nil
}

func (d *Daemon) memorySet(destination uint64, value byte, size uint64) (uint64, error) {
	if size > maximumCopy {
		return 0, errors.New("fill exceeds fairplayd transfer limit")
	}
	data := make([]byte, size)
	if value != 0 {
		for index := range data {
			data[index] = value
		}
	}
	const verifierAddress = stackBase + stackSize - 0x4c00
	if destination <= verifierAddress+3 && destination+size > verifierAddress {
		if link, readErr := d.engine.RegRead(unicorn.RegARM64LR); readErr == nil {
			d.recordDiagnostic("fill CoreFP verifier source destination=%#x size=%#x value=%#x lr=%#x", destination, size, value, link-daemonBase)
		}
	}
	if err := d.writeMemory(destination, data); err != nil {
		return 0, fmt.Errorf("write fill destination: %w", err)
	}
	return destination, nil
}

func (d *Daemon) openFile(name string, arguments [6]uint64) (uint64, error) {
	path, err := d.readCString(arguments[0], 1<<20)
	if err != nil {
		return math.MaxUint64, err
	}
	cleanedPath := filepath.Clean(path)
	flags := int(arguments[1])
	writeAccess := flags&3 != 0 || flags&(0x200|0x400|0x800) != 0
	if _, removed := d.unlinked[cleanedPath]; removed && flags&0x200 == 0 {
		d.recordFileDiagnostic("open(%q): virtual file was unlinked", path)
		d.setErrno(2)
		return math.MaxUint64, nil
	}
	openedPath := d.overlayFilePath(cleanedPath)
	if _, overlayErr := os.Lstat(openedPath); overlayErr != nil {
		openedPath = d.hostPath(path)
	}
	if writeAccess {
		return d.openWritableFile(name, path, cleanedPath, openedPath, flags, arguments)
	}
	file, err := os.Open(openedPath)
	if err != nil {
		d.recordFileDiagnostic("open(%q): %v", path, err)
		d.setErrno(2)
		return math.MaxUint64, nil
	}
	d.recordFileDiagnostic("open(%q)", openedPath)
	descriptor := d.nextFile
	d.nextFile++
	d.files[descriptor] = file
	return descriptor, nil
}

func (d *Daemon) openWritableFile(name, path, cleanedPath, sourcePath string, flags int, arguments [6]uint64) (uint64, error) {
	overlayPath := d.overlayFilePath(cleanedPath)
	if _, overlayErr := os.Lstat(overlayPath); errors.Is(overlayErr, os.ErrNotExist) {
		if sourceInfo, sourceErr := os.Lstat(sourcePath); sourceErr == nil && !sourceInfo.IsDir() && flags&0x400 == 0 {
			if err := copyOverlayFile(sourcePath, overlayPath, sourceInfo.Mode()); err != nil {
				return math.MaxUint64, err
			}
		} else if sourceErr != nil && flags&0x200 == 0 {
			d.recordFileDiagnostic("open(%q): %v", path, sourceErr)
			d.setErrno(2)
			return math.MaxUint64, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(overlayPath), 0o755); err != nil {
		return math.MaxUint64, fmt.Errorf("create FairPlay overlay directory: %w", err)
	}
	modeArgument := arguments[2]
	if name == "_open_dprotected_np" {
		modeArgument = arguments[4]
	}
	mode := os.FileMode(modeArgument & 0o777)
	if mode == 0 {
		mode = 0o600
	}
	file, err := os.OpenFile(overlayPath, hostOpenFlags(flags), mode)
	if err != nil {
		d.recordFileDiagnostic("open(%q,flags=%#x): %v", path, flags, err)
		d.setErrno(2)
		return math.MaxUint64, nil
	}
	delete(d.unlinked, cleanedPath)
	d.recordFileDiagnostic("open(%q,flags=%#x,overlay=true)", path, flags)
	descriptor := d.nextFile
	d.nextFile++
	d.files[descriptor] = file
	return descriptor, nil
}

func hostOpenFlags(flags int) int {
	result := []int{os.O_RDONLY, os.O_WRONLY, os.O_RDWR, os.O_RDONLY}[flags&3]
	for mask, value := range map[int]int{0x8: os.O_APPEND, 0x200: os.O_CREATE, 0x400: os.O_TRUNC, 0x800: os.O_EXCL} {
		if flags&mask != 0 {
			result |= value
		}
	}
	return result
}

func copyOverlayFile(sourcePath, destinationPath string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
		return fmt.Errorf("create FairPlay overlay directory: %w", err)
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("open FairPlay overlay source: %w", err)
	}
	defer func() { _ = source.Close() }()
	destination, err := os.OpenFile(destinationPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return fmt.Errorf("create FairPlay overlay file: %w", err)
	}
	_, copyErr := io.Copy(destination, source)
	closeErr := destination.Close()
	if copyErr != nil || closeErr != nil {
		return errors.Join(copyErr, closeErr)
	}
	return nil
}

func (d *Daemon) overlayFilePath(path string) string {
	cleaned := filepath.Clean(path)
	cleaned = strings.TrimPrefix(cleaned, string(filepath.Separator))
	return filepath.Join(d.overlayPath, cleaned)
}

func (d *Daemon) makeDirectory(pathAddress, mode uint64) (uint64, error) {
	path, err := d.readCString(pathAddress, 4096)
	if err != nil {
		return math.MaxUint64, err
	}
	cleanedPath := filepath.Clean(path)
	overlayPath := d.overlayFilePath(cleanedPath)
	if _, statErr := os.Lstat(overlayPath); statErr == nil {
		d.setErrno(17)
		return math.MaxUint64, nil
	}
	if _, statErr := os.Lstat(d.hostPath(path)); statErr == nil {
		d.setErrno(17)
		return math.MaxUint64, nil
	}
	if err := os.MkdirAll(filepath.Dir(overlayPath), 0o755); err != nil {
		return math.MaxUint64, fmt.Errorf("create FairPlay overlay parents: %w", err)
	}
	permissions := os.FileMode(mode & 0o777)
	if permissions == 0 {
		permissions = 0o755
	}
	if err := os.Mkdir(overlayPath, permissions); err != nil {
		d.recordFileDiagnostic("mkdir(%q): %v", path, err)
		d.setErrno(5)
		return math.MaxUint64, nil
	}
	delete(d.unlinked, cleanedPath)
	d.recordFileDiagnostic("mkdir(%q,overlay=true)", path)
	return 0, nil
}
