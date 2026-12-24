package fairplayiokit

type hardwareAES interface {
	performAES(source, iv []byte, operation uint32, keyData []byte) ([]byte, []byte, error)
	close() error
}
