package recovery

const (
	outerDigestStop              = uint32(0x6247750e)
	outerDigestCodecBias         = uint32(0x9fce6288)
	outerDigestMaximumIterations = 1024
)

// outerDigestState is the live semantic state carried by the protected digest
// recurrence. The selectors are the original x5 and x8 words; their opaque
// division sequences are simply modulo-six and modulo-thirteen rotations.
type outerDigestState struct {
	X0            uint32
	X4            uint32
	X10           uint32
	X27           uint32
	X28           uint32
	Counter       uint32
	CodecSelector uint32
}

func applyOuterDigestAtHardwareBase(state *outerDigestState, hardware *[6]byte, codec *[33]byte, hardwareBase uint32) bool {
	if state == nil || hardware == nil || codec == nil || hardwareBase >= 6 {
		return false
	}
	for range outerDigestMaximumIterations {
		codecPhase := (state.CodecSelector + outerDigestCodecBias) % 13
		exit := applyOuterDigestStep(state, hardware, codec, hardwareBase, codecPhase)
		state.CodecSelector--
		if exit {
			return true
		}
	}
	return false
}
