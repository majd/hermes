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
	"strings"

	"github.com/go-compressions/lzfse"
	"github.com/majd/hermes/internal/pins"
	"howett.net/plist"
)

const (
	maximumManifestSize   = int64(16 << 20)
	maximumDeviceTreeSize = int64(16 << 20)
	maximumTreeDepth      = 64
	maximumTreeItems      = 1 << 20
)

type restoreProfile struct {
	version, build, kernelPath string
	tree                       []byte
}

type buildManifest struct {
	ProductVersion        string   `plist:"ProductVersion"`
	ProductBuildVersion   string   `plist:"ProductBuildVersion"`
	SupportedProductTypes []string `plist:"SupportedProductTypes"`
	BuildIdentities       []struct {
		Info struct {
			DeviceClass string `plist:"DeviceClass"`
		} `plist:"Info"`
		Manifest map[string]struct {
			Info map[string]any `plist:"Info"`
		} `plist:"Manifest"`
	} `plist:"BuildIdentities"`
}

func readRestoreProfile(ctx context.Context, archive *zip.Reader) (restoreProfile, error) {
	manifestEntry := zipMember(archive, pins.ManifestBuildManifest)
	if manifestEntry == nil {
		return restoreProfile{}, errors.New("restore image has no BuildManifest.plist")
	}
	data, err := readZipEntry(ctx, manifestEntry, maximumManifestSize)
	if err != nil {
		return restoreProfile{}, fmt.Errorf("read restore build manifest: %w", err)
	}
	var manifest buildManifest
	if _, err := plist.Unmarshal(data, &manifest); err != nil {
		return restoreProfile{}, fmt.Errorf("decode restore build manifest: %w", err)
	}
	if manifest.ProductVersion == "" || manifest.ProductBuildVersion == "" || len(manifest.SupportedProductTypes) == 0 {
		return restoreProfile{}, errors.New("restore build manifest has no product identity")
	}
	return selectRestoreProfile(ctx, archive, manifest)
}

func selectRestoreProfile(ctx context.Context, archive *zip.Reader, manifest buildManifest) (restoreProfile, error) {
	preferred := manifest.SupportedProductTypes[0]
	seenTrees := make(map[string]struct{})
	var match *restoreProfile
	for _, identity := range manifest.BuildIdentities {
		kernelPath, kernelOK := manifestPath(identity.Manifest, pins.ManifestKernelCache)
		treePath, treeOK := manifestPath(identity.Manifest, pins.ManifestDeviceTree)
		if !kernelOK || !treeOK {
			continue
		}
		if _, ok := seenTrees[treePath]; ok {
			continue
		}
		seenTrees[treePath] = struct{}{}
		entry := zipMember(archive, treePath)
		if entry == nil {
			return restoreProfile{}, fmt.Errorf("restore image has no manifest DeviceTree %s", treePath)
		}
		tree, err := readZipEntry(ctx, entry, maximumDeviceTreeSize)
		if err != nil {
			return restoreProfile{}, fmt.Errorf("read restore DeviceTree %s: %w", treePath, err)
		}
		machine, model, _, err := parseDeviceTreeIdentity(tree)
		if err != nil {
			return restoreProfile{}, fmt.Errorf("decode restore DeviceTree %s: %w", treePath, err)
		}
		if machine != preferred {
			continue
		}
		if identity.Info.DeviceClass != "" && !strings.EqualFold(identity.Info.DeviceClass, model) {
			return restoreProfile{}, fmt.Errorf("DeviceTree model %s does not match manifest board %s", model, identity.Info.DeviceClass)
		}
		candidate := restoreProfile{version: manifest.ProductVersion, build: manifest.ProductBuildVersion, kernelPath: kernelPath, tree: tree}
		if match != nil {
			return restoreProfile{}, fmt.Errorf("restore image contains multiple identities for %s", preferred)
		}
		match = &candidate
	}
	if match == nil {
		return restoreProfile{}, fmt.Errorf("restore image has no usable identity for %s", preferred)
	}
	return *match, nil
}

func manifestPath(manifest map[string]struct {
	Info map[string]any `plist:"Info"`
}, name string) (string, bool) {
	item, ok := manifest[name]
	if !ok {
		return "", false
	}
	path, ok := item.Info["Path"].(string)
	return path, ok && path != "" && !strings.Contains(path, "..")
}

func zipMember(archive *zip.Reader, name string) *zip.File {
	for _, entry := range archive.File {
		if entry.Name == name {
			return entry
		}
	}
	return nil
}

type treeIdentity struct {
	machine, model string
	productID      []byte
	items          int
}

func parseDeviceTreeIdentity(encoded []byte) (string, string, []byte, error) {
	var payload im4pPayload
	rest, err := asn1.Unmarshal(encoded, &payload)
	if err != nil || len(rest) != 0 || payload.Tag != "IM4P" || payload.Type != "dtre" {
		return "", "", nil, errors.New("invalid DeviceTree IM4P")
	}
	if len(payload.Data) >= 4 && string(payload.Data[:4]) == "bvx2" {
		payload.Data, err = lzfse.Decompress(payload.Data)
		if err != nil {
			return "", "", nil, fmt.Errorf("decompress DeviceTree: %w", err)
		}
	}
	identity := treeIdentity{}
	reader := bytes.NewReader(payload.Data)
	if err := readTreeNode(reader, 0, &identity); err != nil {
		return "", "", nil, err
	}
	if reader.Len() != 0 || identity.machine == "" || identity.model == "" || len(identity.productID) != 20 {
		return "", "", nil, errors.New("DeviceTree has an incomplete product identity")
	}
	return identity.machine, identity.model, identity.productID, nil
}

func readTreeNode(reader *bytes.Reader, depth int, identity *treeIdentity) error {
	if depth > maximumTreeDepth || identity.items >= maximumTreeItems {
		return errors.New("DeviceTree exceeds structural limits")
	}
	identity.items++
	var header struct{ Properties, Children uint32 }
	if err := binary.Read(reader, binary.LittleEndian, &header); err != nil {
		return err
	}
	if header.Properties > 4096 || header.Children > 4096 {
		return errors.New("DeviceTree node exceeds item limits")
	}
	properties, err := readTreeProperties(reader, header.Properties)
	if err != nil {
		return err
	}
	updateTreeIdentity(properties, identity)
	for range header.Children {
		if err := readTreeNode(reader, depth+1, identity); err != nil {
			return err
		}
	}
	return nil
}

func updateTreeIdentity(properties map[string][]byte, identity *treeIdentity) {
	name := cString(properties["name"])
	if name == "device-tree" || name == "product" {
		for _, value := range cStrings(properties["compatible"]) {
			switch {
			case strings.HasPrefix(value, "iPhone"):
				identity.machine = value
			case strings.HasSuffix(strings.ToUpper(value), "AP"):
				identity.model = strings.ToUpper(value)
			}
		}
	}
	if name == "product" && len(properties["product-id"]) == 20 {
		identity.productID = append([]byte(nil), properties["product-id"]...)
	}
}

func readTreeProperties(reader *bytes.Reader, count uint32) (map[string][]byte, error) {
	properties := make(map[string][]byte, count)
	for range count {
		var property struct {
			Name   [32]byte
			Length uint32
		}
		if err := binary.Read(reader, binary.LittleEndian, &property); err != nil {
			return nil, err
		}
		length := property.Length & 0x7fff_ffff
		padded := (uint64(length) + 3) &^ 3
		if padded > uint64(reader.Len()) || padded > uint64(maximumDeviceTreeSize) {
			return nil, errors.New("DeviceTree property exceeds its container")
		}
		data := make([]byte, padded)
		if _, err := io.ReadFull(reader, data); err != nil {
			return nil, err
		}
		name := string(bytes.TrimRight(property.Name[:], "\x00"))
		properties[name] = data[:length]
	}
	return properties, nil
}

func cString(data []byte) string {
	return string(bytes.TrimRight(data, "\x00"))
}

func cStrings(data []byte) []string {
	var result []string
	for value := range bytes.SplitSeq(data, []byte{0}) {
		if len(value) != 0 {
			result = append(result, string(value))
		}
	}
	return result
}
