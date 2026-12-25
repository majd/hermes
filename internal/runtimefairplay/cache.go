package runtimefairplay

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	sapassets "github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

const (
	maximumCachedSIDBBytes = 1 << 20
)

var stateCacheDirectory = "fairplay-" + sapassets.ProfileID() + "-v1"

// ErrCachedStateNotFound indicates a normal cache miss.
var ErrCachedStateNotFound = errors.New("no cached FairPlay state matches the IPA owner and this Mac")

// CachedState is one account SIDB bound to a six-byte machine identity.
type CachedState struct {
	DSID      uint64
	MachineID []byte
	SIDB      []byte
}

// Clear removes cached state bytes held by the current process.
func (state *CachedState) Clear() {
	if state == nil {
		return
	}
	clear(state.MachineID)
	clear(state.SIDB)
	*state = CachedState{}
}

// LoadCachedState selects the state whose DSID maps to the IPA owner and whose
// machine identity matches the current Mac.
func LoadCachedState(owner uint32, machineID []byte) (*CachedState, error) {
	root, err := accountsRoot()
	if err != nil {
		return nil, err
	}
	return loadCachedState(root, owner, machineID)
}

// SaveCachedState atomically stores a private SIDB for one account and Mac.
func SaveCachedState(dsid uint64, machineID, sidb []byte) (string, error) {
	root, err := accountsRoot()
	if err != nil {
		return "", err
	}
	return saveCachedState(root, dsid, machineID, sidb)
}

func accountsRoot() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user configuration directory: %w", err)
	}
	return filepath.Join(root, "hermes", "accounts"), nil
}

func cachedStatePath(root string, dsid uint64, machineID []byte) string {
	return filepath.Join(
		root,
		strconv.FormatUint(dsid, 10),
		stateCacheDirectory,
		hex.EncodeToString(machineID)+".sidb",
	)
}

func loadCachedState(root string, owner uint32, machineID []byte) (*CachedState, error) {
	if owner == 0 {
		return nil, errors.New("IPA FairPlay owner is empty")
	}
	if err := validateMachineID(machineID); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrCachedStateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read cached FairPlay accounts: %w", err)
	}
	var match *CachedState
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dsid, parseErr := strconv.ParseUint(entry.Name(), 10, 64)
		if parseErr != nil || dsid == 0 || strconv.FormatUint(dsid, 10) != entry.Name() || uint32(dsid) != owner {
			continue
		}
		path := cachedStatePath(root, dsid, machineID)
		sidb, readErr := readCachedSIDB(path)
		if errors.Is(readErr, os.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return nil, fmt.Errorf("load cached FairPlay state for DSID %d: %w", dsid, readErr)
		}
		if match != nil {
			match.Clear()
			clear(sidb)
			return nil, errors.New("multiple cached FairPlay accounts match the IPA owner")
		}
		match = &CachedState{
			DSID:      dsid,
			MachineID: append([]byte(nil), machineID...),
			SIDB:      sidb,
		}
	}
	if match == nil {
		return nil, ErrCachedStateNotFound
	}
	return match, nil
}

func saveCachedState(root string, dsid uint64, machineID, sidb []byte) (string, error) {
	if dsid == 0 {
		return "", errors.New("apple account DSID is empty")
	}
	if err := validateMachineID(machineID); err != nil {
		return "", err
	}
	if !validCachedSIDBSize(len(sidb)) {
		return "", errors.New("cached FairPlay SIDB has an invalid size")
	}
	path := cachedStatePath(root, dsid, machineID)
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create cached FairPlay directory: %w", err)
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		return "", fmt.Errorf("secure cached FairPlay directory: %w", err)
	}
	file, err := createStateFile(directory)
	if err != nil {
		return "", fmt.Errorf("create temporary FairPlay state: %w", err)
	}
	temporary := file.Name()
	installed := false
	defer func() {
		if !installed {
			_ = os.Remove(temporary)
		}
	}()
	if err := checkStateAccess(file); err != nil {
		_ = file.Close()
		return "", fmt.Errorf("secure temporary FairPlay state: %w", err)
	}
	if err := writeCachedSIDB(file, sidb); err != nil {
		return "", err
	}
	if err := os.Rename(temporary, path); err != nil {
		return "", fmt.Errorf("install cached FairPlay state: %w", err)
	}
	installed = true
	return path, nil
}

func writeCachedSIDB(file *os.File, sidb []byte) error {
	written, err := file.Write(sidb)
	if err != nil || written != len(sidb) {
		_ = file.Close()
		if err == nil {
			err = errors.New("short SIDB write")
		}
		return fmt.Errorf("write cached FairPlay state: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync cached FairPlay state: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close cached FairPlay state: %w", err)
	}
	return nil
}

func validCachedSIDBSize(size int) bool {
	return size > 0 && size <= maximumCachedSIDBBytes
}

func readCachedSIDB(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("cached FairPlay state must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, opened) {
		return nil, errors.New("cached FairPlay state changed while opening")
	}
	if err := checkStateAccess(file); err != nil {
		return nil, err
	}
	if opened.Size() <= 0 || opened.Size() > maximumCachedSIDBBytes {
		return nil, errors.New("cached FairPlay state has an invalid size")
	}
	data := make([]byte, opened.Size())
	if _, err := io.ReadFull(file, data); err != nil {
		clear(data)
		return nil, fmt.Errorf("read cached FairPlay state: %w", err)
	}
	return data, nil
}

func validateMachineID(machineID []byte) error {
	if len(machineID) != 6 {
		return errors.New("FairPlay machine identity must contain six bytes")
	}
	allZero := true
	for _, value := range machineID {
		allZero = allZero && value == 0
	}
	if allZero {
		return errors.New("FairPlay machine identity is invalid")
	}
	return nil
}
