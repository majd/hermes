package fairplayd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

func (d *Daemon) renameFile(oldAddress, newAddress uint64) (uint64, error) {
	oldPath, err := d.readCString(oldAddress, 4096)
	if err != nil {
		return math.MaxUint64, err
	}
	newPath, err := d.readCString(newAddress, 4096)
	if err != nil {
		return math.MaxUint64, err
	}
	oldCleaned := filepath.Clean(oldPath)
	newCleaned := filepath.Clean(newPath)
	oldOverlay := d.overlayFilePath(oldCleaned)
	if _, statErr := os.Lstat(oldOverlay); errors.Is(statErr, os.ErrNotExist) {
		sourcePath := d.hostPath(oldPath)
		info, sourceErr := os.Lstat(sourcePath)
		if sourceErr != nil || info.IsDir() {
			d.recordFileDiagnostic("rename(%q,%q): source does not exist", oldPath, newPath)
			d.setErrno(2)
			return math.MaxUint64, nil
		}
		if err := copyOverlayFile(sourcePath, oldOverlay, info.Mode()); err != nil {
			return math.MaxUint64, err
		}
	}
	newOverlay := d.overlayFilePath(newCleaned)
	if err := os.MkdirAll(filepath.Dir(newOverlay), 0o755); err != nil {
		return math.MaxUint64, fmt.Errorf("create FairPlay rename destination: %w", err)
	}
	if err := os.Rename(oldOverlay, newOverlay); err != nil {
		d.recordFileDiagnostic("rename(%q,%q): %v", oldPath, newPath, err)
		d.setErrno(5)
		return math.MaxUint64, nil
	}
	d.unlinked[oldCleaned] = struct{}{}
	delete(d.unlinked, newCleaned)
	d.recordFileDiagnostic("rename(%q,%q,overlay=true)", oldPath, newPath)
	return 0, nil
}

func (d *Daemon) unlinkFile(pathAddress uint64) (uint64, error) {
	path, err := d.readCString(pathAddress, 4096)
	if err != nil {
		return math.MaxUint64, err
	}
	cleanedPath := filepath.Clean(path)
	if _, removed := d.unlinked[cleanedPath]; removed {
		d.recordFileDiagnostic("unlink(%q): virtual file does not exist", path)
		d.setErrno(2)
		return math.MaxUint64, nil
	}
	overlayPath := d.overlayFilePath(cleanedPath)
	overlayExists := false
	if _, overlayErr := os.Lstat(overlayPath); overlayErr == nil {
		overlayExists = true
	} else if !errors.Is(overlayErr, os.ErrNotExist) {
		return math.MaxUint64, fmt.Errorf("inspect FairPlay overlay file: %w", overlayErr)
	}
	if _, sourceErr := os.Lstat(d.hostPath(path)); sourceErr != nil && !overlayExists {
		d.recordFileDiagnostic("unlink(%q): %v", path, sourceErr)
		d.setErrno(2)
		return math.MaxUint64, nil
	}
	if overlayExists {
		if err := os.Remove(overlayPath); err != nil {
			return math.MaxUint64, fmt.Errorf("unlink FairPlay overlay file: %w", err)
		}
	}
	d.unlinked[cleanedPath] = struct{}{}
	d.recordFileDiagnostic("unlink(%q)", path)
	return 0, nil
}

func (d *Daemon) setErrno(value uint32) {
	if d.errnoAddress != 0 {
		_ = d.writeUint32(d.errnoAddress, value)
	}
}

func (d *Daemon) hostPath(path string) string {
	return d.overlayFilePath(path)
}

func (d *Daemon) readFile(descriptor, address, size uint64) (uint64, error) {
	if size > maximumCopy || address == 0 {
		return math.MaxUint64, nil
	}
	file, ok := d.files[descriptor]
	if !ok {
		return math.MaxUint64, nil
	}
	data := make([]byte, size)
	read, err := file.Read(data)
	if err != nil && !errors.Is(err, io.EOF) {
		return math.MaxUint64, nil
	}
	if writeErr := d.writeMemory(address, data[:read]); writeErr != nil {
		return math.MaxUint64, fmt.Errorf("write emulated read data: %w", writeErr)
	}
	d.recordFileDiagnostic("read(fd=%d,size=%#x,read=%#x)", descriptor, size, read)
	return uint64(read), nil
}

func (d *Daemon) writeFile(descriptor, address, size uint64) (uint64, error) {
	if size > maximumCopy || address == 0 {
		d.setErrno(22)
		return math.MaxUint64, nil
	}
	file, ok := d.files[descriptor]
	if !ok {
		d.setErrno(9)
		return math.MaxUint64, nil
	}
	data, err := d.engine.MemRead(address, size)
	if err != nil {
		return math.MaxUint64, fmt.Errorf("read emulated write data: %w", err)
	}
	written, err := file.Write(data)
	if err != nil {
		d.recordFileDiagnostic("write(fd=%d,size=%#x): %v", descriptor, size, err)
		d.setErrno(5)
		return math.MaxUint64, nil
	}
	d.recordFileDiagnostic("write(fd=%d,size=%#x,written=%#x)", descriptor, size, written)
	return uint64(written), nil
}

func (d *Daemon) truncateFile(descriptor, size uint64) uint64 {
	if size > math.MaxInt64 {
		d.setErrno(22)
		return math.MaxUint64
	}
	file, ok := d.files[descriptor]
	if !ok {
		d.setErrno(9)
		return math.MaxUint64
	}
	if err := file.Truncate(int64(size)); err != nil {
		d.recordFileDiagnostic("ftruncate(fd=%d,size=%#x): %v", descriptor, size, err)
		d.setErrno(5)
		return math.MaxUint64
	}
	d.recordFileDiagnostic("ftruncate(fd=%d,size=%#x)", descriptor, size)
	return 0
}

func (d *Daemon) statPath(name string, pathAddress, address uint64) (uint64, error) {
	path, err := d.readCString(pathAddress, 4096)
	if err != nil {
		return math.MaxUint64, err
	}
	cleanedPath := filepath.Clean(path)
	if _, removed := d.unlinked[cleanedPath]; removed {
		d.recordFileDiagnostic("%s(%q): virtual file was unlinked", strings.TrimPrefix(name, "_"), path)
		d.setErrno(2)
		return math.MaxUint64, nil
	}
	hostPath := d.overlayFilePath(cleanedPath)
	if _, overlayErr := os.Lstat(hostPath); overlayErr != nil {
		hostPath = d.hostPath(path)
	}
	var info os.FileInfo
	if name == "_lstat" || name == "_lstat$INODE64" {
		info, err = os.Lstat(hostPath)
	} else {
		info, err = os.Stat(hostPath)
	}
	if err != nil {
		d.recordFileDiagnostic("%s(%q): %v", strings.TrimPrefix(name, "_"), path, err)
		d.setErrno(2)
		return math.MaxUint64, nil
	}
	d.recordFileDiagnostic("%s(%q)", strings.TrimPrefix(name, "_"), hostPath)
	if err := d.writeStat(address, info); err != nil {
		return math.MaxUint64, err
	}
	if hostPath != path {
		if err := d.writeUint32(address+16, 265); err != nil {
			return math.MaxUint64, err
		}
		if err := d.writeUint32(address+20, 265); err != nil {
			return math.MaxUint64, err
		}
	}
	return 0, nil
}

func (d *Daemon) openDynamicLibrary(pathAddress uint64) (uint64, error) {
	path, err := d.readCString(pathAddress, 1<<20)
	if err != nil {
		return 0, err
	}
	d.mu.Lock()
	d.recent = append(d.recent, fmt.Sprintf("dlopen(%q)", path))
	d.mu.Unlock()
	return 1, nil
}

func (d *Daemon) dynamicSymbol(nameAddress uint64) error {
	name, err := d.readCString(nameAddress, 4096)
	if err != nil {
		return err
	}
	d.recordDiagnostic("dlsym(%q)=0", name)
	return nil
}

func (d *Daemon) statFile(descriptor, address uint64) (uint64, error) {
	file, ok := d.files[descriptor]
	if !ok || address == 0 {
		return math.MaxUint64, nil
	}
	info, err := file.Stat()
	if err != nil {
		return math.MaxUint64, nil
	}
	if err := d.writeStat(address, info); err != nil {
		return math.MaxUint64, err
	}
	d.mu.Lock()
	d.recent = append(d.recent, fmt.Sprintf("fstat(fd=%d,size=%d)", descriptor, info.Size()))
	d.mu.Unlock()
	return 0, nil
}

func (d *Daemon) writeStat(address uint64, info os.FileInfo) error {
	if address == 0 {
		return errors.New("emulated stat output is nil")
	}
	data := make([]byte, 144)
	mode := uint16(info.Mode().Perm()) | 0x8000
	if info.IsDir() {
		mode = uint16(info.Mode().Perm()) | 0x4000
	}
	binary.LittleEndian.PutUint32(data[0:4], 1)
	binary.LittleEndian.PutUint16(data[4:6], mode)
	binary.LittleEndian.PutUint16(data[6:8], 1)
	binary.LittleEndian.PutUint64(data[8:16], 1)
	for _, offset := range []int{32, 48, 64, 80} {
		binary.LittleEndian.PutUint64(data[offset:offset+8], uint64(info.ModTime().Unix()))
		binary.LittleEndian.PutUint64(data[offset+8:offset+16], uint64(info.ModTime().Nanosecond()))
	}
	binary.LittleEndian.PutUint64(data[96:104], uint64(info.Size()))
	binary.LittleEndian.PutUint64(data[104:112], uint64((info.Size()+511)/512))
	binary.LittleEndian.PutUint32(data[112:116], 4096)
	if err := d.writeMemory(address, data); err != nil {
		return fmt.Errorf("write emulated stat result: %w", err)
	}
	return nil
}
