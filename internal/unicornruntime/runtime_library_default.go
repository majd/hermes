//go:build !ios && (!windows || !arm64)

package unicornruntime

func prepareRuntimeLibrary(path string) (string, error) {
	return path, nil
}
