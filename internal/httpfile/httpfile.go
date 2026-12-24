package httpfile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

const readAttempts = 3

// File is a remote, byte-range-addressable file.
type File struct {
	ctx       context.Context
	client    *http.Client
	url       string
	size      int64
	readAhead int64

	mu         sync.Mutex
	cacheStart int64
	cache      []byte
}

// Open verifies byte-range support and returns a remote file. readAhead sets
// the minimum fetched range; zero fetches only the requested bytes.
func Open(ctx context.Context, client *http.Client, url string, readAhead int64) (*File, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create remote image request: %w", err)
	}
	request.Header.Set("Range", "bytes=0-0")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("open remote image: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusPartialContent {
		return nil, fmt.Errorf("open remote image: server returned %s without byte-range support", response.Status)
	}
	start, end, size, err := parseContentRange(response.Header.Get("Content-Range"))
	if err != nil {
		return nil, fmt.Errorf("open remote image: %w", err)
	}
	if start != 0 || end != 0 {
		return nil, fmt.Errorf("open remote image: server returned unexpected byte range %d-%d", start, end)
	}
	return &File{ctx: ctx, client: client, url: url, size: size, readAhead: readAhead, cacheStart: -1}, nil
}

// Size returns the remote file size.
func (file *File) Size() int64 { return file.size }

// ReadAt implements io.ReaderAt.
func (file *File) ReadAt(data []byte, offset int64) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if offset < 0 {
		return 0, errors.New("negative remote image offset")
	}
	if offset >= file.size {
		return 0, io.EOF
	}
	file.mu.Lock()
	defer file.mu.Unlock()
	if file.cacheStart >= 0 && offset >= file.cacheStart && offset+int64(len(data)) <= file.cacheStart+int64(len(file.cache)) {
		return copy(data, file.cache[offset-file.cacheStart:]), nil
	}
	wanted := max(int64(len(data)), file.readAhead)
	if remaining := file.size - offset; wanted > remaining {
		wanted = remaining
	}
	cache := make([]byte, wanted)
	if _, err := file.readRange(cache, offset); err != nil {
		return 0, err
	}
	file.cacheStart, file.cache = offset, cache
	count := copy(data, cache)
	if count != len(data) {
		return count, io.EOF
	}
	return count, nil
}

func (file *File) readRange(data []byte, offset int64) (int, error) {
	total := 0
	var lastErr error
	for attempt := 0; attempt < readAttempts && total < len(data); attempt++ {
		start, end := offset+int64(total), offset+int64(len(data))-1
		request, err := http.NewRequestWithContext(file.ctx, http.MethodGet, file.url, nil)
		if err != nil {
			return total, fmt.Errorf("create remote range request: %w", err)
		}
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
		response, err := file.client.Do(request)
		if err != nil {
			lastErr = err
			continue
		}
		if response.StatusCode != http.StatusPartialContent {
			response.Body.Close()
			return total, fmt.Errorf("read remote image range: server returned %s", response.Status)
		}
		actualStart, actualEnd, actualSize, err := parseContentRange(response.Header.Get("Content-Range"))
		if err != nil || actualStart != start || actualEnd != end || actualSize != file.size {
			response.Body.Close()
			if err != nil {
				return total, fmt.Errorf("read remote image range: %w", err)
			}
			return total, errors.New("read remote image range: server returned an unexpected range")
		}
		count, readErr := io.ReadFull(response.Body, data[total:])
		closeErr := response.Body.Close()
		total += count
		if readErr == nil {
			lastErr = closeErr
			break
		}
		lastErr = readErr
	}
	if total != len(data) {
		if lastErr == nil {
			lastErr = io.ErrUnexpectedEOF
		}
		return total, fmt.Errorf("read remote image at offset %d: %w", offset+int64(total), lastErr)
	}
	return total, lastErr
}

func parseContentRange(value string) (int64, int64, int64, error) {
	unitAndRange, total, ok := strings.Cut(value, "/")
	if !ok || total == "" || total == "*" {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	rangeValue, ok := strings.CutPrefix(unitAndRange, "bytes ")
	if !ok {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	startValue, endValue, ok := strings.Cut(rangeValue, "-")
	if !ok {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	size, sizeErr := strconv.ParseInt(total, 10, 64)
	start, startErr := strconv.ParseInt(startValue, 10, 64)
	end, endErr := strconv.ParseInt(endValue, 10, 64)
	if sizeErr != nil || startErr != nil || endErr != nil || size <= 0 || start < 0 || end < start || end >= size {
		return 0, 0, 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	return start, end, size, nil
}
