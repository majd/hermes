package fairplay

import (
	"fmt"
	"path"
	"strings"
)

type macOSSINFManifest struct {
	SINFPaths            []string `plist:"SinfPaths,omitempty"`
	SINFReplicationPaths []string `plist:"SinfReplicationPaths,omitempty"`
}

func macOSSINFMember(root, relative string) (string, error) {
	if relative == "" || path.IsAbs(relative) || strings.Contains(relative, `\`) {
		return "", fmt.Errorf("unsafe SINF replication path %q", relative)
	}
	clean := path.Clean(relative)
	if clean != relative || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") ||
		!strings.HasSuffix(strings.ToLower(clean), ".sinf") || !strings.Contains("/"+clean, "/SC_Info/") {
		return "", fmt.Errorf("unsafe SINF replication path %q", relative)
	}
	member := path.Join(root, clean)
	if !strings.HasPrefix(member, root+"/") {
		return "", fmt.Errorf("SINF replication path escapes its app bundle: %q", relative)
	}
	return member, nil
}
