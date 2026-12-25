//go:build !windows

package runtimefairplay

import (
	"errors"
	"os"
)

func createStateFile(directory string) (*os.File, error) {
	return os.CreateTemp(directory, ".sidb-")
}

func checkStateAccess(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return errors.New("cached FairPlay state must be private to its owner")
	}
	return nil
}
