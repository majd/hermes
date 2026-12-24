package unicorn

import "fmt"

const (
	tcgBufferSize = 64 << 20
)

func configureEngine(engine *Engine) error {
	if err := configureTCGBuffer(engine, tcgBufferSize); err != nil {
		return fmt.Errorf("configure Unicorn translation buffer: %w", err)
	}
	return nil
}
