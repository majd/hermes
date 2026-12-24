package assets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/go-compressions/lzfse"
)

func (r *aeaReader) indexClusters(offset int64, clusterMAC aeaMAC, root aeaRootHeader, sourceSize int64) error {
	const segmentHeaderSize = 8 + sha256.Size
	headerSize := int64(segmentHeaderSize*root.SegmentsPerCluster + sha256.Size + sha256.Size*root.SegmentsPerCluster)
	outputSize := uint64(0)
	clusterIndex := uint32(0)
	for outputSize < root.FileSize {
		decryptedHeaders, segmentMACData, nextClusterMAC, err := r.readClusterHeaders(offset, headerSize, segmentHeaderSize, clusterIndex, clusterMAC, root, sourceSize)
		if err != nil {
			return err
		}
		dataOffset := offset + headerSize
		for segmentIndex := range root.SegmentsPerCluster {
			nextOffset, added, err := r.indexSegment(dataOffset, decryptedHeaders, segmentMACData, segmentHeaderSize, clusterIndex, segmentIndex, root, sourceSize)
			if err != nil {
				return err
			}
			dataOffset, outputSize = nextOffset, outputSize+added
			if outputSize > root.FileSize {
				return errors.New("AEA segment data exceeds the declared output size")
			}
		}
		offset = dataOffset
		clusterMAC = nextClusterMAC
		clusterIndex++
	}
	if outputSize != root.FileSize {
		return fmt.Errorf("AEA segment data has size %d, expected %d", outputSize, root.FileSize)
	}
	return nil
}

func (r *aeaReader) readClusterHeaders(offset, headerSize int64, segmentHeaderSize int, clusterIndex uint32, clusterMAC aeaMAC, root aeaRootHeader, sourceSize int64) ([]byte, []byte, aeaMAC, error) {
	if offset < 0 || headerSize > sourceSize-offset {
		return nil, nil, aeaMAC{}, errors.New("AEA cluster header extends beyond the encrypted image")
	}
	headerData := make([]byte, headerSize)
	if _, err := r.source.ReadAt(headerData, offset); err != nil {
		return nil, nil, aeaMAC{}, fmt.Errorf("read AEA cluster %d header: %w", clusterIndex, err)
	}
	clusterKey, err := deriveAEAKey(r.mainKey, nil, binary.LittleEndian.AppendUint32([]byte(aeaClusterKeyInfo), clusterIndex), len(r.mainKey))
	if err != nil {
		return nil, nil, aeaMAC{}, fmt.Errorf("derive AEA cluster %d key: %w", clusterIndex, err)
	}
	headerKey, err := deriveAEAHeaderKey(clusterKey, []byte(aeaClusterHeaderKeyInfo))
	if err != nil {
		return nil, nil, aeaMAC{}, fmt.Errorf("derive AEA cluster %d header key: %w", clusterIndex, err)
	}
	encryptedSize := int(root.SegmentsPerCluster) * segmentHeaderSize
	encrypted, macData := headerData[:encryptedSize], headerData[encryptedSize+sha256.Size:]
	var nextMAC aeaMAC
	copy(nextMAC[:], headerData[encryptedSize:encryptedSize+sha256.Size])
	salt := append(append(make([]byte, 0, len(nextMAC)+len(macData)), nextMAC[:]...), macData...)
	computed := calculateAEAMAC(headerKey.MAC[:], encrypted, salt)
	if !hmac.Equal(clusterMAC[:], computed[:]) {
		return nil, nil, aeaMAC{}, fmt.Errorf("AEA cluster %d failed authentication", clusterIndex)
	}
	decrypted, err := decryptAEACTR(encrypted, headerKey.Key[:], headerKey.IV[:])
	return decrypted, macData, nextMAC, err
}

func (r *aeaReader) indexSegment(dataOffset int64, headers, macData []byte, headerSize int, clusterIndex, segmentIndex uint32, root aeaRootHeader, sourceSize int64) (int64, uint64, error) {
	start := int(segmentIndex) * headerSize
	var header aeaSegmentHeader
	if err := binary.Read(bytes.NewReader(headers[start:start+headerSize]), binary.LittleEndian, &header); err != nil {
		return dataOffset, 0, fmt.Errorf("decode AEA cluster %d segment %d header: %w", clusterIndex, segmentIndex, err)
	}
	if header.DecompressedSize == 0 {
		if header.CompressedSize != 0 {
			return dataOffset, 0, fmt.Errorf("AEA cluster %d segment %d has compressed data without output", clusterIndex, segmentIndex)
		}
		return dataOffset, 0, nil
	}
	if header.DecompressedSize > root.SegmentSize || header.CompressedSize == 0 || int64(header.CompressedSize) > sourceSize-dataOffset {
		return dataOffset, 0, fmt.Errorf("AEA cluster %d segment %d has invalid sizes", clusterIndex, segmentIndex)
	}
	globalIndex := uint64(clusterIndex)*uint64(root.SegmentsPerCluster) + uint64(segmentIndex)
	outputOffset := int64(globalIndex * uint64(root.SegmentSize))
	if globalIndex >= uint64(len(r.segments)) || uint64(outputOffset)+uint64(header.DecompressedSize) > root.FileSize {
		return dataOffset, 0, fmt.Errorf("AEA cluster %d segment %d is outside the declared output", clusterIndex, segmentIndex)
	}
	var segmentMAC aeaMAC
	copy(segmentMAC[:], macData[int(segmentIndex)*sha256.Size:(int(segmentIndex)+1)*sha256.Size])
	r.segments[globalIndex] = aeaSegment{inputOffset: dataOffset, outputOffset: outputOffset, compressedSize: header.CompressedSize, decompressedSize: header.DecompressedSize, checksum: header.Checksum, mac: segmentMAC, cluster: clusterIndex, index: segmentIndex}
	return dataOffset + int64(header.CompressedSize), uint64(header.DecompressedSize), nil
}

func (r *aeaReader) ReadAt(data []byte, offset int64) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if offset < 0 {
		return 0, errors.New("negative AEA output offset")
	}
	if offset >= r.size {
		return 0, io.EOF
	}
	wanted := len(data)
	if remaining := r.size - offset; int64(wanted) > remaining {
		wanted = int(remaining)
	}
	written := 0
	for written < wanted {
		segmentIndex := int((offset + int64(written)) / int64(r.segmentSize))
		if segmentIndex >= len(r.segments) {
			return written, errors.New("AEA segment index is incomplete")
		}
		segment := r.segments[segmentIndex]
		if segment.decompressedSize == 0 {
			return written, fmt.Errorf("AEA segment %d is missing", segmentIndex)
		}
		decoded, err := r.decodeSegment(segmentIndex, segment)
		if err != nil {
			return written, err
		}
		inside := int(offset + int64(written) - segment.outputOffset)
		if inside < 0 || inside >= len(decoded) {
			return written, errors.New("AEA segment has an invalid output offset")
		}
		count := min(wanted-written, len(decoded)-inside)
		copy(data[written:written+count], decoded[inside:inside+count])
		written += count
	}
	if wanted != len(data) {
		return written, io.EOF
	}
	return written, nil
}

func (r *aeaReader) decodeSegment(cacheIndex int, segment aeaSegment) ([]byte, error) {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	if data, ok := r.cache[cacheIndex]; ok {
		return data, nil
	}
	encrypted := make([]byte, segment.compressedSize)
	if _, err := r.source.ReadAt(encrypted, segment.inputOffset); err != nil {
		return nil, fmt.Errorf("read AEA cluster %d segment %d: %w", segment.cluster, segment.index, err)
	}
	clusterKey, err := deriveAEAKey(r.mainKey, nil, binary.LittleEndian.AppendUint32([]byte(aeaClusterKeyInfo), segment.cluster), len(r.mainKey))
	if err != nil {
		return nil, fmt.Errorf("derive AEA cluster %d key: %w", segment.cluster, err)
	}
	segmentKey, err := deriveAEAHeaderKey(clusterKey, binary.LittleEndian.AppendUint32([]byte(aeaSegmentKeyInfo), segment.index))
	if err != nil {
		return nil, fmt.Errorf("derive AEA cluster %d segment %d key: %w", segment.cluster, segment.index, err)
	}
	computedMAC := calculateAEAMAC(segmentKey.MAC[:], encrypted, nil)
	if !hmac.Equal(segment.mac[:], computedMAC[:]) {
		return nil, fmt.Errorf("AEA cluster %d segment %d failed authentication", segment.cluster, segment.index)
	}
	compressed, err := decryptAEACTR(encrypted, segmentKey.Key[:], segmentKey.IV[:])
	if err != nil {
		return nil, fmt.Errorf("decrypt AEA cluster %d segment %d: %w", segment.cluster, segment.index, err)
	}
	decoded, err := decodeAEASegment(compressed, segment)
	if err != nil {
		return nil, err
	}
	if sha256.Sum256(decoded) != segment.checksum {
		return nil, fmt.Errorf("AEA cluster %d segment %d failed checksum verification", segment.cluster, segment.index)
	}
	r.cacheSegment(cacheIndex, decoded)
	return decoded, nil
}

func decodeAEASegment(compressed []byte, segment aeaSegment) ([]byte, error) {
	if segment.compressedSize == segment.decompressedSize {
		return compressed, nil
	}
	decoded, err := lzfse.Decompress(compressed)
	if err != nil && strings.Contains(err.Error(), "fse: stream too short") {
		if padded, padErr := padLZFSEStreams(compressed); padErr == nil {
			decoded, err = lzfse.Decompress(padded)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("decompress AEA cluster %d segment %d: %w", segment.cluster, segment.index, err)
	}
	if len(decoded) != int(segment.decompressedSize) {
		return nil, fmt.Errorf("decompress AEA cluster %d segment %d: produced %d bytes, expected %d", segment.cluster, segment.index, len(decoded), segment.decompressedSize)
	}
	return decoded, nil
}

func (r *aeaReader) cacheSegment(index int, data []byte) {
	if len(r.cacheOrder) == aeaDecodedSegmentCacheCount {
		delete(r.cache, r.cacheOrder[0])
		copy(r.cacheOrder, r.cacheOrder[1:])
		r.cacheOrder = r.cacheOrder[:len(r.cacheOrder)-1]
	}
	r.cache[index] = data
	r.cacheOrder = append(r.cacheOrder, index)
}

func deriveAEAKey(key, salt, info []byte, size int) ([]byte, error) {
	derived, err := hkdf.Key(sha256.New, key, salt, string(info), size)
	if err != nil {
		return nil, fmt.Errorf("expand AEA key: %w", err)
	}
	return derived, nil
}

func deriveAEAHeaderKey(key, info []byte) (aeaHeaderKey, error) {
	var headerKey aeaHeaderKey
	derived, err := deriveAEAKey(key, nil, info, binary.Size(headerKey))
	if err != nil {
		return aeaHeaderKey{}, fmt.Errorf("derive AEA header key: %w", err)
	}
	if err := binary.Read(bytes.NewReader(derived), binary.LittleEndian, &headerKey); err != nil {
		return aeaHeaderKey{}, fmt.Errorf("decode AEA header key: %w", err)
	}
	return headerKey, nil
}

func calculateAEAMAC(key, data, salt []byte) aeaMAC {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(salt)
	_, _ = mac.Write(data)
	var length [8]byte
	binary.LittleEndian.PutUint64(length[:], uint64(len(salt)))
	_, _ = mac.Write(length[:])
	return aeaMAC(mac.Sum(nil))
}

func decryptAEACTR(data, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("initialize AEA cipher: %w", err)
	}
	decrypted := make([]byte, len(data))
	cipher.NewCTR(block, iv).XORKeyStream(decrypted, data)
	return decrypted, nil
}

func readBinaryAt(source io.ReaderAt, offset int64, value any) error {
	size := binary.Size(value)
	if size < 0 {
		return errors.New("invalid binary value")
	}
	data := make([]byte, size)
	if _, err := source.ReadAt(data, offset); err != nil {
		return fmt.Errorf("read binary value: %w", err)
	}
	if err := binary.Read(bytes.NewReader(data), binary.LittleEndian, value); err != nil {
		return fmt.Errorf("decode binary value: %w", err)
	}
	return nil
}
