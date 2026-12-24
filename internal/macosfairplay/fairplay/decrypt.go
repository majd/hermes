package fairplay

import (
	"archive/zip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const pageBytes = 4096

type encryptedImage struct {
	member, supfMember, sinfMember string
	sliceOffset                    uint64
	sliceSize                      uint64
	layout                         machoLayout
	supfTable                      *supf
}

type ipaInventory struct {
	path        string
	bytes       int64
	sha256      string
	sinfMembers []string
	images      []encryptedImage
	supfTables  map[string]supf
	cachedFiles map[string][]byte
}

type DecryptOptions struct {
	InputPath, OutputPath, ReportPath string
	Models                            [][]byte
	Force                             bool
}

type DecryptResult struct {
	OutputPath             string
	OutputSHA256           string
	ReportPath             string
	EncryptedImages        int
	DecryptedPages         int
	PlaintextVerified      bool
	LogicalKeySHA256       string
	LogicalKeySHA256BySINF map[string]string
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func zipBytes(file *zip.File) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func adjacentSINF(member string) string {
	return path.Join(path.Dir(member), "SC_Info", path.Base(member)+".sinf")
}

func readMachOProbe(file *zip.File) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	header, err := io.ReadAll(io.LimitReader(reader, 32))
	if err != nil {
		return nil, err
	}
	if len(header) < 4 {
		return header, nil
	}
	magic := binary.LittleEndian.Uint32(header[:4])
	if magic == mhMagic32 || magic == mhMagic64 {
		headerBytes := 28
		if magic == mhMagic64 {
			headerBytes = 32
		}
		if len(header) < headerBytes {
			return header, nil
		}
		commandsBytes := int(binary.LittleEndian.Uint32(header[20:24]))
		required := headerBytes + commandsBytes
		if required < headerBytes || required > 1024*1024 || uint64(required) > file.UncompressedSize64 {
			return header, fmt.Errorf("Mach-O load-command extent is invalid")
		}
		probe := make([]byte, required)
		copy(probe, header)
		if required > len(header) {
			if _, err := io.ReadFull(reader, probe[len(header):]); err != nil {
				return probe, err
			}
		}
		return probe, nil
	}
	if isFatMachO(header) {
		remainder, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		return append(header, remainder...), nil
	}
	return header, nil
}

func openIPAInventory(path string) (ipaInventory, *zip.ReadCloser, error) {
	var result ipaInventory
	abs, err := filepath.Abs(path)
	if err != nil {
		return result, nil, err
	}
	state, err := os.Stat(abs)
	if err != nil {
		return result, nil, err
	}
	result.path = abs
	result.bytes = state.Size()
	result.sha256, err = fileSHA256(abs)
	if err != nil {
		return result, nil, err
	}
	archive, err := zip.OpenReader(abs)
	if err != nil {
		return result, nil, err
	}
	result.supfTables = map[string]supf{}
	result.cachedFiles = map[string][]byte{}
	names, files, err := indexIPAArchive(archive, &result)
	if err != nil {
		archive.Close()
		return result, nil, err
	}
	associations, err := buildSINFAssociations(files)
	if err != nil {
		archive.Close()
		return result, nil, err
	}
	for _, file := range archive.File {
		if err := inventoryIPAFile(&result, file, files, names, associations); err != nil {
			archive.Close()
			return result, nil, err
		}
	}
	if len(result.images) == 0 {
		archive.Close()
		return result, nil, fmt.Errorf("IPA contains no supported encrypted Mach-O images")
	}
	return result, archive, nil
}

func indexIPAArchive(archive *zip.ReadCloser, inventory *ipaInventory) (map[string]bool, map[string]*zip.File, error) {
	names, files := map[string]bool{}, map[string]*zip.File{}
	for _, file := range archive.File {
		if previous, exists := files[file.Name]; exists {
			duplicateDirectory := strings.HasSuffix(file.Name, "/") && previous.FileInfo().IsDir() && file.FileInfo().IsDir() && previous.UncompressedSize64 == 0 && file.UncompressedSize64 == 0
			if duplicateDirectory {
				continue
			}
			return nil, nil, fmt.Errorf("duplicate IPA member %q", file.Name)
		}
		names[file.Name], files[file.Name] = true, file
		if strings.HasSuffix(file.Name, ".sinf") {
			inventory.sinfMembers = append(inventory.sinfMembers, file.Name)
		}
	}
	return names, files, nil
}

func inventoryIPAFile(result *ipaInventory, file *zip.File, files map[string]*zip.File, names map[string]bool, associations map[string]string) error {
	if file.FileInfo().IsDir() {
		return nil
	}
	probe, err := readMachOProbe(file)
	if err != nil {
		return fmt.Errorf("%s: %w", file.Name, err)
	}
	if len(probe) < 4 {
		return nil
	}
	magic := binary.LittleEndian.Uint32(probe[:4])
	if magic != mhMagic32 && magic != mhMagic64 && !isFatMachO(probe) {
		if isKnownUnsupportedMachO(probe) {
			return fmt.Errorf("%s: unsupported Mach-O format; cannot establish complete encryption inventory", file.Name)
		}
		return nil
	}
	slices, err := parseMachOSlices(probe, file.UncompressedSize64)
	if err != nil {
		return fmt.Errorf("%s: %w", file.Name, err)
	}
	var encrypted []machoSlice
	for _, slice := range slices {
		if slice.layout.cryptID != 0 {
			encrypted = append(encrypted, slice)
		}
	}
	if len(encrypted) == 0 {
		return nil
	}
	return addEncryptedSlices(result, file.Name, probe, slices, encrypted, files, names, associations)
}

func addEncryptedSlices(result *ipaInventory, member string, probe []byte, slices, encrypted []machoSlice, files map[string]*zip.File, names map[string]bool, associations map[string]string) error {
	if isFatMachO(probe) {
		result.cachedFiles[member] = probe
	}
	supfMember, table, err := selectImageKeyTable(files, member, slices)
	if err != nil {
		return err
	}
	if err := table.ValidateUniversalSignatureBinding(probe, slices); err != nil {
		return fmt.Errorf("%s: %w", member, err)
	}
	target := adjacentSINF(member)
	sinfMember := associations[target]
	if sinfMember == "" && names[target] {
		sinfMember = target
	}
	if sinfMember == "" {
		return fmt.Errorf("encrypted Mach-O %q has no declared or adjacent SINF", member)
	}
	result.supfTables[supfMember] = table
	for _, slice := range encrypted {
		records, err := table.recordsFor(slice.layout.cpuType, slice.layout.cpuSubtype)
		if err != nil || len(records) != int(slice.layout.cryptSize)/pageBytes {
			return fmt.Errorf("%s: invalid SUPF page records", member)
		}
		result.images = append(result.images, encryptedImage{member: member, supfMember: supfMember, sinfMember: sinfMember, sliceOffset: slice.offset, sliceSize: slice.size, layout: slice.layout, supfTable: &table})
	}
	return nil
}

func decryptPagesInPlace(output []byte, image encryptedImage, records [][32]byte, deriver *pageKeyDeriver) ([][16]byte, error) {
	start := int(image.layout.cryptOffset)
	end := start + int(image.layout.cryptSize)
	if start < 0 || end < start || end > len(output) || len(records)*pageBytes != int(image.layout.cryptSize) {
		return nil, fmt.Errorf("%s: encrypted page geometry changed", image.member)
	}
	keys := make([][16]byte, len(records))
	workers := max(1, min(runtime.GOMAXPROCS(0), len(records)))
	var group sync.WaitGroup
	for worker := range workers {
		group.Add(1)
		go func(first int) {
			defer group.Done()
			for index := first; index < len(records); index += workers {
				record := records[index]
				key := deriver.pageKey(
					record[:16], image.sliceOffset+uint64(image.layout.cryptOffset)+uint64(index*pageBytes),
				)
				keys[index] = key
				block, _ := aes.NewCipher(key[:])
				clear(key[:])
				pageStart := start + index*pageBytes
				page := output[pageStart : pageStart+pageBytes]
				cipher.NewCBCDecrypter(block, record[16:]).CryptBlocks(page, page)
			}
		}(worker)
	}
	group.Wait()
	return keys, nil
}
