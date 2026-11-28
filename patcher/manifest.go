package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// buildVersion can be overridden at link time with:
// -ldflags "-X main.buildVersion=v0.1"
var buildVersion = "v0.1"

const (
	AppTitle = "Twinkle☆Crusaders SBXtream — English Patcher"

	GameExeName          = "SBXtream.exe"
	ArchiveIniName       = "archive.ini"
	ArchiveIniBackupName = "archive.ini.orig"
	V119ArchiveName      = "extendSBX119.dat"
	PatchArchiveName     = "extendSBX_EN.dat"
	PatchDLLName         = "winmm.dll"
	PatchLogName         = "tc_sbx_patch.log"
	ManifestFileName     = "patch_manifest.json"
	ArchiveIniEntry      = "file=extendSBX_EN.dat"

	// SBXtream.exe PC v1.19 PE identity (verified by tests/test_engine_sigs.py).
	ExpectedPETimeDateStamp uint32 = 0x51CAAC26
	ExpectedPESizeOfImage   uint32 = 0x450000
)

// ManifestFileEntry stores verified metadata for a single patch payload file.
type ManifestFileEntry struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// PatchManifest describes a packaged English patch release.
type PatchManifest struct {
	Version string                       `json:"version"`
	Files   map[string]ManifestFileEntry `json:"files"`
}

// LoadManifest reads patch_manifest.json from dir if present.
// Returns (nil, nil) if no manifest file exists in dir.
func LoadManifest(dir string) (*PatchManifest, error) {
	path, ok := findFileCI(dir, ManifestFileName)
	if !ok {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m PatchManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// ExpectedEntry looks up a filename in the manifest case-insensitively.
func (m *PatchManifest) ExpectedEntry(name string) (ManifestFileEntry, bool) {
	if m == nil || len(m.Files) == 0 {
		return ManifestFileEntry{}, false
	}
	for k, v := range m.Files {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return ManifestFileEntry{}, false
}

// PatchVersion returns the manifest version if present, otherwise buildVersion.
func (m *PatchManifest) PatchVersion() string {
	if m != nil && strings.TrimSpace(m.Version) != "" {
		return strings.TrimSpace(m.Version)
	}
	return buildVersion
}

// PayloadFiles returns the required payload filenames for installation.
func PayloadFiles() []string {
	return []string{PatchArchiveName, PatchDLLName}
}

// findFileCI locates targetName inside dir without assuming case-insensitivity
// from the host filesystem (important on Linux ext4 and case-sensitive APFS).
func findFileCI(dir, targetName string) (string, bool) {
	if dir == "" || targetName == "" {
		return "", false
	}
	direct := filepath.Join(dir, targetName)
	if info, err := os.Stat(direct); err == nil && !info.IsDir() {
		return direct, true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.EqualFold(entry.Name(), targetName) {
			return filepath.Join(dir, entry.Name()), true
		}
	}
	return "", false
}
