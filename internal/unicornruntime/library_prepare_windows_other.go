//go:build windows && !amd64 && !arm64

package unicornruntime

func prepareArchitectureLibrary(uintptr, uintptr, uintptr) error {
	return nil
}
