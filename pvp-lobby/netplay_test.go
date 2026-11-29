package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeTestFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}

func TestRosterCP932HexAndRulesValidation(t *testing.T) {
	if len(AllCharacters) != 39 {
		t.Fatalf("expected 39 playable characters, got %d", len(AllCharacters))
	}
	rules := DefaultStandardRules()
	// Valid 5-char team totaling 15 cost
	cost, err := rules.ValidateTeam([]int{1, 2, 3, 4, 28})
	if err != nil {
		t.Fatalf("expected valid team, got error: %v", err)
	}
	if cost != 15 {
		t.Fatalf("expected cost 15, got %d", cost)
	}

	// Over cost cap (adding Bylous Berserk cost 8)
	if _, err := rules.ValidateTeam([]int{36, 56, 57}); err == nil {
		t.Fatalf("expected cost cap violation error")
	}

	// Ban enforcement
	rules.ToggleBan(1)
	if _, err := rules.ValidateTeam([]int{1, 2}); err == nil {
		t.Fatalf("expected banned character error")
	}

	// ARM & ROSTER wire format
	arm := rules.FormatArmCommand(PvpModeNetHost, 0x12345678)
	if !strings.HasPrefix(arm, "ARM 2 305419896 ") {
		t.Fatalf("unexpected ARM line: %s", arm)
	}
	ros := rules.FormatRosterCommand(0, []int{28, 1})
	if !strings.Contains(ros, "ROSTER 0 2 835683935f91ce90ed 83698369834a5f91ce90ed") {
		t.Fatalf("unexpected ROSTER line: %s", ros)
	}
}

// mockGameServer simulates SBXtream.exe's winmm.dll localhost IPC server.
type mockGameServer struct {
	ln       net.Listener
	port     int
	mu       sync.Mutex
	conn     net.Conn
	received []string
	gotCh    chan string
}

func startMockGameServer(t *testing.T) *mockGameServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m := &mockGameServer{
		ln:    ln,
		port:  ln.Addr().(*net.TCPAddr).Port,
		gotCh: make(chan string, 64),
	}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		m.mu.Lock()
		m.conn = conn
		m.mu.Unlock()
		_, _ = conn.Write([]byte(fmt.Sprintf("HELLO 1234 %d\n", m.port)))
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "PING" {
				_, _ = conn.Write([]byte("PONG 1234 20 0\n"))
				continue
			}
			m.mu.Lock()
			m.received = append(m.received, line)
			m.mu.Unlock()
			m.gotCh <- line
		}
	}()
	return m
}

func (m *mockGameServer) emit(line string) {
	m.mu.Lock()
	c := m.conn
	m.mu.Unlock()
	if c != nil {
		_, _ = c.Write([]byte(line + "\n"))
	}
}

func (m *mockGameServer) waitForPrefix(t *testing.T, prefix string) string {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case line := <-m.gotCh:
			if strings.HasPrefix(line, prefix) {
				return line
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %q on port %d", prefix, m.port)
		}
	}
}

func (m *mockGameServer) close() {
	_ = m.ln.Close()
	m.mu.Lock()
	if m.conn != nil {
		_ = m.conn.Close()
	}
	m.mu.Unlock()
}

func TestEndToEndTwoPeerLockstepAndCustomRules(t *testing.T) {
	gameHost := startMockGameServer(t)
	defer gameHost.close()
	gameGuest := startMockGameServer(t)
	defer gameGuest.close()

	host := NewLobbySession(gameHost.port, nil)
	defer host.Close()
	guest := NewLobbySession(gameGuest.port, nil)
	defer guest.Close()

	// Wait until both LobbySessions connect to their respective mock DLLs
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		hc, _, _, _ := host.ipc.Status()
		gc, _, _, _ := guest.ipc.Status()
		if hc && gc {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Host listens on ephemeral port, Guest joins
	if err := host.Host("127.0.0.1:0", "HostAlice"); err != nil {
		t.Fatal(err)
	}
	host.mu.Lock()
	addr := host.listenAddr
	host.mu.Unlock()

	if err := guest.Join(addr, "GuestBob"); err != nil {
		t.Fatal(err)
	}

	// Wait for peer handshake
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		host.mu.Lock()
		ok := host.peerConnected
		host.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Host updates custom rules (Turbo EX Blitz) -> synced to Guest
	turbo := RulePresets()[1]
	host.UpdateRules(turbo)
	time.Sleep(60 * time.Millisecond)

	guest.mu.Lock()
	guestStage := guest.rules.Stage
	guest.mu.Unlock()
	if guestStage != turbo.Stage {
		t.Fatalf("expected Guest rules stage %d, got %d", turbo.Stage, guestStage)
	}

	// Both players lock teams and ready -> Host auto-starts and arms BOTH DLLs with identical seed!
	if err := guest.ToggleReady(); err != nil {
		t.Fatal(err)
	}
	if err := host.ToggleReady(); err != nil {
		t.Fatal(err)
	}

	hostArm := gameHost.waitForPrefix(t, "ARM ")
	guestArm := gameGuest.waitForPrefix(t, "ARM ")
	hostLaunch := gameHost.waitForPrefix(t, "LAUNCH")
	guestLaunch := gameGuest.waitForPrefix(t, "LAUNCH")
	if hostLaunch != "LAUNCH" || guestLaunch != "LAUNCH" {
		t.Fatalf("expected immediate LAUNCH on both peers, got %q / %q", hostLaunch, guestLaunch)
	}
	hostFields := strings.Fields(hostArm)
	guestFields := strings.Fields(guestArm)
	if hostFields[1] != "2" || guestFields[1] != "3" {
		t.Fatalf("expected host mode=2 guest mode=3, got %s vs %s", hostArm, guestArm)
	}
	if hostFields[2] != guestFields[2] {
		t.Fatalf("RNG seed mismatch! host=%s guest=%s", hostFields[2], guestFields[2])
	}

	// 1. Lockstep Turn Exchange: Host emits LOCAL_TURN 0 -> Guest DLL receives NET_TURN 0
	gameHost.emit("LOCAL_TURN 0 0 1 2 1 deadbeef")
	gotTurn := gameGuest.waitForPrefix(t, "NET_TURN ")
	if gotTurn != "NET_TURN 0 1 2 1" {
		t.Fatalf("unexpected guest NET_TURN: %q", gotTurn)
	}

	// 2. Secret Simultaneous Rumble Exchange: both emit LOCAL_RUMBLE 0 -> both receive opponent's pick!
	gameHost.emit("LOCAL_RUMBLE 0 0 1 cafebabe")
	gameGuest.emit("LOCAL_RUMBLE 0 1 3 cafebabe")
	if got := gameGuest.waitForPrefix(t, "NET_RUMBLE "); got != "NET_RUMBLE 0 1" {
		t.Fatalf("unexpected guest NET_RUMBLE: %q", got)
	}
	if got := gameHost.waitForPrefix(t, "NET_RUMBLE "); got != "NET_RUMBLE 0 3" {
		t.Fatalf("unexpected host NET_RUMBLE: %q", got)
	}

	// 3. EX Timing Relay: Guest triggers EX on frame 17 -> Host DLL receives NET_EX 0 56 17
	gameGuest.emit("LOCAL_EX 0 1 56 17")
	if got := gameHost.waitForPrefix(t, "NET_EX "); got != "NET_EX 0 56 17" {
		t.Fatalf("unexpected host NET_EX: %q", got)
	}

	// 4. Desync detection check: Guest reports different hash on turn 1 -> desyncCount increments!
	gameHost.emit("WAIT_TURN 1 1 11111111")
	gameGuest.emit("LOCAL_TURN 1 1 2 0 0 22222222")
	_ = gameHost.waitForPrefix(t, "NET_TURN 1 ")
	time.Sleep(40 * time.Millisecond)
	host.mu.Lock()
	desyncs := host.desyncCount
	host.mu.Unlock()
	if desyncs != 1 {
		t.Fatalf("expected desync detector to flag 1 mismatch, got %d", desyncs)
	}
}

func TestAutoLaunchOnFreshGameBoot(t *testing.T) {
	// Arm Hotseat BEFORE the game even starts -> then start mock game server ->
	// verify ROSTER 0, ROSTER 1, ARM, and LAUNCH are pushed automatically on HELLO!
	game := startMockGameServer(t)
	defer game.close()

	sess := NewLobbySession(game.port, nil)
	defer sess.Close()
	if err := sess.ArmHotseat(true); err != nil {
		t.Fatal(err)
	}

	r0 := game.waitForPrefix(t, "ROSTER 0 ")
	r1 := game.waitForPrefix(t, "ROSTER 1 ")
	arm := game.waitForPrefix(t, "ARM 1 ")
	lnch := game.waitForPrefix(t, "LAUNCH")
	if r0 == "" || r1 == "" || arm == "" || lnch != "LAUNCH" {
		t.Fatalf("unexpected boot auto-launch sequence: %q | %q | %q | %q", r0, r1, arm, lnch)
	}
}

func TestGekkoNetConfigAndLivePingDelayStats(t *testing.T) {
	gameHost := startMockGameServer(t)
	defer gameHost.close()
	gameGuest := startMockGameServer(t)
	defer gameGuest.close()

	host := NewLobbySession(gameHost.port, nil)
	defer host.Close()
	guest := NewLobbySession(gameGuest.port, nil)
	defer guest.Close()

	host.SetLocalUDPPort(28850)
	guest.SetLocalUDPPort(28851)
	host.SetInputDelay(3)
	guest.SetInputDelay(4)

	if err := host.Host("127.0.0.1:0", "HostGekko"); err != nil {
		t.Fatal(err)
	}
	host.mu.Lock()
	addr := host.listenAddr
	host.mu.Unlock()
	if err := guest.Join(addr, "GuestGekko"); err != nil {
		t.Fatal(err)
	}

	// Wait for both IPCs + peer HELLO/UDP port exchange
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		hc, _, _, _ := host.ipc.Status()
		gc, _, _, _ := guest.ipc.Status()
		host.mu.Lock()
		hReady := host.peerConnected && host.peerUDPPort == 28851
		host.mu.Unlock()
		guest.mu.Lock()
		gReady := guest.peerConnected && guest.peerUDPPort == 28850
		guest.mu.Unlock()
		if hc && gc && hReady && gReady {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := guest.ToggleReady(); err != nil {
		t.Fatal(err)
	}
	if err := host.ToggleReady(); err != nil {
		t.Fatal(err)
	}

	// Verify GEKKO UDP endpoint + delay sent to both game DLLs
	hGekko := gameHost.waitForPrefix(t, "GEKKO ")
	gGekko := gameGuest.waitForPrefix(t, "GEKKO ")
	if hGekko != "GEKKO 28850 127.0.0.1:28851 3 5000" {
		t.Fatalf("unexpected host GEKKO cmd: %q", hGekko)
	}
	if gGekko != "GEKKO 28851 127.0.0.1:28850 4 5000" {
		t.Fatalf("unexpected guest GEKKO cmd: %q", gGekko)
	}

	// Verify live SET_DELAY adjustment
	host.SetInputDelay(5)
	if got := gameHost.waitForPrefix(t, "SET_DELAY "); got != "SET_DELAY 5" {
		t.Fatalf("unexpected SET_DELAY cmd: %q", got)
	}

	// Verify NET_STATS telemetry parsing from winmm.dll
	gameHost.emit("NET_STATS 1 5 5 24 253 14 5 2 3 18 19 0")
	time.Sleep(40 * time.Millisecond)
	st := host.NetStatsSnapshot()
	if !st.Connected || st.LastPingMs != 24 || st.DelayFrames != 5 || st.Stalls != 3 || st.JitterMs < 1.3 || st.JitterMs > 1.5 {
		t.Fatalf("unexpected parsed NetStats: %+v", st)
	}
}

func TestDetectAndInstallJP119AndEN119(t *testing.T) {
	jpDir := t.TempDir()
	jpExe := jpDir + `\SBXtream.exe`
	if err := writeTestFile(jpExe, []byte("MZ")); err != nil {
		t.Fatal(err)
	}
	ed, hasW, hasG := DetectGameInstall(jpExe)
	if ed != "JP 1.19 Original" || hasW || hasG {
		t.Fatalf("expected JP 1.19 Original without DLLs, got %q w=%v g=%v", ed, hasW, hasG)
	}
	if err := InstallPvPDLLs(jpExe); err != nil {
		t.Fatalf("InstallPvPDLLs failed for JP 1.19: %v", err)
	}
	ed, hasW, hasG = DetectGameInstall(jpExe)
	if ed != "JP 1.19 Original" || !hasW || !hasG {
		t.Fatalf("expected JP 1.19 Original with DLLs, got %q w=%v g=%v", ed, hasW, hasG)
	}

	if err := writeTestFile(jpDir+`\extendSBX_EN.dat`, []byte("EN")); err != nil {
		t.Fatal(err)
	}
	ed, _, _ = DetectGameInstall(jpExe)
	if ed != "EN 1.19 Patched" {
		t.Fatalf("expected EN 1.19 Patched once extendSBX_EN.dat exists, got %q", ed)
	}
}

func TestLanRoomDiscoveryAndOneClickJoin(t *testing.T) {
	discPort := 29849
	host := NewLobbySessionWithDiscovery(29911, discPort, nil)
	defer host.Close()
	guest := NewLobbySessionWithDiscovery(29912, discPort, nil)
	defer guest.Close()

	// Give listeners a brief moment to bind SO_REUSEADDR UDP socket
	time.Sleep(80 * time.Millisecond)

	host.SetEditionLabel("JP 1.19 Original")
	if err := host.Host("0.0.0.0:0", "RadminHost"); err != nil {
		t.Fatal(err)
	}

	// Guest should automatically discover Host's room with zero IP input!
	var found *DiscoveredRoom
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rooms := guest.DiscoveredRooms()
		for i := range rooms {
			if rooms[i].HostName == "RadminHost" {
				r := rooms[i]
				found = &r
				break
			}
		}
		if found != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if found == nil {
		t.Fatalf("guest did not auto-discover host room on UDP :%d", discPort)
	}
	if found.Edition != "JP 1.19 Original" || found.InMatch {
		t.Fatalf("unexpected discovered room metadata: %+v", *found)
	}

	// Host must NOT see its own room in its room browser
	for _, r := range host.DiscoveredRooms() {
		if r.HostName == "RadminHost" {
			t.Fatalf("host should not list its own room: %+v", r)
		}
	}

	// One-click JoinRoom without ever typing an IP
	if err := guest.JoinRoom(*found, "RadminGuest"); err != nil {
		t.Fatalf("JoinRoom failed: %v", err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		host.mu.Lock()
		hOk := host.peerConnected && host.peerName == "RadminGuest"
		host.mu.Unlock()
		guest.mu.Lock()
		gOk := guest.peerConnected && guest.peerName == "RadminHost"
		guest.mu.Unlock()
		if hOk && gOk {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	host.mu.Lock()
	if !host.peerConnected || host.peerName != "RadminGuest" {
		host.mu.Unlock()
		t.Fatalf("host did not receive guest connection after JoinRoom")
	}
	host.mu.Unlock()

	// Stopping Host sends closing beacon -> room disappears immediately on Guest
	host.DisconnectPeer()
	time.Sleep(150 * time.Millisecond)
	for _, r := range guest.DiscoveredRooms() {
		if r.HostName == "RadminHost" {
			t.Fatalf("expected closed room to vanish after DisconnectPeer, still saw %+v", r)
		}
	}
}

func TestLocalReplayRecordAndPlayback(t *testing.T) {
	game := startMockGameServer(t)
	defer game.close()

	repDir := t.TempDir()
	sess := NewLobbySessionWithDiscovery(game.port, 0, nil)
	defer sess.Close()
	sess.SetReplaysDir(repDir)

	// Wait for IPC connection
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if c, _, _, _ := sess.ipc.Status(); c {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := sess.ArmHotseat(true); err != nil {
		t.Fatal(err)
	}
	_ = game.waitForPrefix(t, "LAUNCH")

	// By default Local/Hotseat should NOT auto-save replays on BATTLE_END
	game.emit("REC_TURN 0 0 1 0 2")
	game.emit("REC_TURN 1 1 2 1 0")
	game.emit("REC_RUMBLE 0 2 3")
	game.emit("REC_EX 0 0 56 14")
	game.emit("BATTLE_END 0 4200 0 150 90")
	time.Sleep(150 * time.Millisecond)

	if reps := ListReplayFiles(repDir); len(reps) != 0 {
		t.Fatalf("expected 0 auto-saved replays by default for Local/Hotseat, got %d", len(reps))
	}

	// Manual SaveCurrentReplay must still work even with auto-record off!
	if _, err := sess.SaveCurrentReplay(); err != nil {
		t.Fatalf("manual SaveCurrentReplay failed: %v", err)
	}
	reps := ListReplayFiles(repDir)
	if len(reps) != 1 {
		t.Fatalf("expected 1 manually saved replay in %s, got %d", repDir, len(reps))
	}
	rep := reps[0]
	if rep.Winner != 0 || len(rep.Turns) != 2 || len(rep.Rumbles) != 1 || len(rep.ExEvents) != 1 {
		t.Fatalf("unexpected saved replay contents: %+v", rep)
	}
	if rep.Turns[0].TargetIdx != 2 || rep.Rumbles[0].P2Leader != 3 || rep.ExEvents[0].TriggerFrame != 14 {
		t.Fatalf("recorded events mismatch: turns=%+v rumbles=%+v ex=%+v", rep.Turns, rep.Rumbles, rep.ExEvents)
	}

	// When user explicitly enables SetAutoRecordLocal(true), Hotseat auto-saves on BATTLE_END
	sess.SetAutoRecordLocal(true)
	if err := sess.ArmHotseat(true); err != nil {
		t.Fatal(err)
	}
	_ = game.waitForPrefix(t, "LAUNCH")
	game.emit("REC_TURN 0 0 1 0 1")
	game.emit("BATTLE_END 1 0 3000 100 100")

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(ListReplayFiles(repDir)) == 2 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if got := len(ListReplayFiles(repDir)); got != 2 {
		t.Fatalf("expected 2 replays after enabling SetAutoRecordLocal(true), got %d", got)
	}

	// Now play the saved replay back and verify REP_* + ARM 4 + LAUNCH sequence!
	if err := sess.PlayReplay(rep); err != nil {
		t.Fatal(err)
	}
	if got := game.waitForPrefix(t, "REP_CLEAR"); got != "REP_CLEAR" {
		t.Fatalf("expected REP_CLEAR, got %q", got)
	}
	if got := game.waitForPrefix(t, "REP_TURN 0 "); got != "REP_TURN 0 1 0 2" {
		t.Fatalf("unexpected first REP_TURN: %q", got)
	}
	if got := game.waitForPrefix(t, "REP_TURN 1 "); got != "REP_TURN 1 2 1 0" {
		t.Fatalf("unexpected second REP_TURN: %q", got)
	}
	if got := game.waitForPrefix(t, "REP_RUMBLE "); got != "REP_RUMBLE 2 3" {
		t.Fatalf("unexpected REP_RUMBLE: %q", got)
	}
	if got := game.waitForPrefix(t, "REP_EX "); got != "REP_EX 0 56 14" {
		t.Fatalf("unexpected REP_EX: %q", got)
	}
	if got := game.waitForPrefix(t, "ARM 4 "); !strings.HasPrefix(got, fmt.Sprintf("ARM 4 %d ", rep.Seed)) {
		t.Fatalf("expected ARM 4 with exact seed %d, got %q", rep.Seed, got)
	}
	if got := game.waitForPrefix(t, "LAUNCH"); got != "LAUNCH" {
		t.Fatalf("expected LAUNCH for replay playback, got %q", got)
	}
}

func TestVsCpuShortcutAndConfigPersistence(t *testing.T) {
	game := startMockGameServer(t)
	defer game.close()

	sess := NewLobbySessionWithDiscovery(game.port, 0, nil)
	defer sess.Close()

	turbo := RulePresets()[1]
	turbo.CpuDifficulty = 3 // Very Hard
	sess.UpdateRules(turbo)

	if err := sess.ArmVsCPU(true); err != nil {
		t.Fatal(err)
	}
	_ = game.waitForPrefix(t, "ROSTER 0 ")
	_ = game.waitForPrefix(t, "ROSTER 1 ")
	arm := game.waitForPrefix(t, "ARM 5 ")
	lnch := game.waitForPrefix(t, "LAUNCH")
	if !strings.HasPrefix(arm, "ARM 5 ") || lnch != "LAUNCH" {
		t.Fatalf("expected ARM 5 + LAUNCH for VS CPU shortcut, got %q / %q", arm, lnch)
	}
	if !strings.HasSuffix(arm, " 3") {
		t.Fatalf("expected ARM 5 to carry CpuDifficulty=3 as final token, got %q", arm)
	}

	// Verify 0-Cost / Free Pick preset exists and allows unlimited-cost teams
	var zeroPreset *CustomRules
	for _, pr := range RulePresets() {
		if pr.MaxCost == 0 && pr.BalanceProfile == "vs" {
			cp := pr
			zeroPreset = &cp
			break
		}
	}
	if zeroPreset == nil {
		t.Fatalf("expected a VS Balanced 0-Cost preset in RulePresets()")
	}
	if _, err := zeroPreset.ValidateTeam([]int{36, 56, 57, 29, 15}); err != nil {
		t.Fatalf("expected 0-Cost preset to allow high-cost 5-char team, got error: %v", err)
	}

	// Config persistence round-trip + default auto-record flags + CpuDifficulty
	tmp := t.TempDir()
	cfgPath := tmp + `\pvp_config.json`
	cfg := DefaultLobbyConfig()
	if !cfg.AutoRecordOnline || cfg.AutoRecordLocal || cfg.Rules.CpuDifficulty != 1 {
		t.Fatalf("expected default AutoRecordOnline=true, AutoRecordLocal=false, CpuDifficulty=1; got %v / %v / %d", cfg.AutoRecordOnline, cfg.AutoRecordLocal, cfg.Rules.CpuDifficulty)
	}
	cfg.Language = "ja"
	cfg.Rules = turbo
	cfg.P1Team = []int{1, 2, 3}
	cfg.P2Team = []int{15, 24}
	if err := SaveLobbyConfig(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	loaded := LoadLobbyConfig(cfgPath)
	if loaded.Language != "ja" || loaded.Rules.PresetName != turbo.PresetName || loaded.Rules.CpuDifficulty != 3 || len(loaded.P1Team) != 3 || loaded.AutoRecordLocal {
		t.Fatalf("config round-trip mismatch: %+v", loaded)
	}

	// Batch shortcut generation
	batPath, err := CreateVsCpuShortcut(tmp)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(batPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "--vs-cpu") {
		t.Fatalf("expected --vs-cpu in %s, got: %s", batPath, string(b))
	}
}

func TestI18nLoadEditSaveAndReset(t *testing.T) {
	dir := t.TempDir()
	tr := NewI18n(dir, "ja")
	if tr.Lang() != "ja" {
		t.Fatalf("expected ja, got %q", tr.Lang())
	}
	origJA := tr.T("tab.lobby")
	if origJA == "" || origJA == "tab.lobby" || origJA == "1. Lobby & Rooms" {
		t.Fatalf("expected Japanese translation for tab.lobby, got %q", origJA)
	}
	tr.SetLang("zh")
	origZH := tr.T("tab.lobby")
	if origZH == "" || origZH == origJA || origZH == "1. Lobby & Rooms" {
		t.Fatalf("expected Chinese translation for tab.lobby, got %q", origZH)
	}

	// Edit a Japanese string, save, reload in a fresh I18n instance
	tr.SetLang("ja")
	tr.SetValue("tab.lobby", "カスタムロビー")
	if err := tr.SaveCurrent(); err != nil {
		t.Fatal(err)
	}

	tr2 := NewI18n(dir, "ja")
	if got := tr2.T("tab.lobby"); got != "カスタムロビー" {
		t.Fatalf("expected saved custom translation to persist, got %q", got)
	}

	// Reset restores built-in Japanese default
	if err := tr2.ResetCurrentToBuiltin(); err != nil {
		t.Fatal(err)
	}
	if got := tr2.T("tab.lobby"); got != origJA {
		t.Fatalf("expected reset to restore %q, got %q", origJA, got)
	}
}

func makeMinimalPCMWAV() []byte {
	// 44-byte RIFF/WAVE 16-bit stereo 44.1kHz PCM with 4 bytes of silence
	buf := make([]byte, 48)
	copy(buf[0:4], "RIFF")
	buf[4] = 40 // file size - 8
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	buf[16] = 16 // PCM chunk size
	buf[20] = 1  // wFormatTag = PCM
	buf[22] = 2  // channels = 2
	// sample rate = 44100 (0x0000AC44)
	buf[24] = 0x44
	buf[25] = 0xAC
	// byte rate = 176400 (0x0002B110)
	buf[28] = 0x10
	buf[29] = 0xB1
	buf[30] = 0x02
	buf[32] = 4  // block align
	buf[34] = 16 // bits per sample
	copy(buf[36:40], "data")
	buf[40] = 4
	return buf
}

func TestBGMSelectionCustomImportAndLiveSwitch(t *testing.T) {
	tmp := t.TempDir()
	fakeExe := filepath.Join(tmp, "SBXtream.exe")
	if err := os.WriteFile(fakeExe, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Import a valid OGG file + a valid PCM WAV file (including Unicode title)
	srcOgg := filepath.Join(tmp, "My Epic Boss Theme!.ogg")
	if err := os.WriteFile(srcOgg, []byte("OggS\x00\x02dummyoggpayload"), 0o644); err != nil {
		t.Fatal(err)
	}
	srcWav := filepath.Join(tmp, "ボス戦テーマ.wav")
	if err := os.WriteFile(srcWav, makeMinimalPCMWAV(), 0o644); err != nil {
		t.Fatal(err)
	}

	trOgg, err := ImportCustomBGM(fakeExe, srcOgg, "My Epic Boss Theme!")
	if err != nil {
		t.Fatalf("ImportCustomBGM(.ogg) failed: %v", err)
	}
	if !strings.HasPrefix(trOgg.Key, "c_") || len(trOgg.Key) > MaxBGMKeyLen || trOgg.Format != "ogg" {
		t.Fatalf("unexpected imported OGG track: %+v", trOgg)
	}
	if _, err := os.Stat(filepath.Join(tmp, "bgm", trOgg.Key+".ogg")); err != nil {
		t.Fatalf("expected non-destructive bgm/<key>.ogg on disk: %v", err)
	}

	trWav, err := ImportCustomBGM(fakeExe, srcWav, "ボス戦テーマ")
	if err != nil {
		t.Fatalf("ImportCustomBGM(.wav) failed: %v", err)
	}
	if !strings.HasPrefix(trWav.Key, "c_") || len(trWav.Key) > MaxBGMKeyLen || trWav.Format != "wav" || trWav.Name != "ボス戦テーマ" {
		t.Fatalf("unexpected imported WAV track: %+v", trWav)
	}

	// 2. Listing preserves Unicode titles and finds both files
	listed := ListCustomBGMs(fakeExe)
	if len(listed) != 2 {
		t.Fatalf("expected 2 custom BGMs, got %d: %+v", len(listed), listed)
	}
	if got := ResolveBGMDisplayName(0, trWav.Key, listed); got != "[Custom] ボス戦テーマ" {
		t.Fatalf("unexpected display name: %q", got)
	}

	// 3. IPC BGM_KEY during ArmVsCPU + live PLAY_BGM + BGM_NOW callback
	mock := startMockGameServer(t)
	defer mock.close()

	sess := NewLobbySessionWithDiscovery(mock.port, 0, nil)
	defer sess.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ok, _, _, _ := sess.ipc.Status(); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	rules := DefaultStandardRules()
	rules.BGMKey = trOgg.Key
	sess.UpdateRules(rules)
	if err := sess.ArmVsCPU(true); err != nil {
		t.Fatalf("ArmVsCPU failed: %v", err)
	}
	mock.waitForPrefix(t, "BGM_KEY "+trOgg.Key)
	mock.waitForPrefix(t, "LAUNCH")

	if err := sess.PlayBGMLive(trWav.Key); err != nil {
		t.Fatalf("PlayBGMLive failed: %v", err)
	}
	mock.waitForPrefix(t, "PLAY_BGM "+trWav.Key)
	mock.emit("BGM_NOW BGM_P018")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sess.NowPlayingBGM() == "BGM_P018" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if sess.NowPlayingBGM() != "BGM_P018" {
		t.Fatalf("expected NowPlayingBGM=BGM_P018, got %q", sess.NowPlayingBGM())
	}

	// 4. Delete custom track cleans up bgm/ cleanly
	if err := DeleteCustomBGM(fakeExe, trOgg.Key); err != nil {
		t.Fatalf("DeleteCustomBGM failed: %v", err)
	}
	listedAfter := ListCustomBGMs(fakeExe)
	if len(listedAfter) != 1 || listedAfter[0].Key != trWav.Key {
		t.Fatalf("expected only WAV track remaining after delete, got %+v", listedAfter)
	}
}
