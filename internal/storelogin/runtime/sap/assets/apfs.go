package assets

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/majd/go-apfs"
	"github.com/majd/go-apfs/pkg/disk"
	"github.com/majd/go-apfs/types"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machimage"
)

const (
	apfsObjectHeaderSize = 32
	apfsObjectTypeBTree  = 2
	apfsObjectTypeNode   = 3
	apfsObjectTypeFSTree = 14
	apfsObjectNoHeader   = 0x20000000
	apfsNodeRoot         = 0x0001
	apfsNodeNoHeader     = 0x0010
	apfsBlockSize        = 4096
	apfsMaximumTreeDepth = 32
	decmpfsLZVN          = 8
	decmpfsLZFSE         = 12
	decmpfsLZBitmap      = 14
	decmpfsBlockSize     = 64 << 10
)

type apfsExtractor struct {
	device        disk.Device
	filesystem    *apfs.APFS
	volumeOMap    types.BTreeNodePhys
	rootTreeBase  uint64
	transactionID types.XidT
}

type apfsExtent struct {
	logical  uint64
	physical uint64
	length   uint64
}

type apfsFile struct {
	io.ReaderAt
	size int64
}

func extractAPFSFiles(ctx context.Context, source io.ReaderAt, size int64, paths []string, destination string) error {
	extractor, closeExtractor, err := newAPFSExtractor(source, size)
	if err != nil {
		return err
	}
	defer func() { _ = closeExtractor() }()
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return fmt.Errorf("create Apple filesystem extraction directory: %w", err)
	}
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("extract Apple filesystem files: %w", err)
		}
		if err := extractor.extractImageFile(ctx, path, destination, filepath.Ext(path) != ".icxs"); err != nil {
			return fmt.Errorf("extract %s from Apple filesystem: %w", path, err)
		}
	}
	return nil
}

func newAPFSExtractor(source io.ReaderAt, size int64) (*apfsExtractor, func() error, error) {
	device, closeDevice, err := openAPFSDevice(source, size)
	if err != nil {
		return nil, nil, err
	}
	filesystem, err := apfs.NewAPFS(device)
	if err != nil {
		_ = closeDevice()
		return nil, nil, fmt.Errorf("open Apple filesystem: %w", err)
	}
	fail := func(err error) (*apfsExtractor, func() error, error) {
		filesystem.Close()
		_ = closeDevice()
		return nil, nil, err
	}
	volumeOMap, ok := filesystem.Volume.OMap.Body.(types.OMap)
	if !ok {
		return fail(fmt.Errorf("apple filesystem volume has an invalid object map"))
	}
	if volumeOMap.Tree == nil {
		return fail(fmt.Errorf("apple filesystem volume has no object-map tree"))
	}
	volumeOMapRoot, ok := volumeOMap.Tree.Body.(types.BTreeNodePhys)
	if !ok {
		return fail(fmt.Errorf("apple filesystem volume has an invalid object-map tree"))
	}
	extractor := &apfsExtractor{
		device:        device,
		filesystem:    filesystem,
		volumeOMap:    volumeOMapRoot,
		rootTreeBase:  uint64(filesystem.Volume.RootTreeOid),
		transactionID: filesystem.Volume.OMap.Hdr.Xid,
	}
	closeExtractor := func() error {
		filesystem.Close()
		return closeDevice()
	}
	return extractor, closeExtractor, nil
}

func (e *apfsExtractor) extractImageFile(ctx context.Context, path, destination string, thin bool) (err error) {
	file, err := e.openFile(ctx, path)
	if err != nil {
		return err
	}
	outputPath := filepath.Join(destination, filepath.Base(path))
	output, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer func() {
		if closeErr := output.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close output: %w", closeErr)
		}
		if err != nil {
			_ = os.Remove(outputPath)
		}
	}()
	offset, size := int64(0), file.size
	if thin {
		offset, size, err = machimage.ARM64Range(file, file.size)
		if err != nil {
			return fmt.Errorf("select runtime image architecture: %w", err)
		}
	}
	reader := &contextReader{ctx: ctx, reader: io.NewSectionReader(file, offset, size)}
	if _, err := io.CopyN(output, reader, size); err != nil {
		return fmt.Errorf("copy file data: %w", err)
	}
	if err := output.Sync(); err != nil {
		return fmt.Errorf("sync output: %w", err)
	}
	return nil
}

func (e *apfsExtractor) openFile(ctx context.Context, path string) (*apfsFile, error) {
	records, err := e.resolvePath(path)
	if err != nil {
		return nil, err
	}
	metadata, err := collectAPFSFileRecords(records)
	if err != nil {
		return nil, err
	}
	if metadata.inode == nil {
		return nil, fmt.Errorf("file has no inode record")
	}
	if metadata.compression != nil {
		return e.openCompressedFile(ctx, metadata)
	}
	return e.openUncompressedFile(metadata)
}

type apfsFileRecords struct {
	inode       *types.JInodeVal
	compression *types.DecmpfsDiskHeader
	resource    *types.JXattrDstreamT
	extents     []apfsExtent
}

func collectAPFSFileRecords(records []types.NodeEntry) (apfsFileRecords, error) {
	var result apfsFileRecords
	for _, record := range records {
		switch record.Hdr.GetType() {
		case types.APFS_TYPE_INODE:
			value, ok := record.Val.(types.JInodeVal)
			if ok {
				result.inode = &value
			}
		case types.APFS_TYPE_FILE_EXTENT:
			key, keyOK := record.Key.(types.JFileExtentKeyT)
			value, valueOK := record.Val.(types.JFileExtentValT)
			if keyOK && valueOK {
				result.extents = append(result.extents, apfsExtent{
					logical:  key.LogicalAddr,
					physical: value.PhysBlockNum,
					length:   value.Length(),
				})
			}
		case types.APFS_TYPE_XATTR:
			key, keyOK := record.Key.(types.JXattrKeyT)
			value, valueOK := record.Val.(types.JXattrValT)
			if !keyOK || !valueOK {
				continue
			}
			switch key.Name {
			case types.DECMPFS_XATTR_NAME:
				compression, err := types.GetDecmpfsHeader(record)
				if err != nil {
					return result, fmt.Errorf("read compression metadata: %w", err)
				}
				result.compression = compression
			case "com.apple.ResourceFork":
				stream, ok := value.Data.(types.JXattrDstreamT)
				if ok {
					result.resource = &stream
				}
			}
		}
	}
	return result, nil
}

func (e *apfsExtractor) openCompressedFile(ctx context.Context, metadata apfsFileRecords) (*apfsFile, error) {
	method := uint32(metadata.compression.CompressionType)
	if method != decmpfsLZVN && method != decmpfsLZFSE && method != decmpfsLZBitmap {
		return nil, fmt.Errorf("unsupported compression type %d", metadata.compression.CompressionType)
	}
	if metadata.resource == nil {
		return nil, fmt.Errorf("compressed file has no resource fork")
	}
	extents, err := e.dataExtents(metadata.resource.XattrObjID)
	if err != nil {
		return nil, fmt.Errorf("read resource-fork extents: %w", err)
	}
	resourceReader, err := newAPFSExtentReader(e.device, extents, metadata.resource.DStream.Size)
	if err != nil {
		return nil, err
	}
	reader, err := newDecmpfsReader(ctx, resourceReader, metadata.resource.DStream.Size, metadata.compression.UncompressedSize, method)
	if err != nil {
		return nil, err
	}
	return &apfsFile{ReaderAt: reader, size: int64(metadata.compression.UncompressedSize)}, nil
}

func (e *apfsExtractor) openUncompressedFile(metadata apfsFileRecords) (*apfsFile, error) {
	size := metadata.inode.UncompressedSize
	for _, field := range metadata.inode.Xfields {
		if stream, ok := field.Field.(types.JDstreamT); ok {
			size = stream.Size
			break
		}
	}
	extents := metadata.extents
	if len(extents) == 0 && size != 0 {
		var err error
		extents, err = e.dataExtents(metadata.inode.PrivateID)
		if err != nil {
			return nil, fmt.Errorf("read file extents: %w", err)
		}
	}
	reader, err := newAPFSExtentReader(e.device, extents, size)
	if err != nil {
		return nil, err
	}
	return &apfsFile{ReaderAt: reader, size: int64(size)}, nil
}

func (e *apfsExtractor) resolvePath(path string) ([]types.NodeEntry, error) {
	objectID := uint64(types.FSROOT_OID)
	for name := range strings.SplitSeq(strings.Trim(path, "/"), "/") {
		records, err := e.recordsForObject(objectID)
		if err != nil {
			return nil, err
		}
		found := false
		for _, record := range records {
			if record.Hdr.GetType() != types.APFS_TYPE_DIR_REC {
				continue
			}
			key, keyOK := record.Key.(types.JDrecHashedKeyT)
			value, valueOK := record.Val.(types.JDrecVal)
			if keyOK && valueOK && key.Name == name {
				objectID = value.FileID
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("path component %q was not found", name)
		}
	}
	return e.recordsForObject(objectID)
}

func (e *apfsExtractor) recordsForObject(objectID uint64) ([]types.NodeEntry, error) {
	visited := make(map[uint64]struct{})
	return e.collectRecords(e.filesystem.FSRootBtree, objectID, visited, 0)
}

func (e *apfsExtractor) collectRecords(node types.BTreeNodePhys, objectID uint64, visited map[uint64]struct{}, depth int) ([]types.NodeEntry, error) {
	if depth > apfsMaximumTreeDepth {
		return nil, fmt.Errorf("filesystem tree exceeds maximum depth")
	}
	if node.IsLeaf() {
		var records []types.NodeEntry
		for _, raw := range node.Entries {
			record, ok := raw.(types.NodeEntry)
			if ok && record.Hdr.GetID() == objectID {
				records = append(records, record)
			}
		}
		return records, nil
	}
	var records []types.NodeEntry
	for index, raw := range node.Entries {
		entry, ok := raw.(types.NodeEntry)
		if !ok {
			return nil, fmt.Errorf("filesystem tree contains an invalid index entry")
		}
		lower := entry.Hdr.GetID()
		upper := ^uint64(0)
		if index+1 < len(node.Entries) {
			next, ok := node.Entries[index+1].(types.NodeEntry)
			if !ok {
				return nil, fmt.Errorf("filesystem tree contains an invalid index entry")
			}
			upper = next.Hdr.GetID()
		}
		if objectID < lower || objectID > upper {
			continue
		}
		child, address, err := e.filesystemChild(entry)
		if err != nil {
			return nil, err
		}
		if _, seen := visited[address]; seen {
			continue
		}
		visited[address] = struct{}{}
		childRecords, err := e.collectRecords(child, objectID, visited, depth+1)
		if err != nil {
			return nil, err
		}
		records = append(records, childRecords...)
	}
	return records, nil
}
