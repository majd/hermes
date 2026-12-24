package macosruntime

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/majd/hermes/internal/macosfairplay/fairplay"
	"github.com/majd/hermes/internal/macosfairplay/recovery"
	"howett.net/plist"
)

const maximumRuntimeInput = int64(2 << 30)

type appInfo struct {
	Executable string `plist:"CFBundleExecutable"`
}

type ipaLicense struct {
	sinfName string
	sinf     []byte
	keyName  string
	keyFile  []byte
	selector fairplay.SINFSelector
}

type ipaEnrollment struct {
	licenses []ipaLicense
}

func (input *ipaEnrollment) clear() {
	if input == nil {
		return
	}
	for index := range input.licenses {
		clear(input.licenses[index].sinf)
		clear(input.licenses[index].keyFile)
	}
	input.licenses = nil
}

func decryptWithState(ctx context.Context, options Options, sidb, hardware []byte) (*fairplay.DecryptResult, error) {
	if ctx == nil {
		return nil, errors.New("decryption context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(sidb) == 0 || len(hardware) != 6 {
		return nil, &StateError{Err: errors.New("runtime macOS FairPlay state requires SIDB data and a six-byte machine identity")}
	}
	progress := options.Progress
	if progress == nil {
		progress = io.Discard
	}
	enrollment, err := readIPAEnrollment(options.InputPath)
	if err != nil {
		return nil, err
	}
	defer enrollment.clear()
	return decryptEnrollment(ctx, options, enrollment, sidb, hardware, progress)
}

func decryptEnrollment(ctx context.Context, options Options, enrollment *ipaEnrollment, sidb, hardware []byte, progress io.Writer) (*fairplay.DecryptResult, error) {
	models := make([][]byte, 0, len(enrollment.licenses))
	defer func() {
		for _, model := range models {
			clear(model)
		}
	}()
	for _, license := range enrollment.licenses {
		selector := license.selector.Identifier()
		recovered, recoverErr := recovery.RecoverData(recovery.DataOptions{
			SINFName: license.sinfName, SINF: license.sinf,
			KeyName: license.keyName, KeyFile: license.keyFile,
			SIDB: sidb, Hardware: hardware, Context: ctx,
		})
		if recoverErr != nil {
			if errors.Is(recoverErr, context.Canceled) || errors.Is(recoverErr, context.DeadlineExceeded) {
				return nil, recoverErr
			}
			if errors.Is(recoverErr, recovery.ErrInvalidLicense) {
				return nil, fmt.Errorf("validate IPA FairPlay license %s: %w", selector, recoverErr)
			}
			if errors.Is(recoverErr, recovery.ErrEnrollmentNotFound) {
				return nil, &StateError{Err: &EnrollmentNotFoundError{Selector: selector}}
			}
			return nil, &StateError{Err: fmt.Errorf("derive runtime macOS FairPlay enrollment %s: %w", selector, recoverErr)}
		}
		if recovered.Layout.SINFSelector != selector {
			clear(recovered.EnrollmentModel)
			return nil, &StateError{Err: fmt.Errorf("recovered selector %s does not match IPA selector %s", recovered.Layout.SINFSelector, selector)}
		}
		models = append(models, recovered.EnrollmentModel)
	}
	_, _ = fmt.Fprintln(progress, "decrypting app")
	return decryptRecoveredModels(options, models)
}

func decryptRecoveredModels(options Options, models [][]byte) (*fairplay.DecryptResult, error) {
	result, err := fairplay.DecryptIPA(fairplay.DecryptOptions{
		InputPath: options.InputPath, OutputPath: options.OutputPath,
		Models: models,
	})
	if err != nil {
		return nil, err
	}
	if !result.PlaintextVerified || result.EncryptedImages == 0 || result.DecryptedPages == 0 {
		return nil, errors.New("macOS FairPlay decryption did not produce a fully verified result")
	}
	return &result, nil
}

func readIPAEnrollment(ipaPath string) (*ipaEnrollment, error) {
	archive, err := zip.OpenReader(ipaPath)
	if err != nil {
		return nil, fmt.Errorf("open IPA: %w", err)
	}
	defer archive.Close()
	files, root, err := indexIPAArchive(archive.File)
	if err != nil {
		return nil, err
	}
	executable, err := readIPAExecutable(files[root+"/Info.plist"])
	if err != nil {
		return nil, err
	}
	if files[root+"/SC_Info/"+executable+".sinf"] == nil {
		return nil, fmt.Errorf("IPA has no root SINF for %s", executable)
	}
	licenses, err := readIPALicenses(files, collectSINFMembers(files, root))
	if err != nil {
		return nil, err
	}
	return &ipaEnrollment{licenses: licenses}, nil
}

func indexIPAArchive(archiveFiles []*zip.File) (map[string]*zip.File, string, error) {
	files := make(map[string]*zip.File, len(archiveFiles))
	var roots []string
	for _, file := range archiveFiles {
		if _, exists := files[file.Name]; exists {
			return nil, "", fmt.Errorf("duplicate IPA member %q", file.Name)
		}
		files[file.Name] = file
		directory := path.Dir(file.Name)
		if path.Base(file.Name) == "Info.plist" && path.Dir(directory) == "Payload" && strings.HasSuffix(directory, ".app") {
			roots = append(roots, directory)
		}
	}
	if len(roots) != 1 {
		return nil, "", fmt.Errorf("IPA must contain exactly one top-level app, found %d", len(roots))
	}
	return files, roots[0], nil
}

func readIPAExecutable(file *zip.File) (string, error) {
	infoData, err := readZipMember(file, 16<<20)
	if err != nil {
		return "", fmt.Errorf("read app Info.plist: %w", err)
	}
	var info appInfo
	if _, err := plist.Unmarshal(infoData, &info); err != nil {
		return "", fmt.Errorf("parse app Info.plist: %w", err)
	}
	if info.Executable == "" || path.Base(info.Executable) != info.Executable || strings.ContainsAny(info.Executable, `/\\`) {
		return "", errors.New("app has an invalid CFBundleExecutable")
	}
	return info.Executable, nil
}

func collectSINFMembers(files map[string]*zip.File, root string) []string {
	var members []string
	for name, file := range files {
		if file != nil && strings.HasPrefix(name, root+"/") && strings.Contains(name, "/SC_Info/") && strings.HasSuffix(strings.ToLower(name), ".sinf") {
			members = append(members, name)
		}
	}
	sort.Strings(members)
	return members
}

func readIPALicenses(files map[string]*zip.File, members []string) ([]ipaLicense, error) {
	seen := make(map[fairplay.SINFSelector]bool)
	var licenses []ipaLicense
	complete := false
	defer func() {
		if !complete {
			(&ipaEnrollment{licenses: licenses}).clear()
		}
	}()
	for _, member := range members {
		sinf, selector, err := readSINFMember(files[member])
		if err != nil {
			return nil, fmt.Errorf("read license %s: %w", member, err)
		}
		if seen[selector] {
			clear(sinf)
			continue
		}
		seen[selector] = true
		keyName, keyFile, err := readAdjacentKeyFile(files, member)
		if err != nil {
			clear(sinf)
			return nil, err
		}
		licenses = append(licenses, ipaLicense{
			sinfName: path.Base(member), sinf: sinf, keyName: keyName, keyFile: keyFile, selector: selector,
		})
	}
	if len(licenses) == 0 {
		return nil, errors.New("IPA has no usable SINF licenses")
	}
	complete = true
	return licenses, nil
}

func readSINFMember(file *zip.File) ([]byte, fairplay.SINFSelector, error) {
	sinf, err := readZipMember(file, 16<<20)
	if err != nil {
		return nil, fairplay.SINFSelector{}, err
	}
	selector, err := fairplay.ParseSINFSelector(sinf)
	if err != nil {
		clear(sinf)
		return nil, selector, err
	}
	return sinf, selector, nil
}

func readAdjacentKeyFile(files map[string]*zip.File, member string) (string, []byte, error) {
	base := strings.TrimSuffix(member, path.Ext(member))
	for _, suffix := range []string{".v5.supf", ".supf", ".v4.supp", ".supp"} {
		name := base + suffix
		if files[name] == nil {
			continue
		}
		keyFile, err := readZipMember(files[name], maximumRuntimeInput)
		if err != nil {
			return "", nil, fmt.Errorf("read signed keyfile %s: %w", name, err)
		}
		return path.Base(name), keyFile, nil
	}
	return "", nil, fmt.Errorf("IPA has no signed keyfile adjacent to %s", member)
}

func readZipMember(file *zip.File, limit int64) ([]byte, error) {
	if file == nil {
		return nil, os.ErrNotExist
	}
	if file.FileInfo().Mode()&os.ModeType != 0 || file.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("unsupported IPA member %q", file.Name)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		clear(data)
		return nil, fmt.Errorf("IPA member exceeds %d bytes", limit)
	}
	return data, nil
}
