package runtimefairplay

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/majd/hermes/internal/macosfairplay/fairplay"
	"howett.net/plist"
)

// PackageOwner returns the 32-bit Apple account identifier in the root SINF.
func PackageOwner(ipaPath string) (uint32, error) {
	archive, err := zip.OpenReader(ipaPath)
	if err != nil {
		return 0, fmt.Errorf("inspect IPA account: %w", err)
	}
	defer archive.Close()
	files := make(map[string]*zip.File, len(archive.File))
	var roots []string
	for _, file := range archive.File {
		files[file.Name] = file
		directory := path.Dir(file.Name)
		if path.Base(file.Name) == "Info.plist" && path.Dir(directory) == "Payload" && strings.HasSuffix(directory, ".app") {
			roots = append(roots, directory)
		}
	}
	if len(roots) != 1 {
		return 0, fmt.Errorf("inspect IPA account: expected one top-level app, found %d", len(roots))
	}
	infoData, err := readPackageMember(files[roots[0]+"/Info.plist"], 16<<20)
	if err != nil {
		return 0, fmt.Errorf("inspect IPA account: read Info.plist: %w", err)
	}
	var info struct {
		Executable string `plist:"CFBundleExecutable"`
	}
	if _, err := plist.Unmarshal(infoData, &info); err != nil {
		return 0, fmt.Errorf("inspect IPA account: parse Info.plist: %w", err)
	}
	if info.Executable == "" || path.Base(info.Executable) != info.Executable {
		return 0, errors.New("inspect IPA account: invalid CFBundleExecutable")
	}
	sinf, err := readPackageMember(files[roots[0]+"/SC_Info/"+info.Executable+".sinf"], 16<<20)
	if err != nil {
		return 0, fmt.Errorf("inspect IPA account: read SINF: %w", err)
	}
	defer clear(sinf)
	selector, err := fairplay.ParseSINFSelector(sinf)
	if err != nil {
		return 0, fmt.Errorf("inspect IPA account: %w", err)
	}
	return selector.User, nil
}

func readPackageMember(file *zip.File, limit int64) ([]byte, error) {
	if file == nil {
		return nil, errors.New("required IPA member is missing")
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err == nil && int64(len(data)) <= limit {
		return data, nil
	}
	clear(data)
	if err == nil {
		err = errors.New("IPA member exceeds size limit")
	}
	return nil, err
}
