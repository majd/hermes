package cmd

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

func runtimeMachineID(interfaceName string) ([]byte, error) {
	if strings.TrimSpace(interfaceName) == "" {
		return nil, errors.New("runtime FairPlay network interface is empty")
	}
	item, err := net.InterfaceByName(interfaceName)
	if err != nil {
		return nil, fmt.Errorf("read runtime FairPlay interface %s: %w", interfaceName, err)
	}
	if len(item.HardwareAddr) != 6 {
		return nil, fmt.Errorf("runtime FairPlay interface %s has no six-byte hardware address", interfaceName)
	}
	result := append([]byte(nil), item.HardwareAddr...)
	allZero := true
	for _, value := range result {
		allZero = allZero && value == 0
	}
	if allZero {
		clear(result)
		return nil, fmt.Errorf("runtime FairPlay interface %s has an invalid hardware address", interfaceName)
	}
	return result, nil
}
