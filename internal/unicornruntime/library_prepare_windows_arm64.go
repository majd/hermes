package unicornruntime

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"
)

var mingwLongjmpPattern = []byte{
	0x13, 0x50, 0x41, 0xa9,
	0x15, 0x58, 0x42, 0xa9,
	0x17, 0x60, 0x43, 0xa9,
	0x19, 0x68, 0x44, 0xa9,
}

func prepareArchitectureLibrary(image []byte, imports uint64) error {
	longjmp, err := findImport(image, imports, "api-ms-win-crt-private-l1-1-0.dll", "longjmp")
	if err != nil {
		return err
	}
	mingwLongjmp, err := findImagePattern(image, mingwLongjmpPattern)
	if err != nil {
		return fmt.Errorf("locate MinGW longjmp implementation: %w", err)
	}
	if err := replaceImport(longjmp, uintptr(unsafe.Pointer(&image[mingwLongjmp]))); err != nil {
		return fmt.Errorf("replace longjmp import: %w", err)
	}
	return nil
}

func findImagePattern(image, pattern []byte) (int, error) {
	first := bytes.Index(image, pattern)
	if first < 0 {
		return 0, errors.New("instruction pattern was not found")
	}
	if bytes.Contains(image[first+len(pattern):], pattern) {
		return 0, errors.New("instruction pattern is not unique")
	}
	return first, nil
}
