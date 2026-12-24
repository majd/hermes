package recovery

// The final model key is the direct projection of the selected precursor.
func currentSINFModelKeyFromPrecursor(precursor [16]byte) (key [16]byte) {
	for index := range key {
		key[index] = precursor[index] ^ 0x1b
	}
	return key
}
