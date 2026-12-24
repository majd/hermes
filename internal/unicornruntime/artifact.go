package unicornruntime

import (
	"fmt"

	"github.com/majd/hermes/internal/pins"
)

const unicornVersion = pins.UnicornVersion

type artifact struct {
	url           string
	archiveSHA256 string
	librarySHA256 string
	member        string
	filename      string
	format        archiveFormat
	dependencies  []artifact
}

func artifactFor(goos, goarch string) (artifact, error) {
	pin, ok := pins.UnicornArtifactFor(goos, goarch)
	if !ok {
		return artifact{}, fmt.Errorf("unsupported platform %s/%s", goos, goarch)
	}
	return artifactFromPin(pin)
}

func artifactFromPin(pin pins.UnicornArtifact) (artifact, error) {
	format := archiveZIP
	switch pin.Format {
	case "":
	case "7z":
		format = archiveSevenZip
	case "tar.zst":
		format = archiveTarZstd
	default:
		return artifact{}, fmt.Errorf("unsupported Unicorn archive format %q", pin.Format)
	}
	result := artifact{
		url: pin.URL, archiveSHA256: pin.ArchiveSHA256, librarySHA256: pin.LibrarySHA256,
		member: pin.Member, filename: pin.Filename, format: format,
	}
	result.dependencies = make([]artifact, len(pin.Dependencies))
	for index, dependency := range pin.Dependencies {
		converted, err := artifactFromPin(dependency)
		if err != nil {
			return artifact{}, err
		}
		result.dependencies[index] = converted
	}
	return result, nil
}
