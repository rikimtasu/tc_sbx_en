package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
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
