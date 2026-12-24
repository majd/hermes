package assets

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/pkg/fixupchains"
	machotypes "github.com/blacktop/go-macho/types"
)

const (
	dyldHeaderSize                = 568
	dyldMappingSize               = 56
	dyldImageInfoSize             = 32
	dyldSubcacheEntrySize         = 56
	dyldMaximumMappings           = 64
	dyldMaximumImages             = 100_000
	dyldMaximumSubcaches          = 128
	dyldMaximumPathLength         = 4096
	dyldSlideInfo5Size            = 24
	dyldMachHeader64Size          = 32
	dyldMachSegment64Command      = 0x19
	dyldMaximumLoadCommandsSize   = 16 << 20
	dyldMaximumSlideChainPointers = 1 << 16
)

type dyldCache struct {
	members              []*dyldCacheMember
	primary              *dyldCacheMember
	slide5               *dyldSlideInfo5
	relativeSelectorBase uint64
}

type dyldCacheMember struct {
	file     io.ReaderAt
	close    func() error
	size     int64
	uuid     [16]byte
	mappings []dyldCacheMapping
}

type dyldCacheMapping struct {
	member          *dyldCacheMember
	address         uint64
	size            uint64
	fileOffset      uint64
	slideInfoOffset uint64
	slideInfoSize   uint64
}

type dyldSlideInfo5 struct {
	pageSize        uint32
	pageStartsCount uint32
	valueAdd        uint64
}

type dyldCacheFile struct {
	reader io.ReaderAt
	size   int64
	close  func() error
}

type dyldCacheOpener func(suffix string) (*dyldCacheFile, error)

type dyldImage struct {
	member  *dyldCacheMember
	address uint64
	offset  uint64
}

type dyldRebase struct {
	address uint64
	target  uint64
}

func extractDyldImageFromFiles(opener dyldCacheOpener, imagePath, outputPath string) error {
	cache, err := openDyldCache(opener)
	if err != nil {
		return fmt.Errorf("open shared cache: %w", err)
	}
	defer cache.Close()
	image, err := cache.image(imagePath)
	if err != nil {
		return fmt.Errorf("find %s in shared cache: %w", imagePath, err)
	}
	imageMachO, err := cache.openImage(image, machotypes.LC_SYMTAB, machotypes.LC_DYSYMTAB)
	if err != nil {
		return fmt.Errorf("read %s from shared cache: %w", imagePath, err)
	}
	defer imageMachO.Close()
	if err = cache.imageSymbols(image, imageMachO); err != nil {
		return fmt.Errorf("read %s symbols: %w", imagePath, err)
	}
	var chainedFixups *fixupchains.DyldChainedFixups
	if imageMachO.HasFixups() {
		chainedFixups, err = imageMachO.DyldChainedFixups()
		if err != nil {
			return fmt.Errorf("read %s chained fixups: %w", imagePath, err)
		}
	}
	if err := imageMachO.Export(outputPath, chainedFixups, imageMachO.GetBaseAddress(), nil); err != nil {
		return fmt.Errorf("export %s from shared cache: %w", imagePath, err)
	}
	if err := cache.applySlide(outputPath); err != nil {
		return fmt.Errorf("apply %s shared-cache pointers: %w", imagePath, err)
	}
	return nil
}

func (c *dyldCache) openImage(image *dyldImage, excluding ...machotypes.LoadCmd) (*macho.File, error) {
	linkeditAddress, err := image.linkeditAddress()
	if err != nil {
		return nil, err
	}
	linkedit, err := c.mappingForAddress(linkeditAddress)
	if err != nil {
		return nil, err
	}
	reader := &dyldCacheReader{cache: c, member: linkedit.member, offset: 0}
	converter := machotypes.VMAddrConverter{
		Converter: c.slidePointer,
		VMAddr2Offet: func(address uint64) (uint64, error) {
			mapping, err := c.mappingForAddress(address)
			if err != nil {
				return 0, err
			}
			return mapping.fileOffset + address - mapping.address, nil
		},
		Offet2VMAddr: func(offset uint64) (uint64, error) {
			return c.addressForOffset(image.member, offset)
		},
	}
	sectionReader := machotypes.NewCustomSectionReader(image.member.file, &converter, 0, image.member.size)
	file, err := macho.NewFile(
		io.NewSectionReader(image.member.file, int64(image.offset), image.member.size-int64(image.offset)),
		macho.FileConfig{
			Offset:               int64(image.offset),
			SectionReader:        sectionReader,
			CacheReader:          reader,
			VMAddrConverter:      converter,
			RelativeSelectorBase: c.relativeSelectorBase,
			LoadExcluding:        excluding,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("parse shared-cache image: %w", err)
	}
	return file, nil
}

func openDyldCache(opener dyldCacheOpener) (*dyldCache, error) {
	primary, header, err := openDyldCacheMember(opener, "")
	if err != nil {
		return nil, err
	}
	cache := &dyldCache{members: []*dyldCacheMember{primary}, primary: primary}
	complete := false
	defer func() {
		if !complete {
			_ = cache.Close()
		}
	}()
	if err := cache.openSubcaches(opener, header); err != nil {
		return nil, err
	}
	if err := cache.readSlideConfiguration(); err != nil {
		return nil, err
	}
	complete = true
	return cache, nil
}

func (c *dyldCache) openSubcaches(opener dyldCacheOpener, header []byte) error {
	subcacheOffset := uint64(binary.LittleEndian.Uint32(header[392:]))
	subcacheCount := uint64(binary.LittleEndian.Uint32(header[396:]))
	if subcacheCount > dyldMaximumSubcaches || subcacheCount > 0 && !validDyldRange(c.primary.size, subcacheOffset, subcacheCount*dyldSubcacheEntrySize) {
		return fmt.Errorf("shared cache has an invalid subcache table")
	}
	entries := make([]byte, subcacheCount*dyldSubcacheEntrySize)
	if len(entries) > 0 {
		if _, err := c.primary.file.ReadAt(entries, int64(subcacheOffset)); err != nil {
			return fmt.Errorf("read shared-cache subcache table: %w", err)
		}
	}
	for index := range subcacheCount {
		entry := entries[index*dyldSubcacheEntrySize : (index+1)*dyldSubcacheEntrySize]
		suffix := strings.TrimRight(string(entry[24:56]), "\x00")
		if suffix == "" || strings.ContainsAny(suffix, `/\\`) {
			return fmt.Errorf("shared cache has an invalid subcache suffix")
		}
		member, _, err := openDyldCacheMember(opener, suffix)
		if err != nil {
			return fmt.Errorf("open shared-cache member %s: %w", suffix, err)
		}
		if !bytes.Equal(member.uuid[:], entry[:16]) {
			_ = member.close()
			return fmt.Errorf("shared-cache member %s has an unexpected UUID", suffix)
		}
		c.members = append(c.members, member)
	}
	return nil
}

func (c *dyldCache) readSlideConfiguration() error {
	for _, member := range c.members {
		for _, mapping := range member.mappings {
			if mapping.slideInfoSize == 0 {
				continue
			}
			version, err := readDyldSlideVersion(mapping)
			if err != nil {
				return err
			}
			if version != 5 {
				return fmt.Errorf("unsupported shared-cache slide version %d", version)
			}
			slide, err := readDyldSlideInfo5(mapping)
			if err != nil {
				return err
			}
			if c.slide5 == nil {
				c.slide5 = slide
			} else if c.slide5.pageSize != slide.pageSize || c.slide5.valueAdd != slide.valueAdd {
				return fmt.Errorf("shared-cache members use incompatible slide information")
			}
		}
	}
	if c.slide5 == nil {
		return fmt.Errorf("shared cache has no slide information")
	}
	return nil
}

func openDyldCacheMember(opener dyldCacheOpener, suffix string) (*dyldCacheMember, []byte, error) {
	opened, err := opener(suffix)
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*dyldCacheMember, []byte, error) {
		_ = opened.close()
		return nil, nil, err
	}
	if opened.size < dyldHeaderSize {
		return fail(fmt.Errorf("shared-cache member is too small"))
	}
	header := make([]byte, dyldHeaderSize)
	if _, err := opened.reader.ReadAt(header, 0); err != nil {
		return fail(err)
	}
	magic := strings.TrimRight(string(header[:16]), "\x00")
	if magic != "dyld_v1  arm64e" {
		return fail(fmt.Errorf("unsupported shared-cache format %q", magic))
	}
	mappingOffset := uint64(binary.LittleEndian.Uint32(header[312:]))
	mappingCount := uint64(binary.LittleEndian.Uint32(header[316:]))
	if mappingCount == 0 || mappingCount > dyldMaximumMappings || !validDyldRange(opened.size, mappingOffset, mappingCount*dyldMappingSize) {
		return fail(fmt.Errorf("shared-cache member has an invalid mapping table"))
	}
	mappingData := make([]byte, mappingCount*dyldMappingSize)
	if _, err := opened.reader.ReadAt(mappingData, int64(mappingOffset)); err != nil {
		return fail(err)
	}
	member := &dyldCacheMember{file: opened.reader, close: opened.close, size: opened.size}
	copy(member.uuid[:], header[88:104])
	for index := range mappingCount {
		data := mappingData[index*dyldMappingSize : (index+1)*dyldMappingSize]
		mapping := dyldCacheMapping{
			member:          member,
			address:         binary.LittleEndian.Uint64(data[0:]),
			size:            binary.LittleEndian.Uint64(data[8:]),
			fileOffset:      binary.LittleEndian.Uint64(data[16:]),
			slideInfoOffset: binary.LittleEndian.Uint64(data[24:]),
			slideInfoSize:   binary.LittleEndian.Uint64(data[32:]),
		}
		if mapping.size == 0 || mapping.address+mapping.size < mapping.address || !validDyldRange(opened.size, mapping.fileOffset, mapping.size) || mapping.slideInfoSize != 0 && !validDyldRange(opened.size, mapping.slideInfoOffset, mapping.slideInfoSize) {
			return fail(fmt.Errorf("shared-cache member has an invalid mapping"))
		}
		member.mappings = append(member.mappings, mapping)
	}
	return member, header, nil
}

func validDyldRange(size int64, offset, length uint64) bool {
	return size >= 0 && offset <= uint64(size) && length <= uint64(size)-offset
}

func (c *dyldCache) Close() error {
	var first error
	for _, member := range c.members {
		if err := member.close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (c *dyldCache) image(path string) (*dyldImage, error) {
	header := make([]byte, dyldHeaderSize)
	if _, err := c.primary.file.ReadAt(header, 0); err != nil {
		return nil, fmt.Errorf("read shared-cache header: %w", err)
	}
	imagesOffset := uint64(binary.LittleEndian.Uint32(header[448:]))
	imagesCount := uint64(binary.LittleEndian.Uint32(header[452:]))
	if imagesCount == 0 || imagesCount > dyldMaximumImages || !validDyldRange(c.primary.size, imagesOffset, imagesCount*dyldImageInfoSize) {
		return nil, fmt.Errorf("shared cache has an invalid image table")
	}
	images := make([]byte, imagesCount*dyldImageInfoSize)
	if _, err := c.primary.file.ReadAt(images, int64(imagesOffset)); err != nil {
		return nil, fmt.Errorf("read shared-cache image table: %w", err)
	}
	for index := range imagesCount {
		data := images[index*dyldImageInfoSize : (index+1)*dyldImageInfoSize]
		address := binary.LittleEndian.Uint64(data)
		pathOffset := uint64(binary.LittleEndian.Uint32(data[24:]))
		name, err := readDyldCString(c.primary.file, c.primary.size, pathOffset)
		if err != nil {
			return nil, err
		}
		if name != path {
			continue
		}
		mapping, err := c.mappingForAddress(address)
		if err != nil {
			return nil, err
		}
		return &dyldImage{
			member:  mapping.member,
			address: address,
			offset:  mapping.fileOffset + address - mapping.address,
		}, nil
	}
	return nil, fmt.Errorf("image was not found")
}
