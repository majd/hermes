package unicornruntime

import (
	"context"
	"fmt"

	"github.com/ebitengine/purego"
)

// iOS builds statically link Unicorn because the desktop runtime artifacts
// cannot be loaded on iOS. tools/build-ios.sh exports its symbols for purego.
// Open loads Unicorn; override selects a local library on desktop Unix systems.
func Open(ctx context.Context, _ string) (Library, error) {
	if err := ctx.Err(); err != nil {
		return Library{}, fmt.Errorf("load Unicorn library: %w", err)
	}
	if _, err := purego.Dlsym(purego.RTLD_DEFAULT, "uc_version"); err != nil {
		return Library{}, fmt.Errorf("unicorn is not linked; build with tools/build-ios.sh: %w", err)
	}
	return Library{Handle: purego.RTLD_DEFAULT, Close: func() error { return nil }}, nil
}
