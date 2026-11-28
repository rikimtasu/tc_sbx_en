package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type bannerKind int

const (
	bannerNone bannerKind = iota
	bannerInfo
	bannerSuccess
	bannerError
)

// PatcherApp holds all UI state for the MyGo native GUI.
type PatcherApp struct {
	win *mygo.Window

	gameDirInput    string
	sourceDirInput  string
	winePrefixInput string

	game          GameStatus
	source        PatchSourceStatus
	wine          WinePrefixInfo
	configureWine bool
	verifyHashes  bool

	busy        bool
	progress    float64
	progressMsg string

	bannerKind bannerKind
	bannerText string

	copiedLabel string
	copiedUntil time.Time

	showSourcePicker bool
	scroll           ui.ScrollState

	// Injectable hooks for native OS services (overridden in unit tests).
	pickDir  func(title, defaultPath string) (string, error)
	copyText func(text string)
	dispatch func(fn func())
	runAsync func(fn func())
}

// NewPatcherApp initializes state with auto-detected game and patch folders.
func NewPatcherApp(initialGameDir, initialSourceDir string) *PatcherApp {
	app := &PatcherApp{
		verifyHashes: true,
	}

	if strings.TrimSpace(initialSourceDir) != "" {
		app.sourceDirInput = initialSourceDir
	} else {
		app.sourceDirInput = FindDefaultPatchSource()
	}
	app.refreshSource()

	app.gameDirInput = DetectGameDir(initialGameDir)
	app.refreshGame()

	app.pickDir = func(title, defaultPath string) (string, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      app.win,
			Title:       title,
			DefaultPath: defaultPath,
			Directory:   true,
		})
		if err != nil || len(paths) == 0 {
			return "", err
		}
		return paths[0], nil
	}
	app.copyText = func(text string) {
		mygo.Clipboard.WriteText(text)
	}
	app.dispatch = func(fn func()) {
		if app.win != nil {
			app.win.Update(fn)
		} else {
			fn()
		}
	}
	app.runAsync = func(fn func()) {
		go fn()
	}

	return app
}

func (a *PatcherApp) refreshSource() {
	a.source = InspectPatchSource(a.sourceDirInput)
	if !a.source.Ready {
		a.showSourcePicker = true
	}
}

func (a *PatcherApp) refreshGame() {
	a.game = InspectGameDir(a.gameDirInput)
	if a.game.Wine.Detected {
		a.wine = a.game.Wine
		a.winePrefixInput = a.game.Wine.PrefixDir
		if !a.wine.HasNativeWinmm {
			a.configureWine = true
		}
	} else if strings.TrimSpace(a.winePrefixInput) != "" {
		a.wine = InspectWinePrefix(a.winePrefixInput)
	} else {
		a.wine = WinePrefixInfo{}
	}
}

func (a *PatcherApp) refreshWinePrefix() {
	a.wine = InspectWinePrefix(a.winePrefixInput)
	if a.wine.Detected && !a.wine.HasNativeWinmm {
		a.configureWine = true
	}
}

func (a *PatcherApp) setGameDir(path string) {
	norm := NormalizeGameDirPath(path)
	if norm == "" {
		return
	}
	a.gameDirInput = norm
	a.bannerKind = bannerNone
	a.bannerText = ""
	a.refreshGame()
}

func (a *PatcherApp) browseGameDir() {
	if a.busy || a.pickDir == nil {
		return
	}
	defaultPath := a.game.Dir
	a.runAsync(func() {
		picked, err := a.pickDir("Select Twinkle Crusaders SBXtream Folder", defaultPath)
		if err != nil || picked == "" {
			return
		}
		a.dispatch(func() {
			a.setGameDir(picked)
		})
	})
}

func (a *PatcherApp) browseSourceDir() {
	if a.busy || a.pickDir == nil {
		return
	}
	defaultPath := a.source.Dir
	a.runAsync(func() {
		picked, err := a.pickDir("Select Patch Files Folder (extendSBX_EN.dat & winmm.dll)", defaultPath)
		if err != nil || picked == "" {
			return
		}
		a.dispatch(func() {
			a.sourceDirInput = picked
			a.refreshSource()
			if a.source.Ready {
				a.showSourcePicker = false
			}
		})
	})
}

func (a *PatcherApp) browseWinePrefix() {
	if a.busy || a.pickDir == nil {
		return
	}
	defaultPath := a.wine.PrefixDir
	if defaultPath == "" {
		defaultPath = a.game.Dir
	}
	a.runAsync(func() {
		picked, err := a.pickDir("Select Wine / Proton Prefix Folder (containing user.reg or pfx/)", defaultPath)
		if err != nil || picked == "" {
			return
		}
		a.dispatch(func() {
			a.winePrefixInput = picked
			a.refreshWinePrefix()
		})
	})
}

func (a *PatcherApp) startInstall() {
	if a.busy || !a.game.CanInstall() || !a.source.Ready {
		return
	}
	opts := PatchOptions{
		GameDir:       a.game.Dir,
		SourceDir:     a.source.Dir,
		VerifyHashes:  a.verifyHashes,
		ConfigureWine: a.configureWine && a.wine.Detected,
		WinePrefix:    a.wine.PrefixDir,
	}
	a.busy = true
	a.progress = 0
	a.progressMsg = "Preparing installation..."
	a.bannerKind = bannerNone
	a.bannerText = ""

	a.runAsync(func() {
		err := ApplyPatch(opts, func(ev ProgressEvent) {
			a.dispatch(func() {
				a.progress = ev.Fraction
				a.progressMsg = ev.Message
			})
		})
		a.dispatch(func() {
			a.busy = false
			a.refreshGame()
			if err != nil {
				a.bannerKind = bannerError
				a.bannerText = err.Error()
			} else {
				a.progress = 1
				msg := "English patch installed! Original .dat files remain untouched."
				if runtime.GOOS != "windows" && !a.wine.HasNativeWinmm {
					msg += " Remember to set WINEDLLOVERRIDES=\"winmm=n,b\" when launching via Wine/Proton."
				}
				a.bannerKind = bannerSuccess
				a.bannerText = msg
			}
		})
	})
}

func (a *PatcherApp) startUninstall() {
	if a.busy || !a.game.CanUninstall() {
		return
	}
	opts := UninstallOptions{GameDir: a.game.Dir}
	a.busy = true
	a.progress = 0
	a.progressMsg = "Uninstalling patch..."
	a.bannerKind = bannerNone
	a.bannerText = ""

	a.runAsync(func() {
		err := UninstallPatch(opts, func(ev ProgressEvent) {
			a.dispatch(func() {
				a.progress = ev.Fraction
				a.progressMsg = ev.Message
			})
		})
		a.dispatch(func() {
			a.busy = false
			a.refreshGame()
			if err != nil {
				a.bannerKind = bannerError
				a.bannerText = err.Error()
			} else {
				a.progress = 1
				a.bannerKind = bannerSuccess
				a.bannerText = "English patch uninstalled and original game restored."
			}
		})
	})
}

func (a *PatcherApp) applyWineOverrideNow() {
	if a.busy || !a.wine.Detected {
		return
	}
	prefix := a.wine.PrefixDir
	a.busy = true
	a.progress = -1
	a.progressMsg = "Updating Wine/Proton user.reg..."
	a.bannerKind = bannerNone
	a.bannerText = ""

	a.runAsync(func() {
		err := ConfigureWineWinmmOverride(prefix)
		a.dispatch(func() {
			a.busy = false
			a.refreshWinePrefix()
			if err != nil {
				a.bannerKind = bannerError
				a.bannerText = err.Error()
			} else {
				a.bannerKind = bannerSuccess
				a.bannerText = fmt.Sprintf("Configured winmm=native,builtin in %s (backup saved as user.reg.sbx_orig).", filepath.Base(a.wine.UserRegPath))
			}
		})
	})
}

func (a *PatcherApp) copyLaunchSnippet(label, snippet string) {
	if a.copyText != nil {
		a.copyText(snippet)
	}
	a.copiedLabel = label
	a.copiedUntil = time.Now().Add(2 * time.Second)
}

func (a *PatcherApp) view(c *ui.Context) {
	theme := *c.Theme().WithAccent(ui.Hex("#4f6ef7"))
	theme.Radius = 8
	c.SetTheme(&theme)
	t := c.Theme()

	if a.copiedLabel != "" {
		if time.Now().After(a.copiedUntil) {
			a.copiedLabel = ""
		} else {
			c.After(250 * time.Millisecond)
		}
	}

	root := ui.Column(c).Fill().Background(t.Background)
	if dropped := root.DroppedFiles(); len(dropped) > 0 && !a.busy {
		a.setGameDir(dropped[0])
	}
	dragOver := root.FileDragOver()

	root.Children(func() {
		// Scrollable main content
		ui.Scroll(c).TrackScroll(&a.scroll).Grow(1).Padding(20).Gap(14).Children(func() {
			a.viewHeader(c, t)
			a.viewGameFolderCard(c, t, dragOver)
			a.viewPatchSourceCard(c, t)
			if NeedsWineGuidance(a.wine) {
				a.viewWineCard(c, t)
			}
		})

		// Fixed bottom action bar
		ui.Divider(c)
		a.viewFooter(c, t)
	})
}

func (a *PatcherApp) viewHeader(c *ui.Context, t *ui.Theme) {
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "Twinkle☆Crusaders SBXtream").FontSize(19).Bold()
			ui.Text(c, "Non-destructive English Translation Patcher (PC v1.19)").FontSize(12).TextColor(t.TextMuted)
		})
		ui.Badge(c, a.source.Manifest.PatchVersion()).Background(t.Accent).TextColor(t.AccentText)
		ui.Badge(c, prettyOSName()).Background(t.Surface).TextColor(t.TextMuted)
	})
}

func (a *PatcherApp) viewGameFolderCard(c *ui.Context, t *ui.Theme, dragOver bool) {
	borderColor := t.Border
	var borderWidth float32 = 1
	if dragOver {
		borderColor = t.Accent
		borderWidth = 2
	}

	ui.Column(c).
		Background(t.Surface).
		Border(borderWidth, borderColor).
		Radius(10).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Game Folder").FontSize(14).Bold().Grow(1)
				a.viewStatusBadge(c, t)
			})

			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				inp := ui.TextInput(c.Key("game_dir"), &a.gameDirInput).
					Grow(1).
					Placeholder("Path to SBXtream folder (or drag & drop folder here)").
					Disabled(a.busy)
				if inp.Changed() || inp.Submitted() {
					a.bannerKind = bannerNone
					a.bannerText = ""
					a.refreshGame()
				}
				if ui.Button(c.Key("browse_game"), "Browse…").Disabled(a.busy).Clicked() {
					a.browseGameDir()
				}
			})

			ui.Text(c, a.game.Summary).FontSize(12).TextColor(t.TextMuted).Wrap()

			if a.game.DirExists && a.game.ExePath != "" {
				var checks []string
				if a.game.PE.ValidPE && a.game.PE.IsV119 {
					checks = append(checks, "SBXtream.exe v1.19 ✓")
				} else if a.game.ExePath != "" {
					checks = append(checks, "SBXtream.exe (unverified version)")
				}
				if a.game.IniPath != "" {
					checks = append(checks, filepath.Base(a.game.IniPath)+" ✓")
				}
				if a.game.V119Path != "" {
					checks = append(checks, "extendSBX119.dat ✓")
				}
				if a.game.BackupPath != "" {
					checks = append(checks, "backup saved ✓")
				}
				ui.Text(c, strings.Join(checks, "  ·  ")).FontSize(11).TextColor(t.TextMuted).Wrap()
			}

			if a.game.Warning != "" {
				ui.Box(c).
					Background(ui.RGBA(245, 158, 11, 0.14)).
					Border(1, t.Warning).
					Radius(6).
					Padding(8, 10).
					Children(func() {
						ui.Text(c, a.game.Warning).FontSize(12).TextColor(t.Text).Wrap()
					})
			}

			if dragOver {
				ui.Text(c, "Drop folder to select your SBXtream installation").FontSize(12).Bold().TextColor(t.Accent)
			}
		})
}

func (a *PatcherApp) viewStatusBadge(c *ui.Context, t *ui.Theme) {
	label := a.game.State.String()
	bg := t.Background
	fg := t.TextMuted
	switch a.game.State {
	case StatePatched:
		bg = t.Success
		fg = ui.Hex("#ffffff")
	case StateNotPatched:
		bg = t.Accent
		fg = t.AccentText
	case StatePartial:
		bg = t.Warning
		fg = ui.Hex("#111827")
	case StateInvalid:
		bg = t.Danger
		fg = ui.Hex("#ffffff")
	}
	ui.Badge(c, label).Background(bg).TextColor(fg)
}

func (a *PatcherApp) viewPatchSourceCard(c *ui.Context, t *ui.Theme) {
	ui.Column(c).
		Background(t.Surface).
		Border(1, t.Border).
		Radius(10).
		Padding(14).
		Gap(8).
		Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Patch Files").FontSize(14).Bold().Grow(1)
				if a.source.Ready {
					ui.Badge(c, "Ready").Background(t.Success).TextColor(ui.Hex("#ffffff"))
				} else {
					ui.Badge(c, "Missing").Background(t.Danger).TextColor(ui.Hex("#ffffff"))
				}
				toggleLabel := "Change"
				if a.showSourcePicker {
					toggleLabel = "Hide"
				}
				if ui.Button(c.Key("toggle_source"), toggleLabel).Disabled(a.busy).Clicked() {
					a.showSourcePicker = !a.showSourcePicker
				}
			})

			if a.source.Ready {
				summary := fmt.Sprintf(
					"%s (%s)  +  %s (%s)",
					PatchArchiveName, formatBytes(a.source.DatSize),
					PatchDLLName, formatBytes(a.source.DLLSize),
				)
				if a.source.Manifest != nil {
					summary += "  ·  SHA-256 manifest ✓"
				}
				ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted).Wrap()
			} else {
				ui.Textf(c, "Could not find %s. Select the folder extracted from the patch archive.", strings.Join(a.source.MissingFiles, " and ")).
					FontSize(12).
					TextColor(t.Danger).
					Wrap()
			}

			if a.showSourcePicker {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					inp := ui.TextInput(c.Key("source_dir"), &a.sourceDirInput).
						Grow(1).
						Placeholder("Folder containing extendSBX_EN.dat and winmm.dll").
						Disabled(a.busy)
					if inp.Changed() || inp.Submitted() {
						a.refreshSource()
					}
					if ui.Button(c.Key("browse_source"), "Browse…").Disabled(a.busy).Clicked() {
						a.browseSourceDir()
					}
				})
				if a.source.Manifest != nil {
					ui.Checkbox(c.Key("verify_sha"), &a.verifyHashes, "Verify SHA-256 checksums before installing").Disabled(a.busy)
				}
			}
		})
}

func (a *PatcherApp) viewWineCard(c *ui.Context, t *ui.Theme) {
	ui.Column(c).
		Background(t.Surface).
		Border(1, t.Border).
		Radius(10).
		Padding(14).
		Gap(9).
		Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Wine / Proton Compatibility").FontSize(14).Bold().Grow(1)
				if a.wine.Detected && a.wine.HasNativeWinmm {
					ui.Badge(c, "winmm Override ✓").Background(t.Success).TextColor(ui.Hex("#ffffff"))
				} else if a.wine.Detected {
					ui.Badge(c, "Override Needed").Background(t.Warning).TextColor(ui.Hex("#111827"))
				} else {
					ui.Badge(c, "Launch Option").Background(t.Background).TextColor(t.TextMuted)
				}
			})

			ui.Text(c, "On Linux and macOS, Wine/Proton ignores local winmm.dll by default. Set a native DLL override so the proportional English font and word-wrap hooks load.").
				FontSize(12).
				TextColor(t.TextMuted).
				Wrap()

			// Option A: Steam / Proton launch option copy bar
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Box(c).
					Grow(1).
					Background(t.Background).
					Border(1, t.Border).
					Radius(6).
					Padding(6, 10).
					Children(func() {
						ui.Text(c, SteamLaunchOption).FontSize(12).Selectable().Wrap()
					})
				copyText := "Copy Steam Option"
				if a.copiedLabel == "steam" {
					copyText = "Copied ✓"
				}
				if ui.Button(c.Key("copy_steam"), copyText).Clicked() {
					a.copyLaunchSnippet("steam", SteamLaunchOption)
				}
			})

			// Option B: Direct Wine / Proton prefix user.reg override
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				inp := ui.TextInput(c.Key("wine_prefix"), &a.winePrefixInput).
					Grow(1).
					Placeholder("Optional: Wine/Proton prefix folder (contains user.reg or pfx/)").
					Disabled(a.busy)
				if inp.Changed() || inp.Submitted() {
					a.refreshWinePrefix()
				}
				if ui.Button(c.Key("browse_wine"), "Prefix…").Disabled(a.busy).Clicked() {
					a.browseWinePrefix()
				}
			})

			if a.wine.Detected {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Checkbox(c.Key("wine_auto"), &a.configureWine, "Write winmm=native,builtin to user.reg on Install").
						Disabled(a.busy).
						Grow(1)
					if !a.wine.HasNativeWinmm {
						if ui.Button(c.Key("apply_wine"), "Apply Now").Disabled(a.busy).Clicked() {
							a.applyWineOverrideNow()
						}
					}
				})
			}
		})
}

func (a *PatcherApp) viewFooter(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Padding(14, 20).Gap(10).Background(t.Surface).Children(func() {
		if a.busy {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, a.progressMsg).FontSize(12).TextColor(t.TextMuted)
				ui.Progress(c, a.progress).Label(a.progressMsg)
			})
		} else if a.bannerKind != bannerNone && a.bannerText != "" {
			bg := t.Background
			border := t.Border
			switch a.bannerKind {
			case bannerSuccess:
				bg = ui.RGBA(34, 197, 94, 0.14)
				border = t.Success
			case bannerError:
				bg = ui.RGBA(239, 68, 68, 0.14)
				border = t.Danger
			}
			ui.Box(c).Background(bg).Border(1, border).Radius(6).Padding(8, 10).Children(func() {
				ui.Text(c, a.bannerText).FontSize(12).TextColor(t.Text).Wrap()
			})
		}

		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			if ui.Button(c.Key("uninstall"), "Uninstall Patch").
				Disabled(a.busy || !a.game.CanUninstall()).
				Clicked() {
				a.startUninstall()
			}

			ui.Spacer(c)

			installLabel := "Install Patch"
			if a.game.State == StatePatched {
				installLabel = "Reinstall Patch"
			} else if a.game.State == StatePartial {
				installLabel = "Repair Patch"
			}
			if ui.PrimaryButton(c.Key("install"), installLabel).
				Disabled(a.busy || !a.game.CanInstall() || !a.source.Ready).
				Clicked() {
				a.startInstall()
			}
		})
	})
}

func prettyOSName() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	default:
		return runtime.GOOS
	}
}
