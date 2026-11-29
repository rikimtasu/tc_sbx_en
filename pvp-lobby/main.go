package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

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

func runQuickVsCPU(cfg LobbyConfig, exeOverride string, portOverride int) error {
	exePath := cfg.GameExe
	if exeOverride != "" {
		exePath = exeOverride
	}
	if exePath == "" {
		exePath = detectDefaultGameExe()
	}
	port := cfg.IPCPort
	if portOverride > 0 {
		port = portOverride
	}

	_, hasW, hasG := DetectGameInstall(exePath)
	if !hasW || !hasG {
		_ = InstallPvPDLLs(exePath)
	}

	done := make(chan struct{}, 1)
	sess := NewLobbySessionWithDiscovery(port, 0, nil)
	defer sess.Close()
	sess.mu.Lock()
	sess.rules = cfg.Rules
	sess.localTeam = append([]int(nil), cfg.P1Team...)
	sess.hotseatP2 = append([]int(nil), cfg.P2Team...)
	sess.localBGMOverride = cfg.LocalBGMOverride
	sess.localBGMKey = cfg.LocalBGMKey
	sess.mu.Unlock()

	if err := sess.ArmVsCPU(true); err != nil {
		return err
	}

	// Give existing SBXtream.exe instance 700ms to accept IPC; otherwise launch it
	time.Sleep(700 * time.Millisecond)
	if connected, _, _, _ := sess.ipc.Status(); !connected {
		if err := LaunchGameInstance(exePath, port, cfg.AllowMultiInst, cfg.ForceJPText); err != nil {
			return err
		}
	}

	// Wait up to 20s for SBXtream.exe to connect and enter battle (or accept LAUNCH)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if connected, _, btlState, mode := sess.ipc.Status(); connected && (mode == PvpModeVsCPU || btlState != 0) {
			time.Sleep(300 * time.Millisecond)
			select {
			case done <- struct{}{}:
			default:
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

func main() {
	ipcPort := flag.Int("ipc-port", 0, "Localhost IPC port for SBXtream.exe winmm.dll")
	gameExe := flag.String("game", "", "Path to SBXtream.exe")
	hostAddr := flag.String("host", "", "Immediately host a lobby on address (e.g. :27850)")
	joinAddr := flag.String("join", "", "Immediately join a Host lobby (e.g. 127.0.0.1:27850)")
	playerName := flag.String("name", "", "Display name in lobby")
	vsCPU := flag.Bool("vs-cpu", false, "Boot SBXtream.exe straight into VS CPU with saved team & custom ruleset")
	flag.Parse()

	cfg := LoadLobbyConfig(DefaultConfigPath())
	if *ipcPort >= 1024 && *ipcPort <= 65535 {
		cfg.IPCPort = *ipcPort
	}
	if *gameExe != "" {
		cfg.GameExe = *gameExe
	}
	if cfg.GameExe == "" {
		cfg.GameExe = detectDefaultGameExe()
	}
	if *playerName != "" {
		cfg.PlayerName = *playerName
	}

	if *vsCPU {
		if err := runQuickVsCPU(cfg, *gameExe, *ipcPort); err != nil {
			log.Fatal(err)
		}
		return
	}

	// Reserve a unique local IPC/UDP slot automatically when opening multiple
	// Lobby windows on the same PC (zero CLI flags required!).
	var slotLock net.Listener
	isSecondary := false
	if *ipcPort == 0 {
		baseIPC := cfg.IPCPort
		baseUDP := cfg.UDPPort
		for offset := 0; offset < 8; offset++ {
			lockPort := baseIPC + 1000 + offset
			if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", lockPort)); err == nil {
				slotLock = ln
				if offset > 0 {
					isSecondary = true
					cfg.IPCPort = baseIPC + offset
					cfg.UDPPort = baseUDP + offset
					if cfg.PlayerName == "" || cfg.PlayerName == "Player 1" {
						cfg.PlayerName = fmt.Sprintf("Player %d", offset+1)
					}
				}
				break
			}
		}
	}
	if slotLock != nil {
		defer slotLock.Close()
	}

	app := NewLobbyAppFromConfig(cfg)
	app.isSecondary = isSecondary
	defer func() {
		app.saveConfig()
		app.session.Close()
	}()

	if *hostAddr != "" {
		app.hostPortInput = *hostAddr
		if err := app.session.Host(*hostAddr, app.playerNameIn); err != nil {
			app.setBanner(true, err.Error())
		}
	} else if *joinAddr != "" {
		app.joinAddrInput = *joinAddr
		if err := app.session.Join(*joinAddr, app.playerNameIn); err != nil {
			app.setBanner(true, err.Error())
		}
	}

	mygo.App.SetName("SBXtream PvP Lobby")
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     app.i18n.T("app.title"),
			Width:     1220,
			Height:    860,
			MinWidth:  980,
			MinHeight: 680,
			Content:   ui.View(app.view),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
