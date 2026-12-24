package machine

import (
	"errors"
	"fmt"
	"math"

	"github.com/majd/hermes/internal/sap/machineruntime"
)

func (m *Machine) Initialize(hardwareID []byte) (uint64, error) {
	hardware, err := machineruntime.HardwareBlock(hardwareID)
	if err != nil {
		return 0, err
	}
	m.BeginCall()
	defer m.ClearScratch()
	contextField, err := m.Scratch(nil, 8)
	if err != nil {
		return 0, err
	}
	hardwareAddress, err := m.Scratch(hardware, uint64(len(hardware)))
	if err != nil {
		return 0, err
	}
	status, err := m.Invoke(m.entry.initialize, contextField, hardwareAddress)
	if err != nil {
		return 0, err
	}
	if int32(status) != 0 {
		return 0, fmt.Errorf("SAP initialization returned %d", int32(status))
	}
	contextValue, err := m.ReadUint64(contextField)
	if err != nil {
		return 0, err
	}
	if contextValue == 0 {
		return 0, errors.New("SAP initialization returned a null context")
	}
	return contextValue, nil
}

func (m *Machine) Exchange(version uint32, hardwareID []byte, contextValue uint64, input []byte) ([]byte, int32, error) {
	if uint64(len(input)) > math.MaxUint32 {
		return nil, 0, errors.New("SAP exchange input is too large")
	}
	hardware, err := machineruntime.HardwareBlock(hardwareID)
	if err != nil {
		return nil, 0, err
	}
	m.BeginCall()
	defer m.ClearScratch()
	fields, err := m.exchangeFields(hardware, input)
	if err != nil {
		return nil, 0, err
	}
	status, err := m.Invoke(
		m.entry.exchange, uint64(version), fields[0], contextValue,
		fields[1], uint64(len(input)), fields[2], fields[3], fields[4],
	)
	if err != nil {
		return nil, 0, err
	}
	if int32(status) != 0 {
		return nil, 0, fmt.Errorf("SAP exchange returned %d", int32(status))
	}
	output, err := m.ConsumeOutput(fields[2], fields[3])
	if err != nil {
		return nil, 0, err
	}
	result, err := m.ReadUint32(fields[4])
	if err != nil {
		return nil, 0, err
	}
	return output, int32(result), nil
}

func (m *Machine) exchangeFields(hardware, input []byte) ([5]uint64, error) {
	requests := []struct {
		data []byte
		size uint64
	}{{hardware, uint64(len(hardware))}, {input, uint64(len(input))}, {nil, 8}, {nil, 8}, {nil, 4}}
	var fields [5]uint64
	for index, request := range requests {
		address, err := m.Scratch(request.data, request.size)
		if err != nil {
			return fields, err
		}
		fields[index] = address
	}
	return fields, nil
}

func (m *Machine) Sign(contextValue uint64, input []byte) ([]byte, error) {
	if uint64(len(input)) > math.MaxUint32 {
		return nil, errors.New("SAP signing input is too large")
	}
	m.BeginCall()
	defer m.ClearScratch()
	inputAddress, err := m.Scratch(input, uint64(len(input)))
	if err != nil {
		return nil, err
	}
	outputField, err := m.Scratch(nil, 8)
	if err != nil {
		return nil, err
	}
	lengthField, err := m.Scratch(nil, 8)
	if err != nil {
		return nil, err
	}
	status, err := m.Invoke(m.entry.sign, contextValue, inputAddress, uint64(len(input)), outputField, lengthField)
	if err != nil {
		return nil, err
	}
	if int32(status) != 0 {
		return nil, fmt.Errorf("SAP signing returned %d", int32(status))
	}
	return m.ConsumeOutput(outputField, lengthField)
}

func (m *Machine) Teardown(contextValue uint64) error {
	status, err := m.Invoke(m.entry.teardown, contextValue)
	if err != nil {
		return err
	}
	if int32(status) != 0 {
		return fmt.Errorf("SAP teardown returned %d", int32(status))
	}
	return nil
}

func (m *Machine) dispose(output uint64) error {
	status, err := m.Invoke(m.entry.dispose, output)
	if err != nil {
		return err
	}
	if int32(status) != 0 {
		return fmt.Errorf("SAP storage disposal returned %d", int32(status))
	}
	return nil
}
