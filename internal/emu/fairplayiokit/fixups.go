package fairplayiokit

import (
	"encoding/binary"
	"errors"
	"math"
)

const (
	fairPlayFixupMagic      = "IPATFPF2"
	fairPlayFixupHeaderSize = 16
	fairPlayFixupRecordSize = 16
	fairPlayKernelPageSize  = 0x4000
	fairPlayPageRecordSize  = 8 + fairPlayKernelPageSize
	maximumFairPlayFixups   = 1 << 20
	maximumFairPlayPages    = 1 << 12
)

type fairPlayFixup struct {
	fileOffset uint64
	target     uint64
}

type fairPlayPage struct {
	address uint64
	data    []byte
}

func parseFairPlayFixups(data []byte) ([]fairPlayFixup, []fairPlayPage, error) {
	if len(data) < fairPlayFixupHeaderSize || string(data[:8]) != fairPlayFixupMagic {
		return nil, nil, errors.New("invalid FairPlayIOKit fixup sidecar")
	}
	count := uint64(binary.LittleEndian.Uint32(data[8:12]))
	pageCount := uint64(binary.LittleEndian.Uint32(data[12:16]))
	if count == 0 || count > maximumFairPlayFixups {
		return nil, nil, errors.New("invalid FairPlayIOKit fixup count")
	}
	if pageCount > maximumFairPlayPages {
		return nil, nil, errors.New("invalid FairPlayIOKit page count")
	}
	if count > uint64((math.MaxInt-fairPlayFixupHeaderSize)/fairPlayFixupRecordSize) {
		return nil, nil, errors.New("FairPlayIOKit fixup sidecar is too large")
	}
	expected := fairPlayFixupHeaderSize + int(count)*fairPlayFixupRecordSize + int(pageCount)*fairPlayPageRecordSize
	if len(data) != expected {
		return nil, nil, errors.New("invalid FairPlayIOKit fixup sidecar size")
	}
	fixups := make([]fairPlayFixup, count)
	for index := range fixups {
		offset := fairPlayFixupHeaderSize + index*fairPlayFixupRecordSize
		fixups[index] = fairPlayFixup{
			fileOffset: binary.LittleEndian.Uint64(data[offset : offset+8]),
			target:     binary.LittleEndian.Uint64(data[offset+8 : offset+16]),
		}
		if index > 0 && fixups[index-1].fileOffset >= fixups[index].fileOffset {
			return nil, nil, errors.New("FairPlayIOKit fixups are not strictly ordered")
		}
	}
	pages := make([]fairPlayPage, pageCount)
	offset := fairPlayFixupHeaderSize + len(fixups)*fairPlayFixupRecordSize
	for index := range pages {
		pages[index].address = binary.LittleEndian.Uint64(data[offset : offset+8])
		pages[index].data = data[offset+8 : offset+fairPlayPageRecordSize]
		if pages[index].address%fairPlayKernelPageSize != 0 {
			return nil, nil, errors.New("FairPlayIOKit kernel page is not aligned")
		}
		if index > 0 && pages[index-1].address >= pages[index].address {
			return nil, nil, errors.New("FairPlayIOKit kernel pages are not strictly ordered")
		}
		offset += fairPlayPageRecordSize
	}
	return fixups, pages, nil
}
