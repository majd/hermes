package unicorn

const (
	ucCtlTCGBufferSize = 13
	ucCtlIOWrite       = 1
	ucCtlArgumentCount = 1
)

func configureTCGBuffer(engine *Engine, size uint32) error {
	control := uint32(ucCtlTCGBufferSize |
		ucCtlArgumentCount<<26 |
		ucCtlIOWrite<<30)
	return engine.err(engine.api.ctl(engine.lifecycle.Handle, control, size))
}
