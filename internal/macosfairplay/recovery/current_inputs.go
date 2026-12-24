package recovery

type currentRecoveryInputs struct {
	files    map[string][]byte
	hardware []byte
}

func (input *currentRecoveryInputs) clear() {
	if input == nil {
		return
	}
	for name, data := range input.files {
		clear(data)
		delete(input.files, name)
	}
	clear(input.hardware)
	input.hardware = nil
}
