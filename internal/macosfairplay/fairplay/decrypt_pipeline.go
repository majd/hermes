package fairplay

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func decryptImage(output []byte, image encryptedImage, records [][32]byte, mask [16]byte, deriver *pageKeyDeriver) (*imageReport, error) {
	if image.layout.cryptID != 1 {
		return nil, fmt.Errorf("%s: expected cryptid 1", image.member)
	}
	start := int(image.layout.cryptOffset)
	end := start + int(image.layout.cryptSize)
	id := image.layout.cryptIDOffset
	if !validMutationRanges(id, start, end, len(output)) {
		return nil, fmt.Errorf("%s: invalid FairPlay mutation ranges", image.member)
	}
	encryptedDigest := sha256.Sum256(output)
	prefixDigest := sha256.Sum256(output[:id])
	headerDigest := sha256.Sum256(output[id+4 : start])
	suffixDigest := sha256.Sum256(output[end:])
	if image.supfTable != nil {
		if err := image.supfTable.ValidateSignatureBinding(output, image.layout); err != nil {
			return nil, fmt.Errorf("%s: %w", image.member, err)
		}
	}
	audits, err := validateEncryptedCodeDirectories(output, image)
	if err != nil {
		return nil, err
	}
	keys, err := decryptPagesInPlace(output, image, records, deriver)
	if err != nil {
		return nil, err
	}
	keysHash := sha256.New()
	for _, key := range keys {
		keysHash.Write(key[:])
	}
	clear(keys)
	binary.LittleEndian.PutUint32(output[id:id+4], 0)
	plaintextAudits, err := validatePlaintextCodeDirectories(output, image)
	if err != nil {
		return nil, err
	}
	if !mutationDigestsMatch(output, id, start, end, prefixDigest, headerDigest, suffixDigest) {
		return nil, fmt.Errorf("%s: mutation escaped FairPlay range", image.member)
	}
	return buildImageReport(output, image, records, mask, encryptedDigest, keysHash.Sum(nil), audits, plaintextAudits), nil
}

func validMutationRanges(id, start, end, size int) bool {
	return id >= 0 && id+4 <= start && start >= 0 && end >= start && end <= size
}

func mutationDigestsMatch(output []byte, id, start, end int, prefix, header, suffix [32]byte) bool {
	return sha256.Sum256(output[:id]) == prefix && sha256.Sum256(output[id+4:start]) == header && sha256.Sum256(output[end:]) == suffix
}

func validateEncryptedCodeDirectories(output []byte, image encryptedImage) ([]codeDirectoryAudit, error) {
	audits, err := auditCodeDirectories(output, image.layout)
	if err != nil {
		return nil, err
	}
	for _, audit := range audits {
		if audit.MatchedSlots != audit.SlotCount {
			return nil, fmt.Errorf("%s: encrypted source fails CodeDirectory", image.member)
		}
	}
	return audits, nil
}

func validatePlaintextCodeDirectories(output []byte, image encryptedImage) ([]codeDirectoryAudit, error) {
	audits, err := auditPreEncryptionCodeDirectories(output, image.layout)
	if err != nil {
		return nil, fmt.Errorf("%s: validate plaintext hashes: %w", image.member, err)
	}
	for _, audit := range audits {
		if audit.MatchedSlots != audit.SlotCount {
			return nil, fmt.Errorf("%s: plaintext page hash mismatch (%d/%d)", image.member, audit.MatchedSlots, audit.SlotCount)
		}
	}
	return audits, nil
}

func buildImageReport(output []byte, image encryptedImage, records [][32]byte, mask [16]byte, encryptedDigest [32]byte, keysHash []byte, audits, plaintextAudits []codeDirectoryAudit) *imageReport {
	start := int(image.layout.cryptOffset)
	validation := "code-directory-pre-encryption-hashes"
	if len(plaintextAudits) == 0 {
		validation = "unavailable-no-pre-encryption-hashes"
	}
	decryptedDigest := sha256.Sum256(output)
	return &imageReport{
		Member: image.member, SUPFMember: image.supfMember,
		Architecture: machoArchitecture(image.layout.cpuType, image.layout.cpuSubtype), CPUType: image.layout.cpuType, CPUSubtype: image.layout.cpuSubtype,
		SliceOffset: image.sliceOffset, SliceSize: image.sliceSize,
		EncryptedSHA256: hex.EncodeToString(encryptedDigest[:]), DecryptedSHA256: hex.EncodeToString(decryptedDigest[:]),
		CryptOffset: image.layout.cryptOffset, CryptSize: image.layout.cryptSize, Pages: len(records),
		FirstPlaintextPageSHA256:     digest(output[start : start+pageBytes]),
		PlaintextValidation:          validation,
		PreEncryptionCodeDirectories: plaintextAudits,
		OrderedPageKeysSHA256:        hex.EncodeToString(keysHash), AppMaskSHA256: digest(mask[:]),
		CodeDirectories: audits, CryptIDBefore: 1, CryptIDAfter: 0, ExactMutationScope: true,
	}
}

func validateInventoriedImages(blob []byte, images []encryptedImage) error {
	if len(images) == 0 {
		return fmt.Errorf("encrypted image inventory is empty")
	}
	slices, err := parseMachOSlices(blob, uint64(len(blob)))
	if err != nil {
		return err
	}
	encrypted := make([]machoSlice, 0, len(slices))
	for _, slice := range slices {
		if slice.layout.cryptID != 0 {
			encrypted = append(encrypted, slice)
		}
	}
	if len(encrypted) != len(images) {
		return fmt.Errorf("encrypted slice inventory changed")
	}
	for index, slice := range encrypted {
		image := images[index]
		if slice.offset != image.sliceOffset || slice.size != image.sliceSize || !sameMachoLayout(slice.layout, image.layout) {
			return fmt.Errorf("encrypted slice %d changed after inventory", index)
		}
	}
	return nil
}

func stagePrivateJSON(path string, value any) (string, error) {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".fairplay-*.json")
	if err != nil {
		return "", err
	}
	name := temporary.Name()
	complete := false
	defer func() {
		temporary.Close()
		if !complete {
			os.Remove(name)
		}
	}()
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	if err := temporary.Sync(); err != nil {
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	complete = true
	return name, nil
}

func DecryptIPA(options DecryptOptions) (DecryptResult, error) {
	if err := checkPlatform(); err != nil {
		return DecryptResult{}, err
	}
	options, err := validatePaths(options)
	if err != nil {
		return DecryptResult{}, err
	}
	if err := prepareDestinationDirectories(options); err != nil {
		return DecryptResult{}, err
	}
	inventory, source, err := openIPAInventory(options.InputPath)
	if err != nil {
		return DecryptResult{}, err
	}
	defer source.Close()
	files := archiveFileMap(source)
	licenses, licenseReports, err := resolveIPALicenses(inventory, files, options.Models)
	if err != nil {
		return DecryptResult{}, err
	}
	defer func() {
		for _, license := range licenses {
			clear(license.material.LogicalKey[:])
			clear(license.mask[:])
		}
	}()
	summary := summarizeLicenses(inventory.sha256, licenseReports)
	archiveResult, err := decryptIPAArchive(options.OutputPath, inventory, source, licenses)
	if err != nil {
		return DecryptResult{}, err
	}
	defer os.Remove(archiveResult.path)
	report := makeDecryptionReport(options, inventory, licenseReports, summary, archiveResult)
	if err := publishDecryption(options, archiveResult.path, report); err != nil {
		return DecryptResult{}, err
	}
	return DecryptResult{OutputPath: options.OutputPath, OutputSHA256: archiveResult.hash, ReportPath: options.ReportPath, PlaintextVerified: archiveResult.verified, EncryptedImages: len(archiveResult.reports), DecryptedPages: archiveResult.pages, LogicalKeySHA256: summary.sharedKey, LogicalKeySHA256BySINF: summary.keyHashes}, nil
}

type licenseSummary struct {
	keyHashes                  map[string]string
	sharedKey, provider, model string
	oracle                     map[string]any
}

type decryptedArchive struct {
	path, hash string
	reports    []*imageReport
	pages      int
	verified   bool
}

func prepareDestinationDirectories(options DecryptOptions) error {
	paths := []string{options.OutputPath}
	if options.ReportPath != "" {
		paths = append(paths, options.ReportPath)
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
	}
	return nil
}

func archiveFileMap(source *zip.ReadCloser) map[string]*zip.File {
	files := make(map[string]*zip.File, len(source.File))
	for _, file := range source.File {
		files[file.Name] = file
	}
	return files
}

func summarizeLicenses(ipaHash string, reports []licenseReport) licenseSummary {
	summary := licenseSummary{keyHashes: make(map[string]string, len(reports)), oracle: map[string]any{"request_ipa_sha256": ipaHash}}
	for index, report := range reports {
		summary.keyHashes[report.Member] = report.LogicalKeySHA256
		if index == 0 {
			summary.sharedKey, summary.provider, summary.model = report.LogicalKeySHA256, report.Provider, report.ModelBuild
			continue
		}
		if summary.sharedKey != report.LogicalKeySHA256 {
			summary.sharedKey = ""
		}
		if summary.provider != report.Provider {
			summary.provider = "multiple"
		}
		if summary.model != report.ModelBuild {
			summary.model = "multiple"
		}
	}
	if len(reports) == 1 {
		summary.oracle = reports[0].Oracle
	}
	return summary
}

func decryptIPAArchive(outputPath string, inventory ipaInventory, source *zip.ReadCloser, licenses map[string]*ipaLicense) (decryptedArchive, error) {
	temporary, err := os.CreateTemp(filepath.Dir(outputPath), ".fairplay-*.ipa")
	if err != nil {
		return decryptedArchive{}, err
	}
	result := decryptedArchive{path: temporary.Name(), verified: true}
	hasher := sha256.New()
	writer := zip.NewWriter(io.MultiWriter(temporary, hasher))
	images := map[string][]encryptedImage{}
	for _, image := range inventory.images {
		images[image.member] = append(images[image.member], image)
	}
	seenDirectories := map[string]bool{}
	for _, file := range source.File {
		if file.FileInfo().IsDir() && seenDirectories[file.Name] {
			continue
		}
		seenDirectories[file.Name] = file.FileInfo().IsDir()
		if err := decryptArchiveMember(writer, file, images[file.Name], inventory, licenses, &result); err != nil {
			_ = temporary.Close()
			return decryptedArchive{}, err
		}
	}
	if err := errors.Join(writer.Close(), temporary.Sync(), temporary.Close()); err != nil {
		return decryptedArchive{}, err
	}
	result.hash = hex.EncodeToString(hasher.Sum(nil))
	return result, nil
}

func decryptArchiveMember(writer *zip.Writer, file *zip.File, images []encryptedImage, inventory ipaInventory, licenses map[string]*ipaLicense, result *decryptedArchive) error {
	if len(images) == 0 {
		return writer.Copy(file)
	}
	blob := inventory.cachedFiles[file.Name]
	var err error
	if blob == nil {
		blob, err = zipBytes(file)
	}
	if err != nil {
		return err
	}
	if err := validateInventoriedImages(blob, images); err != nil {
		return fmt.Errorf("%s: %w", file.Name, err)
	}
	table, ok := inventory.supfTables[images[0].supfMember]
	if !ok {
		return fmt.Errorf("%s: inventoried SUPF is unavailable", file.Name)
	}
	for _, image := range images {
		end := image.sliceOffset + image.sliceSize
		if end < image.sliceOffset || end > uint64(len(blob)) {
			return fmt.Errorf("%s slice changed after inventory", image.member)
		}
		records, err := table.recordsFor(image.layout.cpuType, image.layout.cpuSubtype)
		if err != nil {
			return err
		}
		license := licenses[image.sinfMember]
		report, err := decryptImage(blob[image.sliceOffset:end], image, records, license.mask, license.deriver)
		if err != nil {
			return err
		}
		report.SINFMember = image.sinfMember
		result.reports, result.pages = append(result.reports, report), result.pages+len(records)
		result.verified = result.verified && len(report.PreEncryptionCodeDirectories) > 0
	}
	header := file.FileHeader
	target, err := writer.CreateHeader(&header)
	if err != nil {
		return err
	}
	_, err = target.Write(blob)
	return err
}

func makeDecryptionReport(options DecryptOptions, inventory ipaInventory, licenses []licenseReport, summary licenseSummary, archive decryptedArchive) decryptionReport {
	return decryptionReport{Schema: "hermes-macos-decryption-v1", ModelBuild: summary.model, Input: reportFile{Path: inventory.path, Bytes: inventory.bytes, SHA256: inventory.sha256}, Output: reportFile{Path: options.OutputPath, SHA256: archive.hash, Mode: "0600"}, Provider: summary.provider, Oracle: summary.oracle, Licenses: licenses, EncryptedImages: len(archive.reports), DecryptedPages: archive.pages, Images: archive.reports, Complete: len(archive.reports) == len(inventory.images), PlaintextVerified: archive.verified, Warnings: []string{"Available pre-encryption hashes matched every covered encrypted-range page; images without these hashes have no plaintext hash verification. Other code pages are not covered.", "Apple CMS code-signature trust and SUPF certificate signatures are not authenticated by IPA decryption.", "CodeDirectory checks compare encrypted bytes with embedded hashes, not an authenticated Apple signature; those hashes are stale after decryption.", "Analysis IPA requires recursive re-signing before installation."}}
}

func publishDecryption(options DecryptOptions, archivePath string, report decryptionReport) error {
	if _, err := validatePaths(options); err != nil {
		return err
	}
	staged := []stagedFile{{archivePath, options.OutputPath}}
	if options.ReportPath != "" {
		temporary, err := stagePrivateJSON(options.ReportPath, report)
		if err != nil {
			return err
		}
		defer os.Remove(temporary)
		staged = append(staged, stagedFile{temporary, options.ReportPath})
	}
	return publishFiles(staged, options.Force)
}
