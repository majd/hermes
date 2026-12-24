//go:build (darwin && !ios) || linux

package unicornruntime

import (
	"context"
	"fmt"

	"github.com/ebitengine/purego"
)

// Open loads Unicorn; override selects a local library on desktop Unix systems.
func Open(ctx context.Context, override string) (Library, error) {
	paths := runtimePaths{library: override}
	if paths.library == "" {
		var err error
		paths, err = cachedRuntimePaths(ctx)
		if err != nil {
			return Library{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return Library{}, fmt.Errorf("load Unicorn library: %w", err)
	}
	handle, err := purego.Dlopen(paths.library, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return Library{}, fmt.Errorf("%s: %w", paths.library, err)
	}
	return Library{
		Handle: handle,
		Close: func() error {
			return purego.Dlclose(handle)
		},
	}, nil
}
