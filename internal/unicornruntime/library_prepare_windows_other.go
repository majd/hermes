//go:build windows && !amd64 && !arm64

package unicornruntime

func prepareArchitectureLibrary([]byte, uint64) error {
	return nil
}
