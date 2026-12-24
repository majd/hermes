package assets

import (
	"archive/zip"
	"bytes"
	"context"
	"testing"

	"howett.net/plist"
)

func TestReadRestoreProfile(t *testing.T) {
	manifest := map[string]any{
		"ProductVersion":        "27.1",
		"ProductBuildVersion":   "26B1",
		"SupportedProductTypes": []any{"Mac99,1"},
		"BuildIdentities": []any{
			manifestIdentity("filesystem.aea", "system.aea", "kernel.release.a"),
			manifestIdentity("filesystem.aea", "system.aea", "kernel.release.b"),
			manifestIdentity("filesystem.aea", "system.aea", "kernel.release.a"),
		},
	}
	data, err := plist.Marshal(manifest, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	archive := testArchive(t, map[string][]byte{"BuildManifest.plist": data})
	profile, err := readRestoreProfile(context.Background(), archive)
	if err != nil {
		t.Fatal(err)
	}
	if profile.version != "27.1" || profile.build != "26B1" || profile.productType != "Mac99,1" || profile.osPath != "filesystem.aea" || profile.systemPath != "system.aea" {
		t.Fatalf("unexpected profile: %+v", profile)
	}
	if len(profile.kernelPaths) != 2 || profile.kernelPaths[0] != "kernel.release.a" || profile.kernelPaths[1] != "kernel.release.b" {
		t.Fatalf("unexpected kernels: %v", profile.kernelPaths)
	}
}

func manifestIdentity(osPath, systemPath, kernelPath string) map[string]any {
	item := func(path string) map[string]any { return map[string]any{"Info": map[string]any{"Path": path}} }
	return map[string]any{"Manifest": map[string]any{
		"OS": item(osPath), "Cryptex1,SystemOS": item(systemPath), "KernelCache": item(kernelPath),
	}}
}

func testArchive(t *testing.T, files map[string][]byte) *zip.Reader {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for name, data := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return archive
}
