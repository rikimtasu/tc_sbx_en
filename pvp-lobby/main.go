package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func detectDefaultGameExe() string {
	candidates := []string{
		`D:\Video_Game\Visual Novel\Lillian\PSS\SBXtream\SBXtream.exe`,
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append([]string{
			filepath.Join(dir, "SBXtream.exe"),
			filepath.Join(filepath.Dir(dir), "SBXtream.exe"),
		}, candidates...)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append([]string{filepath.Join(wd, "SBXtream.exe")}, candidates...)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// DetectGameInstall inspects the folder of exePath and reports the edition
// ("EN 1.19", "JP 1.19 Original", or "Not found") plus whether winmm.dll and
// GekkoNet.dll are present.
func DetectGameInstall(exePath string) (edition string, hasWinmm bool, hasGekko bool) {
	if exePath == "" {
		return "Not found", false, false
	}
	if st, err := os.Stat(exePath); err != nil || st.IsDir() {
		return "Not found", false, false
	}
	dir := filepath.Dir(exePath)
	_, errEN := os.Stat(filepath.Join(dir, "extendSBX_EN.dat"))
	_, errW := os.Stat(filepath.Join(dir, "winmm.dll"))
	_, errG := os.Stat(filepath.Join(dir, "GekkoNet.dll"))
	if errEN == nil {
		edition = "EN 1.19 Patched"
	} else {
		edition = "JP 1.19 Original"
	}
	return edition, errW == nil, errG == nil
}

// InstallPvPDLLs copies winmm.dll and GekkoNet.dll into the target SBXtream.exe
// directory (works for both Japanese Original 1.19 and English-patched 1.19).
func InstallPvPDLLs(exePath string) error {
	if exePath == "" {
		return fmt.Errorf("SBXtream.exe path is empty")
	}
	if st, err := os.Stat(exePath); err != nil || st.IsDir() {
		return fmt.Errorf("cannot find %s", exePath)
	}
	dstDir := filepath.Dir(exePath)

	var searchDirs []string
	if selfExe, err := os.Executable(); err == nil {
		sd := filepath.Dir(selfExe)
		searchDirs = append(searchDirs, sd, filepath.Join(sd, "..", "patch-src", "build"), filepath.Join(sd, "patch-src", "build"))
	}
	if wd, err := os.Getwd(); err == nil {
		searchDirs = append(searchDirs, wd, filepath.Join(wd, "..", "patch-src", "build"), filepath.Join(wd, "patch-src", "build"))
	}

	copyOne := func(name string) error {
		dst := filepath.Join(dstDir, name)
		for _, sd := range searchDirs {
			src := filepath.Join(sd, name)
			if absSrc, err1 := filepath.Abs(src); err1 == nil {
				if absDst, err2 := filepath.Abs(dst); err2 == nil && absSrc == absDst {
					return nil // already in place
				}
			}
			data, err := os.ReadFile(src)
			if err == nil {
				return os.WriteFile(dst, data, 0o644)
			}
		}
		return fmt.Errorf("could not locate %s next to SBX_PvP_Lobby.exe or patch-src/build", name)
	}

	if err := copyOne("winmm.dll"); err != nil {
		return err
	}
	if err := copyOne("GekkoNet.dll"); err != nil {
		return err
	}
	return nil
}

// LaunchGameInstance spawns SBXtream.exe with SBX_PVP_PORT, optional SBX_PVP_MULTI=1,
// and optional SBX_PVP_ONLY=1 (skips EN text engine patch for JP Original 1.19).
func LaunchGameInstance(exePath string, ipcPort int, allowMulti bool, pvpOnly bool) error {
	if exePath == "" {
		return fmt.Errorf("SBXtream.exe path is empty")
	}
	if _, err := os.Stat(exePath); err != nil {
		return fmt.Errorf("cannot find %s: %w", exePath, err)
	}
	cmd := exec.Command(exePath)
	cmd.Dir = filepath.Dir(exePath)
	env := append([]string(nil), os.Environ()...)
	env = append(env, fmt.Sprintf("SBX_PVP_PORT=%d", ipcPort))
	if allowMulti {
		env = append(env, "SBX_PVP_MULTI=1")
	}
	if pvpOnly {
		env = append(env, "SBX_PVP_ONLY=1")
	}
	cmd.Env = env
	return cmd.Start()
}

func main() {
	ipcPort := flag.Int("ipc-port", 27841, "Localhost IPC port for SBXtream.exe winmm.dll")
	gameExe := flag.String("game", "", "Path to SBXtream.exe")
	hostAddr := flag.String("host", "", "Immediately host a lobby on address (e.g. :27850)")
	joinAddr := flag.String("join", "", "Immediately join a Host lobby (e.g. 127.0.0.1:27850)")
	playerName := flag.String("name", "Player 1", "Display name in lobby")
	flag.Parse()

	exePath := *gameExe
	if exePath == "" {
		exePath = detectDefaultGameExe()
	}

	app := NewLobbyApp(*ipcPort, exePath, *playerName)
	defer app.session.Close()

	if *hostAddr != "" {
		app.hostPortInput = *hostAddr
		if err := app.session.Host(*hostAddr, *playerName); err != nil {
			app.setBanner(true, err.Error())
		}
	} else if *joinAddr != "" {
		app.joinAddrInput = *joinAddr
		if err := app.session.Join(*joinAddr, *playerName); err != nil {
			app.setBanner(true, err.Error())
		}
	}

	mygo.App.SetName("SBXtream PvP Lobby")
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Twinkle☆Crusaders SBXtream — PC Networked PvP & Custom Rules Lobby",
			Width:     920,
			Height:    680,
			MinWidth:  780,
			MinHeight: 560,
			Content:   ui.View(app.view),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
