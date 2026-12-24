package recovery

const (
	currentFairPlayByteMask = byte(0x1b)
)

// applyCurrentFairPlayByteMask converts one byte between the native protected
// representation and its plain representation. The mapping is involutive.
func applyCurrentFairPlayByteMask(value byte) byte {
	return value ^ currentFairPlayByteMask
}
