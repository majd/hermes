package assets

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"
	"sync"

	"github.com/majd/go-apfs/pkg/disk"
	"github.com/majd/go-apfs/types"
)

func (e *apfsExtractor) filesystemChild(entry types.NodeEntry) (types.BTreeNodePhys, uint64, error) {
	var objectID types.OidT
	var expectedHash *[sha256.Size]byte
	switch value := entry.Val.(type) {
	case types.BTreeNodeIndexNodeValT:
		objectID = types.OidT(e.rootTreeBase + uint64(value.ChildOid))
		expectedHash = &value.ChildHash
	case uint64:
		objectID = types.OidT(value)
	default:
		return types.BTreeNodePhys{}, 0, fmt.Errorf("sealed filesystem tree contains an invalid child reference")
	}
	mapping, err := e.volumeOMap.GetOMapEntry(e.device, objectID, e.transactionID)
	if err != nil {
		return types.BTreeNodePhys{}, 0, fmt.Errorf("resolve filesystem child %#x: %w", objectID, err)
	}
	if expectedHash != nil {
		raw := make([]byte, apfsBlockSize)
		if _, err := readAPFSBlock(e.device, raw, mapping.Val.Paddr); err != nil {
			return types.BTreeNodePhys{}, 0, fmt.Errorf("read filesystem child %#x: %w", objectID, err)
		}
		if digest := sha256.Sum256(raw); digest != *expectedHash {
			return types.BTreeNodePhys{}, 0, fmt.Errorf("filesystem child %#x failed SHA-256 verification", objectID)
		}
	}
	object, err := types.ReadObj(e.device, mapping.Val.Paddr)
	if err != nil {
		return types.BTreeNodePhys{}, 0, fmt.Errorf("decode filesystem child %#x: %w", objectID, err)
	}
	child, ok := object.Body.(types.BTreeNodePhys)
	if !ok {
		return types.BTreeNodePhys{}, 0, fmt.Errorf("filesystem child %#x is not a tree node", objectID)
	}
	return child, mapping.Val.Paddr, nil
}

func (e *apfsExtractor) physicalExtents(objectID uint64) ([]apfsExtent, error) {
	object, err := types.ReadObj(e.device, uint64(e.filesystem.Volume.FextTreeOid))
	if err != nil {
		return nil, fmt.Errorf("read physical extent tree: %w", err)
	}
	root, ok := object.Body.(types.BTreeNodePhys)
	if !ok {
		return nil, fmt.Errorf("physical extent tree root is not a tree node")
	}
	extents, err := e.collectPhysicalExtents(root, objectID, make(map[uint64]struct{}), 0)
	if err != nil {
		return nil, err
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].logical < extents[j].logical })
	return extents, nil
}

func (e *apfsExtractor) dataExtents(objectID uint64) ([]apfsExtent, error) {
	if e.filesystem.Volume.FextTreeOid != 0 {
		return e.physicalExtents(objectID)
	}
	records, err := e.recordsForObject(objectID)
	if err != nil {
		return nil, err
	}
	var extents []apfsExtent
	for _, record := range records {
		if record.Hdr.GetType() != types.APFS_TYPE_FILE_EXTENT {
			continue
		}
		key, keyOK := record.Key.(types.JFileExtentKeyT)
		value, valueOK := record.Val.(types.JFileExtentValT)
		if keyOK && valueOK {
			extents = append(extents, apfsExtent{
				logical:  key.LogicalAddr,
				physical: value.PhysBlockNum,
				length:   value.Length(),
			})
		}
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].logical < extents[j].logical })
	return extents, nil
}

func (e *apfsExtractor) collectPhysicalExtents(node types.BTreeNodePhys, objectID uint64, visited map[uint64]struct{}, depth int) ([]apfsExtent, error) {
	if depth > apfsMaximumTreeDepth {
		return nil, fmt.Errorf("physical extent tree exceeds maximum depth")
	}
	if node.IsLeaf() {
		return physicalLeafExtents(node, objectID), nil
	}
	var extents []apfsExtent
	for index, raw := range node.Entries {
		entry, ok := raw.(types.OMapNodeEntry)
		if !ok {
			return nil, fmt.Errorf("physical extent tree contains an invalid index entry")
		}
		lower := uint64(entry.Key.Oid)
		upper := ^uint64(0)
		if index+1 < len(node.Entries) {
			next, ok := node.Entries[index+1].(types.OMapNodeEntry)
			if !ok {
				return nil, fmt.Errorf("physical extent tree contains an invalid index entry")
			}
			upper = uint64(next.Key.Oid)
		}
		if objectID < lower || objectID > upper {
			continue
		}
		if _, seen := visited[entry.PAddr]; seen {
			continue
		}
		visited[entry.PAddr] = struct{}{}
		object, err := types.ReadObj(e.device, entry.PAddr)
		if err != nil {
			return nil, fmt.Errorf("read physical extent child %#x: %w", entry.PAddr, err)
		}
		child, ok := object.Body.(types.BTreeNodePhys)
		if !ok {
			return nil, fmt.Errorf("physical extent child %#x is not a tree node", entry.PAddr)
		}
		childExtents, err := e.collectPhysicalExtents(child, objectID, visited, depth+1)
		if err != nil {
			return nil, err
		}
		extents = append(extents, childExtents...)
	}
	return extents, nil
}

func physicalLeafExtents(node types.BTreeNodePhys, objectID uint64) []apfsExtent {
	var extents []apfsExtent
	for _, raw := range node.Entries {
		entry, ok := raw.(types.FextNodeEntry)
		if ok && entry.Key.PrivateID == objectID {
			extents = append(extents, apfsExtent{logical: entry.Key.LogicalAddr, physical: entry.Val.PhysBlockNum, length: entry.Val.Length()})
		}
	}
	return extents
}

func readAPFSBlock(device disk.Device, data []byte, physicalAddress uint64) (int, error) {
	var count int
	var err error
	if raw, ok := device.(*readerDevice); ok {
		count, err = raw.source.ReadAt(data, int64(physicalAddress*apfsBlockSize))
	} else {
		count, err = device.ReadAt(data, int64(physicalAddress*apfsBlockSize))
	}
	if err != nil {
		return count, fmt.Errorf("read Apple filesystem block: %w", err)
	}
	return count, nil
}

type apfsExtentReader struct {
	device  disk.Device
	extents []apfsExtent
	size    uint64
}

func newAPFSExtentReader(device disk.Device, extents []apfsExtent, size uint64) (*apfsExtentReader, error) {
	if size > math.MaxInt64 {
		return nil, fmt.Errorf("file size %d exceeds the supported maximum", size)
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].logical < extents[j].logical })
	position := uint64(0)
	for _, extent := range extents {
		if extent.length == 0 || extent.logical != position || extent.physical > ^uint64(0)/apfsBlockSize {
			return nil, fmt.Errorf("file has invalid or sparse physical extents")
		}
		physicalOffset := extent.physical * apfsBlockSize
		if physicalOffset > device.GetSize() || extent.length > device.GetSize()-physicalOffset {
			return nil, fmt.Errorf("file extent exceeds the Apple filesystem image")
		}
		position += extent.length
		if position < extent.logical {
			return nil, fmt.Errorf("file extent length overflows")
		}
	}
	if position < size {
		return nil, fmt.Errorf("file extents cover %d bytes, expected %d", position, size)
	}
	return &apfsExtentReader{device: device, extents: extents, size: size}, nil
}

func (r *apfsExtentReader) ReadAt(data []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, fmt.Errorf("negative file offset")
	}
	if len(data) == 0 {
		return 0, nil
	}
	position := uint64(offset)
	if position >= r.size {
		return 0, io.EOF
	}
	written := 0
	for written < len(data) && position < r.size {
		index := sort.Search(len(r.extents), func(index int) bool {
			extent := r.extents[index]
			return extent.logical+extent.length > position
		})
		if index == len(r.extents) || position < r.extents[index].logical {
			return written, io.ErrUnexpectedEOF
		}
		extent := r.extents[index]
		available := min(extent.logical+extent.length-position, r.size-position)
		count := min(uint64(len(data)-written), available)
		physicalOffset := extent.physical*apfsBlockSize + position - extent.logical
		n, err := r.device.ReadAt(data[written:written+int(count)], int64(physicalOffset))
		written += n
		position += uint64(n)
		if err != nil {
			return written, err
		}
		if n != int(count) {
			return written, io.ErrUnexpectedEOF
		}
	}
	if written != len(data) {
		return written, io.EOF
	}
	return written, nil
}

type decmpfsReader struct {
	ctx        context.Context
	source     io.ReaderAt
	outputSize uint64
	method     uint32
	offsets    []uint32
	mu         sync.Mutex
	cache      map[uint64][]byte
	cacheOrder []uint64
}

func newDecmpfsReader(ctx context.Context, source io.ReaderAt, sourceSize, outputSize uint64, method uint32) (*decmpfsReader, error) {
	if outputSize > math.MaxInt64 {
		return nil, fmt.Errorf("compressed file size %d exceeds the supported maximum", outputSize)
	}
	if sourceSize < 8 {
		return nil, fmt.Errorf("compressed resource fork is too small")
	}
	var first [4]byte
	if _, err := source.ReadAt(first[:], 0); err != nil {
		return nil, fmt.Errorf("read compression index: %w", err)
	}
	tableSize := uint64(binary.LittleEndian.Uint32(first[:]))
	blockCount := (outputSize + decmpfsBlockSize - 1) / decmpfsBlockSize
	expectedTableSize := (blockCount + 1) * 4
	if tableSize != expectedTableSize || tableSize > sourceSize {
		return nil, fmt.Errorf("compression index has size %d, expected %d", tableSize, expectedTableSize)
	}
	table := make([]byte, tableSize)
	if _, err := source.ReadAt(table, 0); err != nil {
		return nil, fmt.Errorf("read compression index: %w", err)
	}
	offsets := make([]uint32, blockCount+1)
	for index := range offsets {
		offsets[index] = binary.LittleEndian.Uint32(table[index*4:])
	}
	for index := range blockCount {
		start, end := uint64(offsets[index]), uint64(offsets[index+1])
		if start < tableSize || end <= start || end > sourceSize || end-start > decmpfsBlockSize+1 {
			return nil, fmt.Errorf("compressed block %d has invalid range %d..%d", index, start, end)
		}
	}
	if uint64(offsets[len(offsets)-1]) != sourceSize {
		return nil, fmt.Errorf("compressed blocks end at %d, expected %d", offsets[len(offsets)-1], sourceSize)
	}
	return &decmpfsReader{
		ctx:        ctx,
		source:     source,
		outputSize: outputSize,
		method:     method,
		offsets:    offsets,
		cache:      make(map[uint64][]byte),
	}, nil
}

func (r *decmpfsReader) ReadAt(data []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, fmt.Errorf("negative compressed file offset")
	}
	if len(data) == 0 {
		return 0, nil
	}
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	position := uint64(offset)
	if position >= r.outputSize {
		return 0, io.EOF
	}
	wanted := len(data)
	if remaining := r.outputSize - position; uint64(wanted) > remaining {
		wanted = int(remaining)
	}
	written := 0
	for written < wanted {
		blockIndex := position / decmpfsBlockSize
		block, err := r.block(blockIndex)
		if err != nil {
			return written, err
		}
		blockOffset := position % decmpfsBlockSize
		count := min(wanted-written, len(block)-int(blockOffset))
		copy(data[written:written+count], block[blockOffset:uint64(count)+blockOffset])
		written += count
		position += uint64(count)
	}
	if written != len(data) {
		return written, io.EOF
	}
	return written, nil
}
