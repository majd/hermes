package profileassets

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/types"
	bplist "github.com/blacktop/go-plist"
	"github.com/go-compressions/lzfse"
	"github.com/majd/hermes/internal/httpfile"
	"github.com/majd/hermes/internal/pins"
)

const maximumKernelSize = uint64(64 << 20)

type im4pPayload struct {
	Raw     asn1.RawContent
	Tag     string `asn1:"ia5"`
	Type    string `asn1:"ia5"`
	Version string `asn1:"ia5"`
	Data    []byte
}

type kextSegment struct {
	name    string
	address uint64
	offset  uint64
	size    uint64
}

// Fetch downloads the pinned restore-image members needed by the supported
// profile, reconstructs the exact binaries, verifies them, and installs them
// in the private cache.
func Fetch(ctx context.Context) (Paths, error) {
	if ctx == nil {
		return Paths{}, errors.New("asset fetch context is nil")
	}
	if err := ctx.Err(); err != nil {
		return Paths{}, err
	}
	if cached, err := Load(); err == nil {
		return cached, nil
	}
	client := &http.Client{}
	remote, err := httpfile.Open(ctx, client, pins.MobileRestoreURL, 8<<20)
	if err != nil {
		return Paths{}, fmt.Errorf("open pinned restore image: %w", err)
	}
	archive, err := zip.NewReader(remote, remote.Size())
	if err != nil {
		return Paths{}, fmt.Errorf("read pinned restore image: %w", err)
	}
	profile, err := readRestoreProfile(ctx, archive)
	if err != nil {
		return Paths{}, err
	}
	workspace, err := os.MkdirTemp("", "hermes-fairplay-assets-*")
	if err != nil {
		return Paths{}, fmt.Errorf("create FairPlay asset workspace: %w", err)
	}
	defer os.RemoveAll(workspace)
	if err := extractProfileAssets(ctx, archive, profile, workspace); err != nil {
		return Paths{}, err
	}
	return Install(workspace)
}

func extractProfileAssets(ctx context.Context, archive *zip.Reader, profile restoreProfile, workspace string) error {
	kernelEntry := zipMember(archive, profile.kernelPath)
	if kernelEntry == nil {
		return fmt.Errorf("restore image has no manifest kernelcache %s", profile.kernelPath)
	}
	if kernelEntry.UncompressedSize64 == 0 || kernelEntry.UncompressedSize64 > maximumKernelSize {
		return errors.New("manifest kernelcache has an invalid size")
	}
	kernelPayload, err := readZipEntry(ctx, kernelEntry, int64(maximumKernelSize))
	if err != nil {
		return fmt.Errorf("extract kernel payload: %w", err)
	}
	kernel, err := decodeKernelcache(kernelPayload)
	clear(kernelPayload)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workspace, "kernelcache"), kernel, 0o600); err != nil {
		return fmt.Errorf("write decoded kernelcache: %w", err)
	}
	kext, err := extractKEXT(kernel)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workspace, "FairPlayIOKit"), kext, 0o600); err != nil {
		return fmt.Errorf("write FairPlayIOKit: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "DeviceTree.im4p"), profile.tree, 0o600); err != nil {
		return fmt.Errorf("write DeviceTree: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, profileFileName), []byte(profile.build+"\n"), 0o600); err != nil {
		return fmt.Errorf("write build profile: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, profileVersionFileName), []byte(profile.version+"\n"), 0o600); err != nil {
		return fmt.Errorf("write profile version: %w", err)
	}
	return nil
}

func decodeKernelcache(encoded []byte) ([]byte, error) {
	var payload im4pPayload
	rest, err := asn1.Unmarshal(encoded, &payload)
	if err != nil {
		return nil, fmt.Errorf("decode kernel IM4P: %w", err)
	}
	if len(rest) != 0 || payload.Tag != "IM4P" || payload.Type != "krnl" || len(payload.Data) < 4 || string(payload.Data[:4]) != "bvx2" {
		return nil, errors.New("kernel payload does not match the pinned IM4P profile")
	}
	decoded, err := lzfse.Decompress(payload.Data)
	if err != nil {
		return nil, fmt.Errorf("decompress kernel payload: %w", err)
	}
	if uint64(len(decoded)) > maximumKernelSize {
		return nil, errors.New("decoded kernel exceeds the size limit")
	}
	fat, err := macho.NewFatFile(bytes.NewReader(decoded))
	if err != nil {
		return nil, fmt.Errorf("open decoded universal kernelcache: %w", err)
	}
	defer fat.Close()
	for _, architecture := range fat.Arches {
		if architecture.CPU != types.CPUArm64 {
			continue
		}
		start := uint64(architecture.Offset)
		end := start + uint64(architecture.Size)
		if end < start || end > uint64(len(decoded)) {
			return nil, errors.New("decoded kernel architecture exceeds its container")
		}
		return append([]byte(nil), decoded[start:end]...), nil
	}
	return nil, errors.New("decoded kernel has no ARM64 architecture")
}

func extractKEXT(kernelData []byte) ([]byte, error) {
	kernel, err := macho.NewFile(bytes.NewReader(kernelData))
	if err != nil {
		return nil, fmt.Errorf("open kernelcache for KEXT extraction: %w", err)
	}
	defer kernel.Close()
	loadAddress, err := fairPlayKextLoadAddress(kernel)
	if err != nil {
		return nil, err
	}
	segments, outputSize, err := embeddedKextSegments(kernel, loadAddress)
	if err != nil {
		return nil, err
	}
	output := make([]byte, outputSize)
	for _, segment := range segments {
		if segment.size == 0 || segment.name == "__DATA" {
			continue
		}
		if _, err := kernel.ReadAtAddr(output[segment.offset:segment.offset+segment.size], segment.address); err != nil {
			return nil, fmt.Errorf("read embedded KEXT segment %s: %w", segment.name, err)
		}
	}
	return output, nil
}

func fairPlayKextLoadAddress(kernel *macho.File) (uint64, error) {
	info := kernel.Section("__PRELINK_INFO", "__info")
	if info == nil {
		return 0, errors.New("kernelcache has no prelinked KEXT metadata")
	}
	data, err := info.Data()
	if err != nil {
		return 0, fmt.Errorf("read prelinked KEXT metadata: %w", err)
	}
	var prelink map[string]any
	document := append([]byte(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0">`), bytes.Trim(data, "\x00")...)
	document = append(document, []byte(`</plist>`)...)
	if err := bplist.NewDecoder(bytes.NewReader(document)).Decode(&prelink); err != nil {
		return 0, fmt.Errorf("decode prelinked KEXT metadata: %w", err)
	}
	bundles, ok := prelink["_PrelinkInfoDictionary"].([]any)
	if !ok || len(bundles) == 0 {
		return 0, errors.New("kernelcache has invalid prelinked KEXT metadata")
	}
	loadAddress := uint64(0)
	for _, raw := range bundles {
		bundle, ok := raw.(map[string]any)
		if !ok || bundle["CFBundleIdentifier"] != pins.FairPlayKextIdentifier {
			continue
		}
		address, ok := unsignedInteger(bundle["_PrelinkExecutableLoadAddr"])
		if loadAddress != 0 || !ok || address == 0 {
			return 0, errors.New("kernelcache has ambiguous FairPlayIOKit metadata")
		}
		loadAddress = address
	}
	if loadAddress == 0 {
		return 0, errors.New("kernelcache has no FairPlayIOKit bundle")
	}
	return loadAddress, nil
}

func embeddedKextSegments(kernel *macho.File, loadAddress uint64) ([]kextSegment, uint64, error) {
	header := make([]byte, 32)
	if _, err := kernel.ReadAtAddr(header, loadAddress); err != nil {
		return nil, 0, fmt.Errorf("read embedded KEXT header: %w", err)
	}
	if binary.LittleEndian.Uint32(header[:4]) != uint32(types.Magic64) {
		return nil, 0, errors.New("embedded KEXT has an invalid Mach-O header")
	}
	commandCount := binary.LittleEndian.Uint32(header[16:20])
	commandsSize := uint64(binary.LittleEndian.Uint32(header[20:24]))
	if commandsSize > 16<<20 {
		return nil, 0, errors.New("embedded KEXT load commands exceed the size limit")
	}
	commands := make([]byte, 32+commandsSize)
	if _, err := kernel.ReadAtAddr(commands, loadAddress); err != nil {
		return nil, 0, fmt.Errorf("read embedded KEXT load commands: %w", err)
	}
	segments := make([]kextSegment, 0, 8)
	outputSize := uint64(0)
	for index, cursor := uint32(0), uint64(32); index < commandCount; index++ {
		if cursor+8 > uint64(len(commands)) {
			return nil, 0, errors.New("embedded KEXT has a truncated load command")
		}
		command := binary.LittleEndian.Uint32(commands[cursor:])
		commandSize := uint64(binary.LittleEndian.Uint32(commands[cursor+4:]))
		if commandSize < 8 || cursor+commandSize > uint64(len(commands)) {
			return nil, 0, errors.New("embedded KEXT has an invalid load command")
		}
		if command == 0x19 {
			if commandSize < 72 {
				return nil, 0, errors.New("embedded KEXT has a truncated segment command")
			}
			segment := kextSegment{
				name:    strings.TrimRight(string(commands[cursor+8:cursor+24]), "\x00"),
				address: binary.LittleEndian.Uint64(commands[cursor+24:]),
				offset:  binary.LittleEndian.Uint64(commands[cursor+40:]),
				size:    binary.LittleEndian.Uint64(commands[cursor+48:]),
			}
			end := segment.offset + segment.size
			if end < segment.offset || end > maximumKernelSize {
				return nil, 0, errors.New("embedded KEXT segment exceeds the size limit")
			}
			outputSize = max(outputSize, end, segment.offset)
			segments = append(segments, segment)
		}
		cursor += commandSize
	}
	if outputSize == 0 {
		return nil, 0, errors.New("embedded KEXT has no segments")
	}
	return segments, outputSize, nil
}

func unsignedInteger(value any) (uint64, bool) {
	switch value := value.(type) {
	case uint64:
		return value, true
	case int64:
		return uint64(value), value >= 0
	case uint:
		return uint64(value), true
	case int:
		return uint64(value), value >= 0
	default:
		return 0, false
	}
}

func readZipEntry(ctx context.Context, entry *zip.File, limit int64) ([]byte, error) {
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(&contextReader{ctx: ctx, reader: reader}, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("restore member exceeds the size limit")
	}
	return data, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(data []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(data)
}
