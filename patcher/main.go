package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	var (
		flagInstall       = flag.Bool("install", false, "Install the English patch headlessly (CLI mode)")
		flagUninstall     = flag.Bool("uninstall", false, "Uninstall the English patch headlessly (CLI mode)")
		flagStatus        = flag.Bool("status", false, "Inspect game directory status headlessly (CLI mode)")
		flagGameDir       = flag.String("game", "", "Path to SBXtream game folder")
		flagSourceDir     = flag.String("source", "", "Path to folder containing extendSBX_EN.dat and winmm.dll")
		flagWinePrefix    = flag.String("wine-prefix", "", "Optional Wine/Proton prefix folder for DLL override")
		flagConfigureWine = flag.Bool("configure-wine", false, "Write winmm=native,builtin to Wine/Proton user.reg during --install")
		flagNoVerify      = flag.Bool("no-verify", false, "Skip SHA-256 verification against patch_manifest.json")
		flagVersion       = flag.Bool("version", false, "Print patcher version and exit")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Twinkle☆Crusaders SBXtream — English Patcher (%s)\n\n", buildVersion)
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  %s [game_folder]                  Launch GUI (optionally pre-selecting game_folder)\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s --install --game <folder>      Install patch in CLI mode\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s --uninstall --game <folder>    Uninstall patch in CLI mode\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s --status --game <folder>       Inspect game folder in CLI mode\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *flagVersion {
		fmt.Printf("sbx-patcher %s (%s/%s)\n", buildVersion, runtime.GOOS, runtime.GOARCH)
		return
	}

	positionalGame := ""
	if flag.NArg() > 0 {
		positionalGame = flag.Arg(0)
	}
	gameDir := *flagGameDir
	if gameDir == "" {
		gameDir = positionalGame
	}

	if *flagInstall || *flagUninstall || *flagStatus {
		os.Exit(runCLI(*flagInstall, *flagUninstall, *flagStatus, gameDir, *flagSourceDir, *flagWinePrefix, *flagConfigureWine, !*flagNoVerify))
	}

	app := NewPatcherApp(gameDir, *flagSourceDir)
	if *flagWinePrefix != "" {
		app.winePrefixInput = *flagWinePrefix
		app.refreshWinePrefix()
	}

	height := 500
	if NeedsWineGuidance(app.wine) {
		height = 640
	}

	mygo.App.SetName("SBXtream English Patcher")
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     AppTitle,
			Width:     620,
			Height:    height,
			MinWidth:  520,
			MinHeight: 440,
			Content:   ui.View(app.view),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func runCLI(doInstall, doUninstall, doStatus bool, gameDir, sourceDir, winePrefix string, configureWine, verifyHashes bool) int {
	gameDir = DetectGameDir(gameDir)
	if gameDir == "" {
		fmt.Fprintln(os.Stderr, "Error: no game directory specified or detected (pass --game <path>).")
		return 1
	}

	if doStatus {
		st := InspectGameDir(gameDir)
		fmt.Printf("Game folder : %s\n", st.Dir)
		fmt.Printf("Status      : %s\n", st.State)
		fmt.Printf("Summary     : %s\n", st.Summary)
		if st.PE.ValidPE {
			fmt.Printf("SBXtream.exe: TimeDateStamp=0x%08X SizeOfImage=0x%X v1.19=%v\n", st.PE.TimeDateStamp, st.PE.SizeOfImage, st.PE.IsV119)
		}
		if st.Warning != "" {
			fmt.Printf("Warning     : %s\n", st.Warning)
		}
		if st.Wine.Detected {
			fmt.Printf("Wine prefix : %s (winmm override=%q native=%v)\n", st.Wine.PrefixDir, st.Wine.WinmmOverride, st.Wine.HasNativeWinmm)
		}
		return 0
	}

	if doUninstall {
		err := UninstallPatch(UninstallOptions{GameDir: gameDir}, func(ev ProgressEvent) {
			fmt.Println(ev.Message)
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return 1
		}
		return 0
	}

	if doInstall {
		if strings.TrimSpace(sourceDir) == "" {
			sourceDir = FindDefaultPatchSource()
		}
		prefix := winePrefix
		if prefix == "" {
			if detected := DetectWinePrefix(gameDir); detected.Detected {
				prefix = detected.PrefixDir
			}
		}

		lastMsg := ""
		err := ApplyPatch(PatchOptions{
			GameDir:       gameDir,
			SourceDir:     sourceDir,
			VerifyHashes:  verifyHashes,
			ConfigureWine: configureWine && prefix != "",
			WinePrefix:    prefix,
		}, func(ev ProgressEvent) {
			if ev.Message != lastMsg && !strings.Contains(ev.Message, " / ") {
				fmt.Println(ev.Message)
				lastMsg = ev.Message
			}
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return 1
		}
		if runtime.GOOS != "windows" && !configureWine {
			fmt.Printf("\nWine / Proton note: launch the game with:\n  %s\n", SteamLaunchOption)
		}
		return 0
	}

	return 0
}
