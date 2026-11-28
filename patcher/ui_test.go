package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func hasTextContaining(texts []string, sub string) bool {
	for _, s := range texts {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func newSyncTestApp(gameDir, srcDir string) (*PatcherApp, *string) {
	app := NewPatcherApp(gameDir, srcDir)
	copied := ""
	app.dispatch = func(fn func()) { fn() }
	app.runAsync = func(fn func()) { fn() }
	app.copyText = func(s string) { copied = s }
	return app, &copied
}

func TestHeadlessGUIDropInstallAndUninstall(t *testing.T) {
	gameDir, srcDir, _ := setupFixture(t)
	app, _ := newSyncTestApp("", srcDir)

	tt := ui.NewTester(app.view, 620, 560)
	if !tt.HasText("No Folder Selected") {
		t.Fatalf("expected initial empty state, texts=%q", tt.Texts())
	}

	// Simulate dragging SBXtream.exe onto the window (normalizes to game folder).
	if !tt.DropFiles(200, 150, filepath.Join(gameDir, GameExeName)) {
		t.Fatalf("DropFiles was not accepted by view")
	}
	if app.game.State != StateNotPatched {
		t.Fatalf("expected StateNotPatched after drop, got %v", app.game.State)
	}
	if !tt.HasText("Not Patched") || !hasTextContaining(tt.Texts(), "SBXtream.exe v1.19 ✓") {
		t.Fatalf("expected v1.19 verified badge/text, texts=%q", tt.Texts())
	}

	// Click Install Patch
	if err := tt.Click("Install Patch"); err != nil {
		t.Fatalf("Click Install Patch failed: %v", err)
	}
	if app.game.State != StatePatched {
		t.Fatalf("expected StatePatched after install, got %v (banner=%q)", app.game.State, app.bannerText)
	}
	if !tt.HasText("Patched") {
		t.Fatalf("expected Patched badge, texts=%q", tt.Texts())
	}

	// Click Uninstall Patch
	if err := tt.Click("Uninstall Patch"); err != nil {
		t.Fatalf("Click Uninstall Patch failed: %v", err)
	}
	if app.game.State != StateNotPatched {
		t.Fatalf("expected StateNotPatched after uninstall, got %v", app.game.State)
	}
}

func TestHeadlessGUIWinePrefixCardAndCopy(t *testing.T) {
	root := t.TempDir()
	pfxDir := filepath.Join(root, "pfx")
	gameDir := filepath.Join(pfxDir, "drive_c", "SBXtream")
	srcDir := filepath.Join(root, "patch")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(pfxDir, "user.reg"), []byte("WINE REGISTRY Version 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, GameExeName), makeFakePE32(ExpectedPETimeDateStamp, ExpectedPESizeOfImage), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, ArchiveIniName), []byte("file=extendSBX119.dat\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, PatchArchiveName), []byte("dat"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, PatchDLLName), []byte("dll"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, copied := newSyncTestApp(gameDir, srcDir)
	tt := ui.NewTester(app.view, 620, 680)

	if !tt.HasText("Wine / Proton Compatibility") {
		t.Fatalf("expected Wine / Proton card when prefix detected, texts=%q", tt.Texts())
	}
	if err := tt.Click("Copy Steam Option"); err != nil {
		t.Fatalf("Click Copy Steam Option failed: %v", err)
	}
	if *copied != SteamLaunchOption {
		t.Fatalf("expected copied %q, got %q", SteamLaunchOption, *copied)
	}

	// Installing with auto-checked Wine override updates user.reg too.
	if err := tt.Click("Install Patch"); err != nil {
		t.Fatalf("Click Install Patch failed: %v", err)
	}
	if !InspectWinePrefix(pfxDir).HasNativeWinmm {
		t.Fatalf("expected winmm=native,builtin written to user.reg")
	}
}
