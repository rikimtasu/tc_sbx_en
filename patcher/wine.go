package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	SteamLaunchOption = `WINEDLLOVERRIDES="winmm=n,b" %command%`
	WineLaunchCommand = `WINEDLLOVERRIDES="winmm=n,b" wine SBXtream.exe`

	wineDllOverridesHeader = `[Software\\Wine\\DllOverrides]`
	wineWinmmValue         = "native,builtin"
)

// WinePrefixInfo describes a detected or user-selected Wine/Proton/CrossOver/Whisky prefix.
type WinePrefixInfo struct {
	PrefixDir      string
	UserRegPath    string
	Detected       bool
	WinmmOverride  string
	HasNativeWinmm bool
}

// NeedsWineGuidance reports whether the UI should surface Wine/Proton DLL override helpers.
func NeedsWineGuidance(wine WinePrefixInfo) bool {
	return runtime.GOOS != "windows" || wine.Detected
}

// DetectWinePrefix walks up from gameDir looking for a Wine/Proton/CrossOver/Whisky
// drive_c prefix containing user.reg, falling back to $WINEPREFIX on non-Windows hosts.
func DetectWinePrefix(gameDir string) WinePrefixInfo {
	if gameDir != "" {
		cur := filepath.Clean(gameDir)
		for i := 0; i < 12; i++ {
			if strings.EqualFold(filepath.Base(cur), "drive_c") {
				prefix := filepath.Dir(cur)
				if info := InspectWinePrefix(prefix); info.Detected {
					return info
				}
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}

	if runtime.GOOS != "windows" {
		if envPrefix := strings.TrimSpace(os.Getenv("WINEPREFIX")); envPrefix != "" {
			if info := InspectWinePrefix(envPrefix); info.Detected {
				return info
			}
		}
	}
	return WinePrefixInfo{}
}

// InspectWinePrefix inspects a Wine/Proton prefix directory (or its pfx/ subdirectory).
func InspectWinePrefix(prefixDir string) WinePrefixInfo {
	prefixDir = strings.TrimSpace(prefixDir)
	if prefixDir == "" {
		return WinePrefixInfo{}
	}
	if abs, err := filepath.Abs(prefixDir); err == nil {
		prefixDir = abs
	}

	// Proton compatdata folders keep user.reg inside compatdata/<appid>/pfx/.
	candidates := []string{prefixDir, filepath.Join(prefixDir, "pfx")}
	for _, cand := range candidates {
		regPath, ok := findFileCI(cand, "user.reg")
		if !ok {
			continue
		}
		info := WinePrefixInfo{
			PrefixDir:   cand,
			UserRegPath: regPath,
			Detected:    true,
		}
		if raw, err := os.ReadFile(regPath); err == nil {
			val, found := readWinmmOverrideFromUserReg(string(raw))
			if found {
				info.WinmmOverride = val
				info.HasNativeWinmm = isNativeFirstOverride(val)
			}
		}
		return info
	}
	return WinePrefixInfo{}
}

// ConfigureWineWinmmOverride safely ensures "winmm"="native,builtin" is set in
// [Software\\Wine\\DllOverrides] inside the prefix's user.reg (with a one-time backup).
func ConfigureWineWinmmOverride(prefixDir string) error {
	info := InspectWinePrefix(prefixDir)
	if !info.Detected {
		return fmt.Errorf("user.reg not found in Wine/Proton prefix %q", prefixDir)
	}

	raw, err := os.ReadFile(info.UserRegPath)
	if err != nil {
		return err
	}

	backupPath := filepath.Join(info.PrefixDir, "user.reg.sbx_orig")
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		if err := writeFileAtomic(backupPath, raw, 0o644); err != nil {
			return fmt.Errorf("failed backing up user.reg: %w", err)
		}
	}

	updated := upsertWinmmOverrideInUserReg(string(raw))
	return writeFileAtomic(info.UserRegPath, []byte(updated), 0o644)
}

func isNativeFirstOverride(val string) bool {
	v := strings.ToLower(strings.TrimSpace(val))
	if v == "" {
		return false
	}
	first := strings.SplitN(v, ",", 2)[0]
	first = strings.TrimSpace(first)
	return first == "native" || first == "n"
}

func isDllOverridesSection(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "[") {
		return false
	}
	closeIdx := strings.Index(trimmed, "]")
	if closeIdx <= 1 {
		return false
	}
	sec := trimmed[:closeIdx+1]
	return strings.EqualFold(sec, wineDllOverridesHeader)
}

func readWinmmOverrideFromUserReg(content string) (string, bool) {
	inSection := false
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if strings.HasPrefix(line, "[") {
			inSection = isDllOverridesSection(line)
			continue
		}
		if !inSection {
			continue
		}
		if k, v, ok := parseRegStringEntry(line); ok && strings.EqualFold(k, "winmm") {
			return v, true
		}
	}
	return "", false
}

func upsertWinmmOverrideInUserReg(content string) string {
	newline := "\n"
	if strings.Contains(content, "\r\n") {
		newline = "\r\n"
	}

	rawLines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	// Preserve trailing newline behavior cleanly.
	hadTrailingNL := len(rawLines) > 0 && rawLines[len(rawLines)-1] == ""
	if hadTrailingNL {
		rawLines = rawLines[:len(rawLines)-1]
	}

	entryLine := fmt.Sprintf(`"winmm"=%q`, wineWinmmValue)
	inSection := false
	sectionFound := false
	inserted := false
	insertIdx := -1

	for i, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			if inSection && !inserted {
				insertIdx = i
			}
			inSection = isDllOverridesSection(trimmed)
			if inSection {
				sectionFound = true
			}
			continue
		}
		if inSection {
			if k, _, ok := parseRegStringEntry(trimmed); ok && strings.EqualFold(k, "winmm") {
				rawLines[i] = entryLine
				inserted = true
			}
		}
	}

	if sectionFound && !inserted {
		if insertIdx == -1 {
			// Section went to EOF.
			for len(rawLines) > 0 && strings.TrimSpace(rawLines[len(rawLines)-1]) == "" {
				rawLines = rawLines[:len(rawLines)-1]
			}
			rawLines = append(rawLines, entryLine)
		} else {
			// Insert just before trailing blank lines preceding the next section.
			pos := insertIdx
			for pos > 0 && strings.TrimSpace(rawLines[pos-1]) == "" {
				pos--
			}
			out := make([]string, 0, len(rawLines)+1)
			out = append(out, rawLines[:pos]...)
			out = append(out, entryLine)
			out = append(out, rawLines[pos:]...)
			rawLines = out
		}
	} else if !sectionFound {
		if len(rawLines) > 0 && strings.TrimSpace(rawLines[len(rawLines)-1]) != "" {
			rawLines = append(rawLines, "")
		}
		rawLines = append(rawLines, wineDllOverridesHeader, entryLine)
	}

	return strings.Join(rawLines, newline) + newline
}

func parseRegStringEntry(line string) (key, val string, ok bool) {
	eq := strings.Index(line, "=")
	if eq < 2 {
		return "", "", false
	}
	k := strings.TrimSpace(line[:eq])
	v := strings.TrimSpace(line[eq+1:])
	if len(k) < 2 || k[0] != '"' || k[len(k)-1] != '"' {
		return "", "", false
	}
	if len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' {
		return "", "", false
	}
	return k[1 : len(k)-1], v[1 : len(v)-1], true
}
