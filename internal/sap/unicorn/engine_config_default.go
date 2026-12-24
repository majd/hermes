//go:build !windows

package unicorn

import "fmt"

const defaultTCGBufferSize = 4 << 20

func configureEngine(engine *Engine) error {
	if err := configureTCGBuffer(engine, defaultTCGBufferSize); err != nil {
		return fmt.Errorf("configure Unicorn translation buffer: %w", err)
	}
	return nil
}
