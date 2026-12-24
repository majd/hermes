package recovery

import (
	"crypto/aes"
	"crypto/cipher"
)

// This is a public algorithm constant, not an enrollment credential.
var selectionSIDBAESKey = [16]byte{
	0xa3, 0x22, 0xec, 0xaf, 0xa8, 0xc2, 0x68, 0xbf,
	0x49, 0x3c, 0x21, 0xc5, 0xd2, 0x57, 0x65, 0xfc,
}

var selectionSIDBCipher = func() cipher.Block {
	block, err := aes.NewCipher(selectionSIDBAESKey[:])
	if err != nil {
		panic(err)
	}
	return block
}()
