package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeFakePE32 constructs a minimal valid PE32 file with the given TimeDateStamp and SizeOfImage.
func makeFakePE32(timestamp, sizeOfImage uint32) []byte {
	buf := make([]byte, 0x200)
	// DOS header
	buf[0] = 'M'
	buf[1] = 'Z'
	const peOff = 0x80
	binary.LittleEndian.PutUint32(buf[0x3C:0x40], peOff)

	// PE signature
	copy(buf[peOff:peOff+4], []byte{'P', 'E', 0, 0})

	// COFF FileHeader (20 bytes starting at peOff+4)
	fh := peOff + 4
	binary.LittleEndian.PutUint16(buf[fh+0:fh+2], 0x014c) // IMAGE_FILE_MACHINE_I386
	binary.LittleEndian.PutUint16(buf[fh+2:fh+4], 0)      // NumberOfSections
	binary.LittleEndian.PutUint32(buf[fh+4:fh+8], timestamp)
	binary.LittleEndian.PutUint16(buf[fh+16:fh+18], 224) // SizeOfOptionalHeader (PE32)
	binary.LittleEndian.PutUint16(buf[fh+18:fh+20], 0x0102)

	// OptionalHeader32 (starting at fh+20)
	opt := fh + 20
	binary.LittleEndian.PutUint16(buf[opt+0:opt+2], 0x010b) // PE32 magic
	binary.LittleEndian.PutUint32(buf[opt+56:opt+60], sizeOfImage)
	binary.LittleEndian.PutUint32(buf[opt+92:opt+96], 16) // NumberOfRvaAndSizes (matches 224-byte OptionalHeader32)
	return buf
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func setupFixture(t *testing.T) (gameDir, srcDir string, origIni []byte) {
	t.Helper()
	root := t.TempDir()
	gameDir = filepath.Join(root, "game")
	srcDir = filepath.Join(root, "patch")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Include a CP932 comment line (Shift-JIS bytes for "テスト") to verify raw-byte preservation.
	origIni = append([]byte("file=extendSBX119.dat\r\n\r\n; "), []byte{0x83, 0x65, 0x83, 0x58, 0x83, 0x67}...)
	origIni = append(origIni, []byte("\r\nfile=archive.dat\r\n")...)

	if err := os.WriteFile(filepath.Join(gameDir, GameExeName), makeFakePE32(ExpectedPETimeDateStamp, ExpectedPESizeOfImage), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, ArchiveIniName), origIni, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, V119ArchiveName), []byte("orig119"), 0o644); err != nil {
		t.Fatal(err)
	}

	datBytes := []byte("GAMEDAT PAC2 fake translated archive payload")
	dllBytes := []byte("MZ fake winmm.dll proxy")
	if err := os.WriteFile(filepath.Join(srcDir, PatchArchiveName), datBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, PatchDLLName), dllBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := PatchManifest{
		Version: "v0.1",
		Files: map[string]ManifestFileEntry{
			PatchArchiveName: {SHA256: sha256Hex(datBytes), Size: int64(len(datBytes))},
			PatchDLLName:     {SHA256: sha256Hex(dllBytes), Size: int64(len(dllBytes))},
		},
	}
	rawM, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, ManifestFileName), rawM, 0o644); err != nil {
		t.Fatal(err)
	}
	return gameDir, srcDir, origIni
}

func TestApplyReinstallAndUninstallPatch(t *testing.T) {
	gameDir, srcDir, origIni := setupFixture(t)

	st := InspectGameDir(gameDir)
	if st.State != StateNotPatched {
		t.Fatalf("expected StateNotPatched, got %v (%s)", st.State, st.Summary)
	}
	if !st.PE.ValidPE || !st.PE.IsV119 {
		t.Fatalf("expected valid v1.19 PE, got %+v (err=%s)", st.PE, st.PEErr)
	}
	if st.Warning != "" {
		t.Fatalf("unexpected warning: %s", st.Warning)
	}

	if err := ApplyPatch(PatchOptions{
		GameDir:      gameDir,
		SourceDir:    srcDir,
		VerifyHashes: true,
	}, nil); err != nil {
		t.Fatalf("ApplyPatch failed: %v", err)
	}

	// Verify backup matches original bytes exactly.
	gotBackup, err := os.ReadFile(filepath.Join(gameDir, ArchiveIniBackupName))
	if err != nil {
		t.Fatalf("missing backup: %v", err)
	}
	if !bytes.Equal(gotBackup, origIni) {
		t.Fatalf("archive.ini.orig mismatch:\ngot:  %x\nwant: %x", gotBackup, origIni)
	}

	// Verify archive.ini starts with CRLF entry and preserves Shift-JIS bytes.
	gotIni, err := os.ReadFile(filepath.Join(gameDir, ArchiveIniName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(gotIni, []byte("file=extendSBX_EN.dat\r\nfile=extendSBX119.dat\r\n")) {
		t.Fatalf("unexpected archive.ini content: %q", string(gotIni))
	}
	if !bytes.Contains(gotIni, []byte{0x83, 0x65, 0x83, 0x58, 0x83, 0x67}) {
		t.Fatalf("Shift-JIS bytes were not preserved in archive.ini")
	}

	stAfter := InspectGameDir(gameDir)
	if stAfter.State != StatePatched {
		t.Fatalf("expected StatePatched, got %v", stAfter.State)
	}

	// Reinstall should be idempotent and never duplicate file=extendSBX_EN.dat.
	if err := ApplyPatch(PatchOptions{
		GameDir:      gameDir,
		SourceDir:    srcDir,
		VerifyHashes: true,
	}, nil); err != nil {
		t.Fatalf("reinstall failed: %v", err)
	}
	gotIni2, _ := os.ReadFile(filepath.Join(gameDir, ArchiveIniName))
	if strings.Count(strings.ToLower(string(gotIni2)), "file=extendsbx_en.dat") != 1 {
		t.Fatalf("duplicate entry in archive.ini after reinstall: %q", string(gotIni2))
	}

	// Simulate runtime log written by winmm.dll.
	if err := os.WriteFile(filepath.Join(gameDir, PatchLogName), []byte("ok\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Uninstall restores original archive.ini byte-for-byte and removes patch artifacts.
	if err := UninstallPatch(UninstallOptions{GameDir: gameDir}, nil); err != nil {
		t.Fatalf("UninstallPatch failed: %v", err)
	}
	restoredIni, _ := os.ReadFile(filepath.Join(gameDir, ArchiveIniName))
	if !bytes.Equal(restoredIni, origIni) {
		t.Fatalf("restored archive.ini mismatch:\ngot:  %x\nwant: %x", restoredIni, origIni)
	}
	for _, removed := range []string{PatchArchiveName, PatchDLLName, PatchLogName} {
		if _, err := os.Stat(filepath.Join(gameDir, removed)); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed", removed)
		}
	}
	if stEnd := InspectGameDir(gameDir); stEnd.State != StateNotPatched {
		t.Fatalf("expected StateNotPatched after uninstall, got %v", stEnd.State)
	}
}

func TestSameDirectoryInstallAndChecksumFailure(t *testing.T) {
	gameDir, srcDir, _ := setupFixture(t)

	// Corrupt extendSBX_EN.dat in srcDir and confirm hash verification rejects it.
	if err := os.WriteFile(filepath.Join(srcDir, PatchArchiveName), []byte("corrupted!"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPatch(PatchOptions{
		GameDir:      gameDir,
		SourceDir:    srcDir,
		VerifyHashes: true,
	}, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 failure, got %v", err)
	}

	// Place payload files directly inside gameDir (extract-into-game-folder workflow).
	payloadDat := []byte("in-place dat payload")
	payloadDLL := []byte("in-place dll payload")
	if err := os.WriteFile(filepath.Join(gameDir, PatchArchiveName), payloadDat, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, PatchDLLName), payloadDLL, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPatch(PatchOptions{
		GameDir:      gameDir,
		SourceDir:    gameDir,
		VerifyHashes: false,
	}, nil); err != nil {
		t.Fatalf("in-place ApplyPatch failed: %v", err)
	}
	gotDat, _ := os.ReadFile(filepath.Join(gameDir, PatchArchiveName))
	if !bytes.Equal(gotDat, payloadDat) {
		t.Fatalf("in-place dat was altered or truncated")
	}
}

func TestWinePrefixDetectionAndUserRegPatching(t *testing.T) {
	root := t.TempDir()
	compatDir := filepath.Join(root, "compatdata", "12345")
	pfxDir := filepath.Join(compatDir, "pfx")
	gameDir := filepath.Join(pfxDir, "drive_c", "Games", "SBXtream")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}

	initialReg := "WINE REGISTRY Version 2\n;; All keys relative to \\\\User\\\\S-1-5-21\n\n[Software\\\\Wine\\\\DllOverrides] 1700000000\n\"d3d9\"=\"native,builtin\"\n\"winmm\"=\"builtin\"\n\n[Software\\\\Wine\\\\Fonts]\n\"Smooth\"=\"Y\"\n"
	regPath := filepath.Join(pfxDir, "user.reg")
	if err := os.WriteFile(regPath, []byte(initialReg), 0o644); err != nil {
		t.Fatal(err)
	}

	// Auto-detect from inside drive_c
	detected := DetectWinePrefix(gameDir)
	if !detected.Detected || detected.PrefixDir != pfxDir {
		t.Fatalf("expected prefix %q, got %+v", pfxDir, detected)
	}
	if detected.HasNativeWinmm || detected.WinmmOverride != "builtin" {
		t.Fatalf("expected builtin override initially, got %+v", detected)
	}

	// Inspecting compatdata dir directly should descend into pfx/
	fromCompat := InspectWinePrefix(compatDir)
	if !fromCompat.Detected || fromCompat.PrefixDir != pfxDir {
		t.Fatalf("expected InspectWinePrefix(compatdata) to find pfx, got %+v", fromCompat)
	}

	// Configure override
	if err := ConfigureWineWinmmOverride(pfxDir); err != nil {
		t.Fatalf("ConfigureWineWinmmOverride failed: %v", err)
	}

	// Backup exists and preserves original
	bak, err := os.ReadFile(filepath.Join(pfxDir, "user.reg.sbx_orig"))
	if err != nil || string(bak) != initialReg {
		t.Fatalf("unexpected user.reg.sbx_orig backup: err=%v", err)
	}

	after := InspectWinePrefix(pfxDir)
	if !after.HasNativeWinmm || after.WinmmOverride != "native,builtin" {
		t.Fatalf("expected winmm=native,builtin after configure, got %+v", after)
	}

	// Sibling entry preserved
	rawAfter, _ := os.ReadFile(regPath)
	if !strings.Contains(string(rawAfter), `"d3d9"="native,builtin"`) {
		t.Fatalf("sibling override lost in user.reg:\n%s", string(rawAfter))
	}
	if !strings.Contains(string(rawAfter), `[Software\\Wine\\Fonts]`) {
		t.Fatalf("following section lost in user.reg:\n%s", string(rawAfter))
	}

	// Test creating section from scratch when absent
	emptyPfx := filepath.Join(root, "empty_pfx")
	if err := os.MkdirAll(emptyPfx, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(emptyPfx, "user.reg"), []byte("WINE REGISTRY Version 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ConfigureWineWinmmOverride(emptyPfx); err != nil {
		t.Fatalf("ConfigureWineWinmmOverride on minimal user.reg failed: %v", err)
	}
	if info := InspectWinePrefix(emptyPfx); !info.HasNativeWinmm {
		t.Fatalf("expected native winmm override on minimal user.reg, got %+v", info)
	}
}

func TestRealSBXtreamPEIfPresent(t *testing.T) {
	realExe := `D:\Video_Game\Visual Novel\Lillian\PSS\SBXtream\SBXtream.exe`
	if _, err := os.Stat(realExe); err != nil {
		t.Skip("local SBXtream.exe not present")
	}
	peInfo, err := VerifySBXtreamPE(realExe)
	if err != nil {
		t.Fatalf("VerifySBXtreamPE failed on real exe: %v", err)
	}
	if !peInfo.ValidPE || !peInfo.IsV119 {
		t.Fatalf("expected real SBXtream.exe to verify as v1.19, got %+v", peInfo)
	}
}
