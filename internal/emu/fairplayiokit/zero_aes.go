package fairplayiokit

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	fairPlayZeroKeyHandle = uint32(0x899)
	accountZeroKeyHandle  = uint32(0xbb8)
)

type zeroHardwareAES struct{}

func newZeroHardwareAES() hardwareAES { return &zeroHardwareAES{} }

func (*zeroHardwareAES) performAES(source, iv []byte, operation uint32, keyData []byte) ([]byte, []byte, error) {
	if len(source) == 0 || len(source)%aes.BlockSize != 0 {
		return nil, nil, errors.New("invalid FairPlay bridge AES input size")
	}
	if len(iv) != aes.BlockSize || len(keyData) != 40 {
		return nil, nil, errors.New("invalid FairPlay bridge AES parameters")
	}
	handle := binary.LittleEndian.Uint32(keyData[36:40])
	if handle != fairPlayZeroKeyHandle && handle != accountZeroKeyHandle {
		return nil, nil, fmt.Errorf("FairPlay bridge AES does not support handle %#x", handle)
	}
	block, err := aes.NewCipher(make([]byte, aes.BlockSize))
	if err != nil {
		return nil, nil, err
	}
	destination := make([]byte, len(source))
	outputIV := make([]byte, aes.BlockSize)
	switch operation {
	case 0:
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(destination, source)
		copy(outputIV, destination[len(destination)-aes.BlockSize:])
	case 1:
		copy(outputIV, source[len(source)-aes.BlockSize:])
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(destination, source)
	default:
		return nil, nil, fmt.Errorf("FairPlay bridge AES does not support operation %#x", operation)
	}
	return destination, outputIV, nil
}

func (*zeroHardwareAES) close() error { return nil }
