package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// PEInfo summarizes PE identity checks on SBXtream.exe.
type PEInfo struct {
	ValidPE       bool
	Is32Bit       bool
	IsV119        bool
	TimeDateStamp uint32
	SizeOfImage   uint32
}

// VerifySBXtreamPE inspects SBXtream.exe using Go's stdlib debug/pe.
func VerifySBXtreamPE(exePath string) (PEInfo, error) {
	f, err := pe.Open(exePath)
	if err != nil {
		return PEInfo{}, err
	}
	defer f.Close()

	info := PEInfo{
		ValidPE:       true,
		TimeDateStamp: f.FileHeader.TimeDateStamp,
	}
	if opt32, ok := f.OptionalHeader.(*pe.OptionalHeader32); ok {
		info.Is32Bit = true
		info.SizeOfImage = opt32.SizeOfImage
		info.IsV119 = info.TimeDateStamp == ExpectedPETimeDateStamp && info.SizeOfImage == ExpectedPESizeOfImage
	}
	return info, nil
}

// PatchSourceStatus describes the directory containing extendSBX_EN.dat & winmm.dll.
type PatchSourceStatus struct {
	Dir          string
	DatPath      string
	DatSize      int64
	DLLPath      string
	DLLSize      int64
	Manifest     *PatchManifest
	ManifestErr  string
	Ready        bool
	MissingFiles []string
}

// InspectPatchSource checks whether dir contains the required patch payload files.
func InspectPatchSource(dir string) PatchSourceStatus {
	st := PatchSourceStatus{Dir: strings.TrimSpace(dir)}
	if st.Dir == "" {
		st.MissingFiles = []string{PatchArchiveName, PatchDLLName}
		return st
	}
	if abs, err := filepath.Abs(st.Dir); err == nil {
		st.Dir = abs
	}

	if p, ok := findFileCI(st.Dir, PatchArchiveName); ok {
		st.DatPath = p
		if fi, err := os.Stat(p); err == nil {
			st.DatSize = fi.Size()
		}
	} else {
		st.MissingFiles = append(st.MissingFiles, PatchArchiveName)
	}

	if p, ok := findFileCI(st.Dir, PatchDLLName); ok {
		st.DLLPath = p
		if fi, err := os.Stat(p); err == nil {
			st.DLLSize = fi.Size()
		}
	} else {
		st.MissingFiles = append(st.MissingFiles, PatchDLLName)
	}

	if m, err := LoadManifest(st.Dir); err != nil {
		st.ManifestErr = err.Error()
	} else {
		st.Manifest = m
	}

	st.Ready = st.DatPath != "" && st.DLLPath != ""
	return st
}

// FindDefaultPatchSource locates the patch payload directory automatically.
func FindDefaultPatchSource() string {
	var candidates []string
	add := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		for _, existing := range candidates {
			if existing == clean {
				return
			}
		}
		candidates = append(candidates, clean)
	}

	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		add(exeDir)
		add(filepath.Join(exeDir, "patch_data"))
		add(filepath.Join(exeDir, "payload"))
		// macOS .app bundle: MyApp.app/Contents/MacOS/<bin> -> Contents/Resources
		add(filepath.Join(exeDir, "..", "Resources"))
		add(filepath.Dir(exeDir))
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			rDir := filepath.Dir(resolved)
			add(rDir)
			add(filepath.Join(rDir, "patch_data"))
			add(filepath.Join(rDir, "..", "Resources"))
		}
	}

	if wd, err := os.Getwd(); err == nil {
		add(wd)
		add(filepath.Join(wd, "patch_data"))
		add(filepath.Join(wd, "dist"))
	}

	for _, dir := range candidates {
		if InspectPatchSource(dir).Ready {
			return dir
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

// PatchState represents the current installation state of a game directory.
type PatchState int

const (
	StateEmpty PatchState = iota
	StateInvalid
	StateNotPatched
	StatePartial
	StatePatched
)

func (s PatchState) String() string {
	switch s {
	case StateEmpty:
		return "No Folder Selected"
	case StateInvalid:
		return "Invalid Game Folder"
	case StateNotPatched:
		return "Not Patched"
	case StatePartial:
		return "Partially Patched"
	case StatePatched:
		return "Patched"
	default:
		return "Unknown"
	}
}

// GameStatus summarizes validation and patch status for a selected game directory.
type GameStatus struct {
	Dir string

	DirExists    bool
	ExePath      string
	PE           PEInfo
	PEErr        string
	IniPath      string
	BackupPath   string
	V119Path     string
	InstalledDat string
	InstalledDLL string
	LogPath      string

	IniHasEntry   bool
	IniEntryFirst bool

	State   PatchState
	Summary string
	Warning string

	Wine WinePrefixInfo
}

// CanInstall reports whether ApplyPatch can safely proceed on this game folder.
func (g GameStatus) CanInstall() bool {
	return g.DirExists && g.ExePath != "" && g.IniPath != ""
}

// CanUninstall reports whether there are patch artifacts or backups to remove/restore.
func (g GameStatus) CanUninstall() bool {
	if !g.DirExists || g.ExePath == "" {
		return false
	}
	return g.BackupPath != "" || g.InstalledDat != "" || g.InstalledDLL != "" || g.IniHasEntry || g.LogPath != ""
}

// NormalizeGameDirPath converts a dropped file path (e.g. SBXtream.exe) into its directory.
func NormalizeGameDirPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = strings.Trim(p, `"'`)
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return filepath.Dir(p)
	}
	return p
}

// InspectGameDir inspects gameDir without modifying any files.
func InspectGameDir(gameDir string) GameStatus {
	st := GameStatus{Dir: NormalizeGameDirPath(gameDir)}
	if st.Dir == "" {
		st.State = StateEmpty
		st.Summary = "Select or drop your Twinkle Crusaders Starlit Brave Xtream v1.19 folder."
		return st
	}
	if abs, err := filepath.Abs(st.Dir); err == nil {
		st.Dir = abs
	}

	fi, err := os.Stat(st.Dir)
	if err != nil || !fi.IsDir() {
		st.State = StateInvalid
		st.Summary = "Folder does not exist."
		return st
	}
	st.DirExists = true

	st.ExePath, _ = findFileCI(st.Dir, GameExeName)
	st.IniPath, _ = findFileCI(st.Dir, ArchiveIniName)
	st.BackupPath, _ = findFileCI(st.Dir, ArchiveIniBackupName)
	st.V119Path, _ = findFileCI(st.Dir, V119ArchiveName)
	st.InstalledDat, _ = findFileCI(st.Dir, PatchArchiveName)
	st.InstalledDLL, _ = findFileCI(st.Dir, PatchDLLName)
	st.LogPath, _ = findFileCI(st.Dir, PatchLogName)
	st.Wine = DetectWinePrefix(st.Dir)

	if st.ExePath != "" {
		if peInfo, err := VerifySBXtreamPE(st.ExePath); err != nil {
			st.PEErr = err.Error()
		} else {
			st.PE = peInfo
		}
	}

	if st.IniPath != "" {
		if raw, err := os.ReadFile(st.IniPath); err == nil {
			st.IniHasEntry, st.IniEntryFirst = inspectArchiveIni(raw)
		}
	}

	if st.ExePath == "" || st.IniPath == "" {
		st.State = StateInvalid
		var missing []string
		if st.ExePath == "" {
			missing = append(missing, GameExeName)
		}
		if st.IniPath == "" {
			missing = append(missing, ArchiveIniName)
		}
		st.Summary = fmt.Sprintf("Missing %s in this folder.", strings.Join(missing, " and "))
		return st
	}

	if st.PE.ValidPE && !st.PE.IsV119 {
		st.Warning = fmt.Sprintf(
			"SBXtream.exe PE signature does not match PC v1.19 (got TimeDateStamp=0x%08X, SizeOfImage=0x%X; expected 0x%08X / 0x%X). Make sure the v1.19 official update is applied.",
			st.PE.TimeDateStamp, st.PE.SizeOfImage, ExpectedPETimeDateStamp, ExpectedPESizeOfImage,
		)
	} else if st.V119Path == "" {
		st.Warning = "extendSBX119.dat was not found. Make sure the game is updated to v1.19."
	}

	hasDat := st.InstalledDat != ""
	hasDLL := st.InstalledDLL != ""
	switch {
	case hasDat && hasDLL && st.IniEntryFirst:
		st.State = StatePatched
		st.Summary = "English patch is installed. Original .dat files remain untouched."
	case hasDat || hasDLL || st.IniHasEntry:
		st.State = StatePartial
		st.Summary = "Partial patch detected. Click Install / Repair Patch to complete installation."
	default:
		st.State = StateNotPatched
		st.Summary = "Ready to install the non-destructive English patch."
	}

	return st
}

// DetectGameDir tries to find an SBXtream game folder automatically.
func DetectGameDir(initialHint string) string {
	if hint := NormalizeGameDirPath(initialHint); hint != "" {
		return hint
	}
	var candidates []string
	add := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		for _, c := range candidates {
			if c == clean {
				return
			}
		}
		candidates = append(candidates, clean)
	}

	if wd, err := os.Getwd(); err == nil {
		add(wd)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		add(exeDir)
		add(filepath.Dir(exeDir))
	}

	for _, dir := range candidates {
		if st := InspectGameDir(dir); st.CanInstall() {
			return dir
		}
	}
	return ""
}

// ProgressEvent reports incremental progress during install/uninstall.
type ProgressEvent struct {
	Fraction float64 // 0..1, or <0 for indeterminate
	Message  string
}

// PatchOptions configures ApplyPatch.
type PatchOptions struct {
	GameDir       string
	SourceDir     string
	VerifyHashes  bool
	ConfigureWine bool
	WinePrefix    string
}

// UninstallOptions configures UninstallPatch.
type UninstallOptions struct {
	GameDir string
}

// ApplyPatch installs the non-destructive English translation patch.
func ApplyPatch(opts PatchOptions, onProgress func(ProgressEvent)) error {
	emit := func(frac float64, msg string) {
		if onProgress != nil {
			onProgress(ProgressEvent{Fraction: frac, Message: msg})
		}
	}

	game := InspectGameDir(opts.GameDir)
	if !game.CanInstall() {
		return fmt.Errorf("%s", game.Summary)
	}

	src := InspectPatchSource(opts.SourceDir)
	if !src.Ready {
		return fmt.Errorf("missing patch files in %q: %s", src.Dir, strings.Join(src.MissingFiles, ", "))
	}

	// Step 1: Optional SHA-256 verification against patch_manifest.json.
	if opts.VerifyHashes && src.Manifest != nil {
		emit(0.05, "Verifying patch file integrity (SHA-256)...")
		for i, item := range []struct {
			name string
			path string
		}{
			{PatchArchiveName, src.DatPath},
			{PatchDLLName, src.DLLPath},
		} {
			expected, ok := src.Manifest.ExpectedEntry(item.name)
			if !ok || expected.SHA256 == "" {
				continue
			}
			got, err := fileSHA256(item.path)
			if err != nil {
				return fmt.Errorf("failed reading %s: %w", item.name, err)
			}
			if !strings.EqualFold(got, expected.SHA256) {
				return fmt.Errorf("%s failed SHA-256 check (file may be corrupted or incomplete)", item.name)
			}
			emit(0.05+0.15*float64(i+1)/2.0, fmt.Sprintf("Verified %s", item.name))
		}
	}

	// Step 2: Back up original archive.ini if archive.ini.orig doesn't exist yet.
	backupPath := game.BackupPath
	if backupPath == "" {
		emit(0.22, "Backing up original archive.ini to archive.ini.orig...")
		backupPath = filepath.Join(game.Dir, ArchiveIniBackupName)
		rawIni, err := os.ReadFile(game.IniPath)
		if err != nil {
			return fmt.Errorf("failed reading %s: %w", filepath.Base(game.IniPath), err)
		}
		if err := writeFileAtomic(backupPath, rawIni, 0o644); err != nil {
			return fmt.Errorf("failed creating archive.ini.orig (check folder permissions): %w", err)
		}
	}

	// Step 3: Copy extendSBX_EN.dat and winmm.dll with streaming progress.
	totalBytes := src.DatSize + src.DLLSize
	if totalBytes <= 0 {
		totalBytes = 1
	}
	var copiedSoFar int64

	copyPayload := func(srcPath, canonicalName, existingPath string) error {
		dstPath := filepath.Join(game.Dir, canonicalName)
		same, _ := sameFilePath(srcPath, dstPath)
		if same {
			copiedSoFar += fileSize(srcPath)
			emit(0.25+0.60*float64(copiedSoFar)/float64(totalBytes), fmt.Sprintf("%s already in game folder (skipping copy)", canonicalName))
			return nil
		}
		if existingPath != "" {
			if sameExisting, _ := sameFilePath(srcPath, existingPath); sameExisting {
				// Source already in game dir under different casing on a case-sensitive FS.
				copiedSoFar += fileSize(srcPath)
				emit(0.25+0.60*float64(copiedSoFar)/float64(totalBytes), fmt.Sprintf("%s already in game folder", filepath.Base(existingPath)))
				return nil
			}
		}

		baseCopied := copiedSoFar
		emit(0.25+0.60*float64(copiedSoFar)/float64(totalBytes), fmt.Sprintf("Copying %s...", canonicalName))
		err := copyFileAtomic(srcPath, dstPath, func(written int64) {
			cur := baseCopied + written
			frac := 0.25 + 0.60*float64(cur)/float64(totalBytes)
			if frac > 0.85 {
				frac = 0.85
			}
			emit(frac, fmt.Sprintf("Copying %s (%s / %s)...", canonicalName, formatBytes(written), formatBytes(fileSize(srcPath))))
		})
		if err != nil {
			return fmt.Errorf("failed copying %s (make sure the game is closed and folder is writable): %w", canonicalName, err)
		}
		copiedSoFar += fileSize(srcPath)

		// On case-sensitive filesystems, clean up stale differently-cased duplicate (e.g. WINMM.DLL).
		if existingPath != "" && existingPath != dstPath {
			if sameDst, _ := sameFilePath(existingPath, dstPath); !sameDst {
				_ = os.Remove(existingPath)
			}
		}
		return nil
	}

	if err := copyPayload(src.DatPath, PatchArchiveName, game.InstalledDat); err != nil {
		return err
	}
	if err := copyPayload(src.DLLPath, PatchDLLName, game.InstalledDLL); err != nil {
		return err
	}

	// Step 4: Prepend file=extendSBX_EN.dat to archive.ini using archive.ini.orig as base.
	emit(0.88, "Updating archive.ini (prepending file=extendSBX_EN.dat)...")
	origBytes, err := os.ReadFile(backupPath)
	if err != nil {
		return fmt.Errorf("failed reading archive.ini.orig: %w", err)
	}
	updatedIni := buildPatchedArchiveIni(origBytes)
	if err := writeFileAtomic(game.IniPath, updatedIni, 0o644); err != nil {
		return fmt.Errorf("failed updating archive.ini (make sure the game is closed and folder is writable): %w", err)
	}

	// Step 5: Optional Wine / Proton DLL override in user.reg.
	if opts.ConfigureWine && strings.TrimSpace(opts.WinePrefix) != "" {
		emit(0.95, "Configuring Wine/Proton DLL override (winmm=native,builtin)...")
		if err := ConfigureWineWinmmOverride(opts.WinePrefix); err != nil {
			return fmt.Errorf("patch files installed, but Wine DLL override failed: %w", err)
		}
	}

	emit(1.0, "Done! English patch installed cleanly.")
	return nil
}

// UninstallPatch restores archive.ini and removes patch files without touching original game data.
func UninstallPatch(opts UninstallOptions, onProgress func(ProgressEvent)) error {
	emit := func(frac float64, msg string) {
		if onProgress != nil {
			onProgress(ProgressEvent{Fraction: frac, Message: msg})
		}
	}

	game := InspectGameDir(opts.GameDir)
	if !game.DirExists || game.ExePath == "" {
		return fmt.Errorf("%s not found in %q", GameExeName, game.Dir)
	}

	emit(0.25, "Restoring original archive.ini...")
	iniTarget := game.IniPath
	if iniTarget == "" {
		iniTarget = filepath.Join(game.Dir, ArchiveIniName)
	}
	if game.BackupPath != "" {
		rawOrig, err := os.ReadFile(game.BackupPath)
		if err != nil {
			return fmt.Errorf("failed reading archive.ini.orig: %w", err)
		}
		if err := writeFileAtomic(iniTarget, rawOrig, 0o644); err != nil {
			return fmt.Errorf("failed restoring archive.ini: %w", err)
		}
	} else if game.IniPath != "" {
		rawCur, err := os.ReadFile(game.IniPath)
		if err != nil {
			return fmt.Errorf("failed reading archive.ini: %w", err)
		}
		cleaned := stripPatchArchiveIni(rawCur)
		if err := writeFileAtomic(iniTarget, cleaned, 0o644); err != nil {
			return fmt.Errorf("failed cleaning archive.ini: %w", err)
		}
	}

	toRemove := []struct {
		label string
		path  string
	}{
		{PatchArchiveName, game.InstalledDat},
		{PatchDLLName, game.InstalledDLL},
		{PatchLogName, game.LogPath},
	}
	for i, item := range toRemove {
		if item.path == "" {
			continue
		}
		emit(0.45+0.50*float64(i+1)/float64(len(toRemove)), fmt.Sprintf("Removing %s...", filepath.Base(item.path)))
		if err := os.Remove(item.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed removing %s (make sure the game is closed): %w", filepath.Base(item.path), err)
		}
	}

	emit(1.0, "Done! English patch uninstalled and original game restored.")
	return nil
}

// inspectArchiveIni checks raw archive.ini bytes (CP932/ASCII-safe) for file=extendSBX_EN.dat.
func inspectArchiveIni(raw []byte) (hasEntry bool, isFirst bool) {
	lines := splitRawLines(raw)
	firstNonEmptySeen := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(string(line))
		if trimmed == "" {
			continue
		}
		match := strings.EqualFold(trimmed, ArchiveIniEntry)
		if !firstNonEmptySeen {
			firstNonEmptySeen = true
			if match {
				isFirst = true
			}
		}
		if match {
			hasEntry = true
		}
	}
	return hasEntry, isFirst
}

// buildPatchedArchiveIni prepends file=extendSBX_EN.dat with CRLF line endings
// while keeping all non-matching raw lines intact (preserving CP932/Shift-JIS bytes).
func buildPatchedArchiveIni(origRaw []byte) []byte {
	lines := splitRawLines(origRaw)
	var out bytes.Buffer
	out.WriteString(ArchiveIniEntry)
	out.WriteString("\r\n")
	for _, line := range lines {
		if strings.EqualFold(strings.TrimSpace(string(line)), ArchiveIniEntry) {
			continue
		}
		out.Write(line)
		out.WriteString("\r\n")
	}
	return out.Bytes()
}

// stripPatchArchiveIni removes file=extendSBX_EN.dat lines while preserving raw bytes and CRLF.
func stripPatchArchiveIni(raw []byte) []byte {
	lines := splitRawLines(raw)
	var out bytes.Buffer
	for _, line := range lines {
		if strings.EqualFold(strings.TrimSpace(string(line)), ArchiveIniEntry) {
			continue
		}
		out.Write(line)
		out.WriteString("\r\n")
	}
	return out.Bytes()
}

func splitRawLines(raw []byte) [][]byte {
	// Strip UTF-8 BOM if somehow present.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	raw = bytes.TrimSuffix(raw, []byte("\r\n"))
	raw = bytes.TrimSuffix(raw, []byte("\n"))
	if len(raw) == 0 {
		return nil
	}
	parts := bytes.Split(raw, []byte("\n"))
	for i := range parts {
		parts[i] = bytes.TrimSuffix(parts[i], []byte("\r"))
	}
	return parts
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileSize(path string) int64 {
	if fi, err := os.Stat(path); err == nil {
		return fi.Size()
	}
	return 0
}

func sameFilePath(a, b string) (bool, error) {
	fiA, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	fiB, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(fiA, fiB), nil
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".sbx_tmp_*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := replaceFile(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func copyFileAtomic(src, dst string, onBytes func(written int64)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".sbx_copy_*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	buf := make([]byte, 512*1024)
	var total int64
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			wn, werr := tmp.Write(buf[:n])
			if werr != nil {
				_ = tmp.Close()
				return werr
			}
			total += int64(wn)
			if onBytes != nil {
				onBytes(total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = tmp.Close()
			return rerr
		}
	}

	if err := tmp.Chmod(0o644); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := replaceFile(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func replaceFile(tmpPath, dst string) error {
	if err := os.Rename(tmpPath, dst); err == nil {
		return nil
	} else if runtime.GOOS == "windows" {
		// On Windows, if destination exists and Rename failed (e.g. read-only),
		// clear read-only bit and retry once.
		_ = os.Chmod(dst, 0o666)
		if err2 := os.Rename(tmpPath, dst); err2 == nil {
			return nil
		}
		return err
	} else {
		return err
	}
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
