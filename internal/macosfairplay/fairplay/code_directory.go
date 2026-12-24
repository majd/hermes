package fairplay

import (
	"bytes"
	"crypto/sha1" // #nosec G505 -- CodeDirectory compatibility.
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"fmt"
)

func hashCodePage(hashType byte, payload []byte) ([]byte, error) {
	switch hashType {
	case 1:
		v := sha1.Sum(payload)
		return v[:], nil
	case 2, 3:
		v := sha256.Sum256(payload)
		return v[:], nil
	case 4:
		v := sha512.Sum384(payload)
		return v[:], nil
	}
	return nil, fmt.Errorf("unsupported CodeDirectory hash type %d", hashType)
}

func auditCodeDirectories(executable []byte, layout machoLayout) ([]codeDirectoryAudit, error) {
	return auditCodeDirectoriesMode(executable, layout, false)
}

// auditPreEncryptionCodeDirectories compares the candidate plaintext with the
// available pre-encryption hashes in embedded CodeDirectories. A genuinely
// absent table is skipped; ordinary code hashes are not a substitute.
func auditPreEncryptionCodeDirectories(executable []byte, layout machoLayout) ([]codeDirectoryAudit, error) {
	return auditCodeDirectoriesMode(executable, layout, true)
}

func auditCodeDirectoriesMode(executable []byte, layout machoLayout, preEncryption bool) ([]codeDirectoryAudit, error) {
	signatureEnd := uint64(layout.signatureOffset) + uint64(layout.signatureSize)
	cryptEnd := uint64(layout.cryptOffset) + uint64(layout.cryptSize)
	if !validAuditRanges(uint64(len(executable)), signatureEnd, cryptEnd, layout.cryptSize) {
		return nil, fmt.Errorf("invalid Mach-O audit ranges")
	}
	sig := executable[uint64(layout.signatureOffset):signatureEnd]
	if len(sig) < 12 || binary.BigEndian.Uint32(sig[:4]) != csMagicEmbeddedSignature {
		return nil, fmt.Errorf("invalid embedded signature")
	}
	total, count := int(binary.BigEndian.Uint32(sig[4:8])), int(binary.BigEndian.Uint32(sig[8:12]))
	if total > len(sig) || 12+count*8 > total {
		return nil, fmt.Errorf("invalid embedded signature geometry")
	}
	reports := make([]codeDirectoryAudit, 0)
	directories := 0
	for i := range count {
		offset := int(binary.BigEndian.Uint32(sig[16+i*8 : 20+i*8]))
		if offset+8 > total {
			return nil, fmt.Errorf("signature item exceeds superblob")
		}
		magic, length := binary.BigEndian.Uint32(sig[offset:offset+4]), int(binary.BigEndian.Uint32(sig[offset+4:offset+8]))
		if !validSignatureItem(offset, length, total) {
			return nil, fmt.Errorf("signature item has invalid length")
		}
		if magic != csMagicCodeDirectory {
			continue
		}
		dir := sig[offset : offset+length]
		report, include, err := auditCodeDirectory(executable, dir, layout, cryptEnd, preEncryption)
		if err != nil {
			return nil, err
		}
		directories++
		if include {
			reports = append(reports, report)
		}
	}
	if directories == 0 {
		return nil, fmt.Errorf("embedded signature contains no CodeDirectory")
	}
	return reports, nil
}

func validAuditRanges(size, signatureEnd, cryptEnd uint64, cryptSize uint32) bool {
	return signatureEnd <= size && cryptEnd <= size && cryptSize != 0
}

func validSignatureItem(offset, length, total int) bool {
	return length >= 8 && offset <= total && length <= total-offset
}

func auditCodeDirectory(executable, directory []byte, layout machoLayout, cryptEnd uint64, preEncryption bool) (codeDirectoryAudit, bool, error) {
	if len(directory) < 44 {
		return codeDirectoryAudit{}, false, fmt.Errorf("CodeDirectory is truncated")
	}
	version := binary.BigEndian.Uint32(directory[8:12])
	headerSize, err := codeDirectoryHeaderSize(directory, version)
	if err != nil {
		return codeDirectoryAudit{}, false, err
	}
	codeLimit := uint64(binary.BigEndian.Uint32(directory[32:36]))
	if version >= 0x20300 && codeLimit == 0 {
		codeLimit = binary.BigEndian.Uint64(directory[56:64])
	}
	hashOffset := uint64(binary.BigEndian.Uint32(directory[16:20]))
	codeSlots := uint64(binary.BigEndian.Uint32(directory[28:32]))
	hashSize, hashType, shift := int(directory[36]), directory[37], directory[39]
	if !validCodeDirectoryGeometry(hashType, hashSize, shift, codeLimit, cryptEnd, uint64(len(executable))) {
		return codeDirectoryAudit{}, false, fmt.Errorf("CodeDirectory geometry is invalid")
	}
	pageSize := uint64(1) << shift
	if shift == 0 {
		pageSize = codeLimit
	}
	firstSlot, lastSlot := uint64(layout.cryptOffset)/pageSize, (cryptEnd+pageSize-1)/pageSize
	if !validCodeDirectoryTable(codeSlots, codeLimit, pageSize, lastSlot, hashOffset, uint64(headerSize), uint64(hashSize), uint64(len(directory))) {
		return codeDirectoryAudit{}, false, fmt.Errorf("CodeDirectory table is truncated")
	}
	if preEncryption {
		if version < 0x20500 || binary.BigEndian.Uint32(directory[92:96]) == 0 {
			return codeDirectoryAudit{}, false, nil
		}
		hashOffset = uint64(binary.BigEndian.Uint32(directory[92:96]))
		if hashOffset < uint64(headerSize) || hashOffset > uint64(len(directory)) || codeSlots*uint64(hashSize) > uint64(len(directory))-hashOffset {
			return codeDirectoryAudit{}, false, fmt.Errorf("CodeDirectory pre-encryption table is invalid or truncated")
		}
	}
	matched, err := auditDirectorySlots(executable, directory, hashOffset, firstSlot, lastSlot, pageSize, codeLimit, hashType, hashSize)
	report := codeDirectoryAudit{hashType, hashSize, int(pageSize), int(firstSlot), int(lastSlot - firstSlot), matched}
	return report, true, err
}

func validCodeDirectoryGeometry(hashType byte, hashSize int, shift byte, codeLimit, cryptEnd, executableSize uint64) bool {
	return map[byte]int{1: 20, 2: 32, 3: 20, 4: 48}[hashType] == hashSize && shift <= 30 && codeLimit >= cryptEnd && codeLimit <= executableSize
}

func validCodeDirectoryTable(codeSlots, codeLimit, pageSize, lastSlot, hashOffset, headerSize, hashSize, directorySize uint64) bool {
	return codeSlots == (codeLimit+pageSize-1)/pageSize && lastSlot <= codeSlots && hashOffset >= headerSize && hashOffset <= directorySize && codeSlots*hashSize <= directorySize-hashOffset
}

func codeDirectoryHeaderSize(directory []byte, version uint32) (int, error) {
	headerSize := 44
	for threshold, size := range map[uint32]int{0x20100: 48, 0x20200: 52, 0x20300: 64, 0x20400: 88, 0x20500: 96, 0x20600: 108} {
		if version >= threshold {
			headerSize = max(headerSize, size)
		}
	}
	if len(directory) < headerSize {
		return 0, fmt.Errorf("extended CodeDirectory is truncated")
	}
	if version >= 0x20100 && binary.BigEndian.Uint32(directory[44:48]) != 0 {
		return 0, fmt.Errorf("unsupported scattered CodeDirectory")
	}
	return headerSize, nil
}

func auditDirectorySlots(executable, directory []byte, hashOffset, firstSlot, lastSlot, pageSize, codeLimit uint64, hashType byte, hashSize int) (int, error) {
	matched := 0
	for slot := firstSlot; slot < lastSlot; slot++ {
		start, end := slot*pageSize, min((slot+1)*pageSize, codeLimit)
		actual, err := hashCodePage(hashType, executable[start:end])
		if err != nil {
			return 0, err
		}
		expected := directory[hashOffset+slot*uint64(hashSize) : hashOffset+(slot+1)*uint64(hashSize)]
		if bytes.Equal(actual[:hashSize], expected) {
			matched++
		}
	}
	return matched, nil
}
