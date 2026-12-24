package assets

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/deploymenttheory/go-macos-pkg/pkg/lzbitmap"
	"github.com/go-compressions/lzfse"
	"github.com/majd/go-apfs/pkg/disk"
	"github.com/majd/go-apfs/pkg/disk/dmg"
	"github.com/majd/go-apfs/types"
)

func (r *decmpfsReader) block(index uint64) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if block, ok := r.cache[index]; ok {
		return block, nil
	}
	if index+1 >= uint64(len(r.offsets)) {
		return nil, io.EOF
	}
	if err := r.ctx.Err(); err != nil {
		return nil, fmt.Errorf("read compressed file: %w", err)
	}
	start, end := uint64(r.offsets[index]), uint64(r.offsets[index+1])
	compressed := make([]byte, end-start)
	if _, err := r.source.ReadAt(compressed, int64(start)); err != nil {
		return nil, fmt.Errorf("read compressed block %d: %w", index, err)
	}
	expected := min(uint64(decmpfsBlockSize), r.outputSize-index*decmpfsBlockSize)
	plain, err := decompressBlock(compressed, r.method, int(expected))
	if err != nil {
		return nil, fmt.Errorf("decode compressed block %d: %w", index, err)
	}
	if uint64(len(plain)) != expected {
		return nil, fmt.Errorf("decompressed block %d has size %d, expected %d", index, len(plain), expected)
	}
	const maximumCachedBlocks = 128
	if len(r.cacheOrder) == maximumCachedBlocks {
		delete(r.cache, r.cacheOrder[0])
		r.cacheOrder = r.cacheOrder[1:]
	}
	r.cache[index] = plain
	r.cacheOrder = append(r.cacheOrder, index)
	return plain, nil
}

func decompressBlock(compressed []byte, method uint32, maximumSize int) ([]byte, error) {
	switch method {
	case decmpfsLZVN:
		if compressed[0] == 0x06 {
			return compressed[1:], nil
		}
		decoded, err := lzfse.DecompressLZVN(compressed, maximumSize)
		if err != nil {
			return nil, fmt.Errorf("decompress LZVN block: %w", err)
		}
		return decoded, nil
	case decmpfsLZFSE:
		if compressed[0] != 'b' {
			return compressed[1:], nil
		}
		decoded, err := lzfse.Decompress(compressed)
		if err != nil {
			return nil, fmt.Errorf("decompress LZFSE block: %w", err)
		}
		return decoded, nil
	case decmpfsLZBitmap:
		if compressed[0] == 0xff {
			return compressed[1:], nil
		}
		decoded, err := lzbitmap.Decompress(compressed)
		if err != nil {
			return nil, fmt.Errorf("decompress LZBITMAP block: %w", err)
		}
		return decoded, nil
	default:
		return nil, fmt.Errorf("unsupported compression type %d", method)
	}
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(data []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(data)
}

func openAPFSDevice(source io.ReaderAt, size int64) (disk.Device, func() error, error) {
	if size < 36 {
		return nil, nil, fmt.Errorf("apple filesystem image is too small: %d", size)
	}
	header := make([]byte, 36)
	if _, err := source.ReadAt(header, 0); err != nil {
		return nil, nil, fmt.Errorf("read Apple filesystem header: %w", err)
	}
	if bytes.Equal(header[32:36], []byte("NXSB")) {
		device := &readerDevice{source: source, size: uint64(size)}
		return device, device.Close, nil
	}
	image, err := dmg.NewDMG(io.NewSectionReader(source, 0, size))
	if err != nil {
		return nil, nil, fmt.Errorf("open Apple disk image: %w", err)
	}
	return image, image.Close, nil
}

type readerDevice struct {
	source io.ReaderAt
	size   uint64
}

func (d *readerDevice) Close() error {
	return nil
}

func (d *readerDevice) ReadFile(writer *bufio.Writer, offset, length int64) error {
	if offset < 0 || length < 0 || uint64(offset) > d.size || uint64(length) > d.size-uint64(offset) {
		return fmt.Errorf("invalid Apple filesystem range %d+%d", offset, length)
	}
	if _, err := io.CopyN(writer, io.NewSectionReader(d.source, offset, length), length); err != nil {
		return fmt.Errorf("copy Apple filesystem range: %w", err)
	}
	if err := writer.Flush(); err != nil {
		return fmt.Errorf("flush Apple filesystem range: %w", err)
	}
	return nil
}

func (d *readerDevice) GetSize() uint64 {
	return d.size
}

func (d *readerDevice) ReadAt(data []byte, offset int64) (int, error) {
	count, err := d.source.ReadAt(data, offset)
	if count != len(data) || len(data) != int(types.BLOCK_SIZE) || offset%int64(types.BLOCK_SIZE) != 0 {
		return count, err
	}
	if !bytes.Equal(data[:apfsObjectHeaderSize], make([]byte, apfsObjectHeaderSize)) {
		return count, err
	}
	flags := binary.LittleEndian.Uint16(data[apfsObjectHeaderSize:])
	if flags&apfsNodeNoHeader == 0 {
		return count, err
	}
	objectType := uint32(apfsObjectTypeNode)
	if flags&apfsNodeRoot != 0 {
		objectType = apfsObjectTypeBTree
	}
	binary.LittleEndian.PutUint64(data[8:16], uint64(offset/int64(types.BLOCK_SIZE)))
	binary.LittleEndian.PutUint32(data[24:28], apfsObjectNoHeader|objectType)
	binary.LittleEndian.PutUint32(data[28:32], apfsObjectTypeFSTree)
	binary.LittleEndian.PutUint64(data[:8], types.CreateChecksum(data))
	return count, err
}
