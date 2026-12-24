package fairplay

import (
	"bytes" // #nosec G505 -- CodeDirectory compatibility.
	"encoding/binary"
	"fmt"
)

const (
	mhMagic32                          = 0xfeedface
	mhMagic64                          = 0xfeedfacf
	mhCigam32                          = 0xcefaedfe
	mhCigam64                          = 0xcffaedfe
	fatMagic                           = 0xcafebabe
	fatCigam                           = 0xbebafeca
	fatMagic64                         = 0xcafebabf
	fatCigam64                         = 0xbfbafeca
	cpuTypeARM                  uint32 = 0x0000000c
	cpuTypeARM64                uint32 = 0x0100000c
	cpuTypeARM64_32             uint32 = 0x0200000c
	lcCodeSignature                    = 0x1d
	lcSegment                          = 0x01
	lcSegment64                        = 0x19
	lcEncryptionInfo                   = 0x21
	lcEncryptionInfo64                 = 0x2c
	sectionAttrPureInstructions        = 0x80000000
	sectionAttrSomeInstructions        = 0x00000400
	csMagicEmbeddedSignature           = 0xfade0cc0
	csMagicCodeDirectory               = 0xfade0c02
)

type machoLayout struct {
	cpuType, cpuSubtype            uint32
	cryptOffset, cryptSize         uint32
	cryptID                        uint32
	cryptIDOffset                  int
	signatureOffset, signatureSize uint32
	instructionRanges              []machoFileRange
}

type machoFileRange struct {
	offset, size     uint64
	segment, section string
	flags            uint32
}

func machoName(value []byte) string {
	if index := bytes.IndexByte(value, 0); index >= 0 {
		value = value[:index]
	}
	return string(value)
}

func sameMachoLayout(left, right machoLayout) bool {
	if left.cpuType != right.cpuType || left.cpuSubtype != right.cpuSubtype ||
		left.cryptOffset != right.cryptOffset || left.cryptSize != right.cryptSize ||
		left.cryptID != right.cryptID || left.cryptIDOffset != right.cryptIDOffset ||
		left.signatureOffset != right.signatureOffset || left.signatureSize != right.signatureSize ||
		len(left.instructionRanges) != len(right.instructionRanges) {
		return false
	}
	for index := range left.instructionRanges {
		if left.instructionRanges[index] != right.instructionRanges[index] {
			return false
		}
	}
	return true
}

type machoSlice struct {
	offset, size uint64
	layout       machoLayout
}

func machoArchitecture(cpuType, cpuSubtype uint32) string {
	switch cpuType {
	case cpuTypeARM:
		switch cpuSubtype & 0xff {
		case 6:
			return "armv6"
		case 9:
			return "armv7"
		case 10:
			return "armv7f"
		case 11:
			return "armv7s"
		case 12:
			return "armv7k"
		case 13:
			return "armv8"
		default:
			return "arm"
		}
	case cpuTypeARM64:
		if cpuSubtype&0xff == 2 {
			return "arm64e"
		}
		return "arm64"
	case cpuTypeARM64_32:
		return "arm64_32"
	default:
		return fmt.Sprintf("cpu-%#x", cpuType)
	}
}

func parseThinMachO(blob []byte, totalSize uint64) (machoLayout, error) {
	var result machoLayout
	if len(blob) < 4 {
		return result, fmt.Errorf("Mach-O header is truncated")
	}
	headerSize, ok := thinMachOHeaderSize(binary.LittleEndian.Uint32(blob[:4]))
	if !ok {
		return result, fmt.Errorf("expected thin little-endian Mach-O")
	}
	if len(blob) < headerSize || totalSize < uint64(headerSize) {
		return result, fmt.Errorf("Mach-O header is truncated")
	}
	result.cpuType = binary.LittleEndian.Uint32(blob[4:8])
	result.cpuSubtype = binary.LittleEndian.Uint32(blob[8:12])
	ncmds := int(binary.LittleEndian.Uint32(blob[16:20]))
	commandsSize := int(binary.LittleEndian.Uint32(blob[20:24]))
	commandsEnd := headerSize + commandsSize
	if commandsEnd < headerSize || commandsEnd > len(blob) || uint64(commandsEnd) > totalSize {
		return result, fmt.Errorf("Mach-O load commands are truncated")
	}
	if ncmds > commandsSize/8 {
		return result, fmt.Errorf("Mach-O load-command count is invalid")
	}
	cursor := headerSize
	encryption, signature := false, false
	for range ncmds {
		if cursor+8 > commandsEnd {
			return result, fmt.Errorf("Mach-O load command header is truncated")
		}
		command := binary.LittleEndian.Uint32(blob[cursor : cursor+4])
		size := int(binary.LittleEndian.Uint32(blob[cursor+4 : cursor+8]))
		if !validLoadCommandSize(size, cursor, commandsEnd) {
			return result, fmt.Errorf("Mach-O load command has invalid size")
		}
		if err := parseMachOLoadCommand(blob[cursor:cursor+size], command, totalSize, cursor, &result, &encryption, &signature); err != nil {
			return result, err
		}
		cursor += size
	}
	if cursor != commandsEnd {
		return result, fmt.Errorf("Mach-O load commands do not fill header")
	}
	if err := validateEncryptedLayout(result, binary.LittleEndian.Uint32(blob[:4]), totalSize, commandsEnd, encryption, signature); err != nil {
		return result, err
	}
	return result, nil
}

func thinMachOHeaderSize(magic uint32) (int, bool) {
	switch magic {
	case mhMagic32:
		return 28, true
	case mhMagic64:
		return 32, true
	default:
		return 0, false
	}
}

func validLoadCommandSize(size, cursor, commandsEnd int) bool {
	return size >= 8 && cursor <= commandsEnd && size <= commandsEnd-cursor
}

func parseMachOLoadCommand(commandData []byte, command uint32, totalSize uint64, cursor int, result *machoLayout, encryption, signature *bool) error {
	switch command {
	case lcSegment, lcSegment64:
		return parseInstructionSections(commandData, command, totalSize, result)
	case lcEncryptionInfo, lcEncryptionInfo64:
		minimum := 20
		if command == lcEncryptionInfo64 {
			minimum = 24
		}
		if len(commandData) < minimum || *encryption {
			return fmt.Errorf("Mach-O encryption command is invalid")
		}
		result.cryptOffset = binary.LittleEndian.Uint32(commandData[8:12])
		result.cryptSize = binary.LittleEndian.Uint32(commandData[12:16])
		result.cryptID = binary.LittleEndian.Uint32(commandData[16:20])
		result.cryptIDOffset, *encryption = cursor+16, true
	case lcCodeSignature:
		if len(commandData) < 16 || *signature {
			return fmt.Errorf("Mach-O code-signature command is invalid")
		}
		result.signatureOffset = binary.LittleEndian.Uint32(commandData[8:12])
		result.signatureSize = binary.LittleEndian.Uint32(commandData[12:16])
		*signature = true
	}
	return nil
}

func parseInstructionSections(data []byte, command uint32, totalSize uint64, result *machoLayout) error {
	headerSize, sectionSize, countOffset, fileOffset, byteSize, flagsOffset := 56, 68, 48, 40, 36, 56
	if command == lcSegment64 {
		headerSize, sectionSize, countOffset, fileOffset, byteSize, flagsOffset = 72, 80, 64, 48, 40, 64
	}
	if len(data) < headerSize {
		return fmt.Errorf("Mach-O segment command is truncated")
	}
	count := int(binary.LittleEndian.Uint32(data[countOffset : countOffset+4]))
	if count > (len(data)-headerSize)/sectionSize || headerSize+count*sectionSize != len(data) {
		return fmt.Errorf("Mach-O segment section table is invalid")
	}
	for index := range count {
		section := data[headerSize+index*sectionSize : headerSize+(index+1)*sectionSize]
		flags := binary.LittleEndian.Uint32(section[flagsOffset : flagsOffset+4])
		if flags&(sectionAttrPureInstructions|sectionAttrSomeInstructions) == 0 {
			continue
		}
		offset := uint64(binary.LittleEndian.Uint32(section[fileOffset : fileOffset+4]))
		size := uint64(binary.LittleEndian.Uint32(section[byteSize : byteSize+4]))
		if command == lcSegment64 {
			size = binary.LittleEndian.Uint64(section[byteSize : byteSize+8])
		}
		if size == 0 {
			continue
		}
		candidate := machoFileRange{offset: offset, size: size, section: machoName(section[:16]), segment: machoName(section[16:32]), flags: flags}
		if offset > totalSize || size > totalSize-offset || overlapsInstructionRange(candidate, result.instructionRanges) {
			return fmt.Errorf("Mach-O instruction section exceeds or overlaps file")
		}
		result.instructionRanges = append(result.instructionRanges, candidate)
	}
	return nil
}

func overlapsInstructionRange(candidate machoFileRange, ranges []machoFileRange) bool {
	for _, previous := range ranges {
		if candidate.offset < previous.offset+previous.size && previous.offset < candidate.offset+candidate.size {
			return true
		}
	}
	return false
}

func validateEncryptedLayout(result machoLayout, magic uint32, totalSize uint64, commandsEnd int, encryption, signature bool) error {
	if !encryption || result.cryptID == 0 {
		return nil
	}
	validCPU := validEncryptedCPU(magic, result.cpuType)
	if result.cryptID != 1 || !validCPU {
		return fmt.Errorf("unsupported encrypted Mach-O architecture or cryptid")
	}
	if !signature {
		return fmt.Errorf("Mach-O has no code-signature command")
	}
	cryptEnd := uint64(result.cryptOffset) + uint64(result.cryptSize)
	signatureEnd := uint64(result.signatureOffset) + uint64(result.signatureSize)
	if cryptEnd > totalSize || signatureEnd > totalSize {
		return fmt.Errorf("Mach-O range exceeds file")
	}
	if !alignedEncryptedRange(result.cryptOffset, result.cryptSize) {
		return fmt.Errorf("Mach-O encrypted range must be nonempty and 4 KiB aligned")
	}
	if uint64(result.cryptOffset) < uint64(commandsEnd) || cryptEnd > uint64(result.signatureOffset) {
		return fmt.Errorf("Mach-O encrypted range overlaps headers or signature")
	}
	return nil
}

func validEncryptedCPU(magic, cpuType uint32) bool {
	return magic == mhMagic32 && (cpuType == cpuTypeARM || cpuType == cpuTypeARM64_32) || magic == mhMagic64 && cpuType == cpuTypeARM64
}

func alignedEncryptedRange(offset, size uint32) bool {
	return size != 0 && size%pageBytes == 0 && offset%pageBytes == 0
}

func isFatMachO(blob []byte) bool {
	if len(blob) < 4 {
		return false
	}
	switch binary.BigEndian.Uint32(blob[:4]) {
	case fatMagic, fatCigam, fatMagic64, fatCigam64:
		return true
	default:
		return false
	}
}

func isKnownUnsupportedMachO(blob []byte) bool {
	if len(blob) < 4 {
		return false
	}
	switch binary.LittleEndian.Uint32(blob[:4]) {
	case mhCigam32, mhCigam64:
		return true
	default:
		return false
	}
}

func parseMachOSlices(blob []byte, totalSize uint64) ([]machoSlice, error) {
	if len(blob) < 4 {
		return nil, fmt.Errorf("Mach-O header is truncated")
	}
	switch binary.LittleEndian.Uint32(blob[:4]) {
	case mhMagic32, mhMagic64:
		layout, err := parseThinMachO(blob, totalSize)
		if err != nil {
			return nil, err
		}
		return []machoSlice{{size: totalSize, layout: layout}}, nil
	case mhCigam32, mhCigam64:
		return nil, fmt.Errorf("big-endian thin Mach-O is unsupported")
	}
	if !isFatMachO(blob) {
		return nil, fmt.Errorf("expected Mach-O image")
	}
	if uint64(len(blob)) != totalSize {
		return nil, fmt.Errorf("universal Mach-O must be read completely")
	}
	order, is64, entrySize := fatMachOFormat(binary.BigEndian.Uint32(blob[:4]))
	if len(blob) < 8 {
		return nil, fmt.Errorf("universal Mach-O header is truncated")
	}
	count := int(order.Uint32(blob[4:8]))
	if !validFatSliceCount(count, len(blob), entrySize) {
		return nil, fmt.Errorf("universal Mach-O architecture count is invalid")
	}
	tableEnd := uint64(8 + count*entrySize)
	slices := make([]machoSlice, 0, count)
	for index := range count {
		entry := blob[8+index*entrySize : 8+(index+1)*entrySize]
		cpuType, cpuSubtype, offset, size, err := parseFatSliceEntry(entry, order, is64, tableEnd, totalSize, slices)
		if err != nil {
			return nil, fmt.Errorf("universal Mach-O architecture %d: %w", index, err)
		}
		layout, err := parseThinMachO(blob[offset:offset+size], size)
		if err != nil {
			return nil, fmt.Errorf("universal Mach-O architecture %d: %w", index, err)
		}
		if layout.cpuType != cpuType || layout.cpuSubtype != cpuSubtype {
			return nil, fmt.Errorf("universal Mach-O architecture %d does not match its slice", index)
		}
		slices = append(slices, machoSlice{offset: offset, size: size, layout: layout})
	}
	return slices, nil
}

func validFatSliceCount(count, size, entrySize int) bool {
	return count > 0 && count <= 32 && count <= (size-8)/entrySize
}

func fatMachOFormat(magic uint32) (binary.ByteOrder, bool, int) {
	var order binary.ByteOrder = binary.BigEndian
	if magic == fatCigam || magic == fatCigam64 {
		order = binary.LittleEndian
	}
	is64 := magic == fatMagic64 || magic == fatCigam64
	if is64 {
		return order, true, 32
	}
	return order, false, 20
}

func parseFatSliceEntry(entry []byte, order binary.ByteOrder, is64 bool, tableEnd, totalSize uint64, previous []machoSlice) (uint32, uint32, uint64, uint64, error) {
	cpuType, cpuSubtype := order.Uint32(entry[:4]), order.Uint32(entry[4:8])
	offset, size := uint64(order.Uint32(entry[8:12])), uint64(order.Uint32(entry[12:16]))
	alignOffset := 16
	if is64 {
		offset, size, alignOffset = order.Uint64(entry[8:16]), order.Uint64(entry[16:24]), 24
	}
	align := order.Uint32(entry[alignOffset : alignOffset+4])
	if size == 0 || offset < tableEnd || offset > totalSize || size > totalSize-offset {
		return 0, 0, 0, 0, fmt.Errorf("invalid bounds")
	}
	if align > 63 || offset&((uint64(1)<<align)-1) != 0 {
		return 0, 0, 0, 0, fmt.Errorf("misaligned slice")
	}
	for _, item := range previous {
		if offset < item.offset+item.size && item.offset < offset+size {
			return 0, 0, 0, 0, fmt.Errorf("architectures overlap")
		}
	}
	return cpuType, cpuSubtype, offset, size, nil
}

type codeDirectoryAudit struct {
	HashType     byte `json:"hash_type"`
	HashSize     int  `json:"hash_size"`
	PageSize     int  `json:"page_size"`
	FirstSlot    int  `json:"first_slot"`
	SlotCount    int  `json:"slot_count"`
	MatchedSlots int  `json:"matched_slots"`
}
