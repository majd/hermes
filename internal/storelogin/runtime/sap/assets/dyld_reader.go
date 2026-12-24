package assets

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/blacktop/go-macho"
	machotypes "github.com/blacktop/go-macho/types"
)

func readDyldCString(file io.ReaderAt, size int64, offset uint64) (string, error) {
	if !validDyldRange(size, offset, 1) {
		return "", fmt.Errorf("shared cache contains an invalid string offset")
	}
	limit := min(uint64(dyldMaximumPathLength), uint64(size)-offset)
	data := make([]byte, limit)
	n, err := file.ReadAt(data, int64(offset))
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read shared-cache string: %w", err)
	}
	data = data[:n]
	if end := bytes.IndexByte(data, 0); end >= 0 {
		return string(data[:end]), nil
	}
	return "", fmt.Errorf("shared-cache string is not terminated")
}

func (c *dyldCache) mappingForAddress(address uint64) (*dyldCacheMapping, error) {
	for _, member := range c.members {
		for index := range member.mappings {
			mapping := &member.mappings[index]
			if mapping.address <= address && address < mapping.address+mapping.size {
				return mapping, nil
			}
		}
	}
	return nil, fmt.Errorf("address %#x is outside the shared cache", address)
}

func (c *dyldCache) addressForOffset(member *dyldCacheMember, offset uint64) (uint64, error) {
	for _, mapping := range member.mappings {
		if mapping.fileOffset <= offset && offset < mapping.fileOffset+mapping.size {
			return mapping.address + offset - mapping.fileOffset, nil
		}
	}
	return 0, fmt.Errorf("offset %#x is outside the shared-cache member", offset)
}

func (c *dyldCache) slidePointer(pointer uint64) uint64 {
	if pointer == 0 {
		return 0
	}
	if _, err := c.mappingForAddress(pointer); err == nil {
		return pointer
	}
	return c.slide5.decode(pointer)
}

func (i *dyldImage) linkeditAddress() (uint64, error) {
	header := make([]byte, dyldMachHeader64Size)
	if _, err := i.member.file.ReadAt(header, int64(i.offset)); err != nil {
		return 0, fmt.Errorf("read Mach-O header: %w", err)
	}
	if binary.LittleEndian.Uint32(header) != uint32(machotypes.Magic64) {
		return 0, fmt.Errorf("image has an invalid Mach-O magic")
	}
	commandCount := binary.LittleEndian.Uint32(header[16:])
	commandsSize := uint64(binary.LittleEndian.Uint32(header[20:]))
	if commandsSize > dyldMaximumLoadCommandsSize || !validDyldRange(i.member.size, i.offset+dyldMachHeader64Size, commandsSize) {
		return 0, fmt.Errorf("image has invalid load commands")
	}
	commands := make([]byte, commandsSize)
	if _, err := i.member.file.ReadAt(commands, int64(i.offset+dyldMachHeader64Size)); err != nil {
		return 0, fmt.Errorf("read Mach-O load commands: %w", err)
	}
	for index, offset := uint32(0), uint64(0); index < commandCount; index++ {
		if offset+8 > uint64(len(commands)) {
			return 0, fmt.Errorf("image load commands are truncated")
		}
		commandSize := uint64(binary.LittleEndian.Uint32(commands[offset+4:]))
		if commandSize < 8 || offset+commandSize > uint64(len(commands)) {
			return 0, fmt.Errorf("image has an invalid load command")
		}
		if binary.LittleEndian.Uint32(commands[offset:]) == dyldMachSegment64Command && commandSize >= 72 {
			name := strings.TrimRight(string(commands[offset+8:offset+24]), "\x00")
			if name == "__LINKEDIT" {
				return binary.LittleEndian.Uint64(commands[offset+24:]), nil
			}
		}
		offset += commandSize
	}
	return 0, fmt.Errorf("image has no __LINKEDIT segment")
}

type dyldCacheReader struct {
	cache  *dyldCache
	member *dyldCacheMember
	offset int64
}

func (r *dyldCacheReader) Read(data []byte) (int, error) {
	n, err := r.member.file.ReadAt(data, r.offset)
	r.offset += int64(n)
	return n, err
}

func (r *dyldCacheReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		offset += r.member.size
	default:
		return 0, fmt.Errorf("invalid seek mode")
	}
	if offset < 0 {
		return 0, fmt.Errorf("negative shared-cache offset")
	}
	r.offset = offset
	return offset, nil
}

func (r *dyldCacheReader) ReadAt(data []byte, offset int64) (int, error) {
	return r.member.file.ReadAt(data, offset)
}

func (r *dyldCacheReader) SeekToAddr(address uint64) error {
	mapping, err := r.cache.mappingForAddress(address)
	if err != nil {
		return err
	}
	r.member = mapping.member
	r.offset = int64(mapping.fileOffset + address - mapping.address)
	return nil
}

func (r *dyldCacheReader) ReadAtAddr(data []byte, address uint64) (int, error) {
	written := 0
	for written < len(data) {
		mapping, err := r.cache.mappingForAddress(address)
		if err != nil {
			return written, err
		}
		available := mapping.address + mapping.size - address
		count := min(uint64(len(data)-written), available)
		offset := mapping.fileOffset + address - mapping.address
		n, err := mapping.member.file.ReadAt(data[written:written+int(count)], int64(offset))
		written += n
		address += uint64(n)
		if err != nil {
			return written, err
		}
		if n != int(count) {
			return written, io.ErrUnexpectedEOF
		}
	}
	return written, nil
}

func readDyldSlideVersion(mapping dyldCacheMapping) (uint32, error) {
	if mapping.slideInfoSize < 4 {
		return 0, fmt.Errorf("shared cache has truncated slide information")
	}
	var data [4]byte
	if _, err := mapping.member.file.ReadAt(data[:], int64(mapping.slideInfoOffset)); err != nil {
		return 0, fmt.Errorf("read shared-cache slide version: %w", err)
	}
	return binary.LittleEndian.Uint32(data[:]), nil
}

func readDyldSlideInfo5(mapping dyldCacheMapping) (*dyldSlideInfo5, error) {
	if mapping.slideInfoSize < dyldSlideInfo5Size {
		return nil, fmt.Errorf("shared cache has truncated slide information")
	}
	data := make([]byte, dyldSlideInfo5Size)
	if _, err := mapping.member.file.ReadAt(data, int64(mapping.slideInfoOffset)); err != nil {
		return nil, fmt.Errorf("read shared-cache slide information: %w", err)
	}
	if binary.LittleEndian.Uint32(data) != 5 {
		return nil, fmt.Errorf("unsupported shared-cache slide version %d", binary.LittleEndian.Uint32(data))
	}
	slide := &dyldSlideInfo5{
		pageSize:        binary.LittleEndian.Uint32(data[4:]),
		pageStartsCount: binary.LittleEndian.Uint32(data[8:]),
		valueAdd:        binary.LittleEndian.Uint64(data[16:]),
	}
	if slide.pageSize == 0 || uint64(dyldSlideInfo5Size)+uint64(slide.pageStartsCount)*2 > mapping.slideInfoSize {
		return nil, fmt.Errorf("shared cache has invalid slide information")
	}
	return slide, nil
}

func (s *dyldSlideInfo5) decode(pointer uint64) uint64 {
	if pointer == 0 {
		return 0
	}
	target := pointer & ((uint64(1) << 34) - 1)
	if pointer>>63 == 0 {
		target |= (pointer >> 34 & 0xff) << 56
	}
	return s.valueAdd + target
}

func (c *dyldCache) applySlide(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open exported image: %w", err)
	}
	defer file.Close()
	exported, err := macho.NewFile(file)
	if err != nil {
		return fmt.Errorf("parse exported image: %w", err)
	}
	defer exported.Close()
	for _, segment := range exported.Segments() {
		mapping, err := c.mappingForAddress(segment.Addr)
		if err != nil {
			return err
		}
		if mapping.slideInfoOffset == 0 {
			continue
		}
		pageSize, err := c.slidePageSize(*mapping)
		if err != nil {
			return err
		}
		start := (segment.Addr - mapping.address) / pageSize
		end := (segment.Addr + segment.Memsz - mapping.address + pageSize) / pageSize
		rebases, err := c.rebases(*mapping, start, end)
		if err != nil {
			return err
		}
		for _, rebase := range rebases {
			offset, err := exported.GetOffset(rebase.address)
			if err != nil {
				continue
			}
			if _, err := file.Seek(int64(offset), io.SeekStart); err != nil {
				return fmt.Errorf("seek to exported pointer %#x: %w", offset, err)
			}
			if err := binary.Write(file, binary.LittleEndian, rebase.target); err != nil {
				return fmt.Errorf("write exported pointer %#x: %w", rebase.target, err)
			}
		}
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync exported image: %w", err)
	}
	return nil
}

func (c *dyldCache) rebases(mapping dyldCacheMapping, startPage, endPage uint64) ([]dyldRebase, error) {
	version, err := readDyldSlideVersion(mapping)
	if err != nil {
		return nil, err
	}
	if version != 5 {
		return nil, fmt.Errorf("unsupported shared-cache slide version %d", version)
	}
	slide, err := readDyldSlideInfo5(mapping)
	if err != nil {
		return nil, err
	}
	starts, err := readDyldSlideArray(mapping, dyldSlideInfo5Size, slide.pageStartsCount)
	if err != nil {
		return nil, err
	}
	if endPage == 0 || endPage > uint64(len(starts)) {
		endPage = uint64(len(starts))
	}
	if startPage > endPage {
		return nil, fmt.Errorf("invalid shared-cache slide page range")
	}
	var rebases []dyldRebase
	for page := startPage; page < endPage; page++ {
		pageRebases, err := slidePageRebases(mapping, slide, page, starts[page])
		if err != nil {
			return nil, err
		}
		rebases = append(rebases, pageRebases...)
	}
	return rebases, nil
}

func slidePageRebases(mapping dyldCacheMapping, slide *dyldSlideInfo5, page uint64, start uint16) ([]dyldRebase, error) {
	if start == 0xffff {
		return nil, nil
	}
	fileOffset := mapping.fileOffset + page*uint64(slide.pageSize)
	address := mapping.address + page*uint64(slide.pageSize)
	offset := uint64(start)
	var rebases []dyldRebase
	for range dyldMaximumSlideChainPointers {
		if offset+8 > uint64(slide.pageSize) {
			return nil, fmt.Errorf("shared-cache slide chain leaves its page")
		}
		var data [8]byte
		if _, err := mapping.member.file.ReadAt(data[:], int64(fileOffset+offset)); err != nil {
			return nil, fmt.Errorf("read shared-cache slide pointer: %w", err)
		}
		pointer := binary.LittleEndian.Uint64(data[:])
		rebases = append(rebases, dyldRebase{address: address + offset, target: slide.decode(pointer)})
		next := pointer >> 52 & 0x7ff
		if next == 0 {
			return rebases, nil
		}
		offset += next * 8
	}
	return nil, fmt.Errorf("shared-cache slide chain is too long")
}

func (c *dyldCache) slidePageSize(mapping dyldCacheMapping) (uint64, error) {
	slide, err := readDyldSlideInfo5(mapping)
	if err != nil {
		return 0, err
	}
	return uint64(slide.pageSize), nil
}
