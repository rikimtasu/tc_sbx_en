package main

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

type NetRole int

const (
	RoleHotseat NetRole = iota
	RoleHost
	RoleGuest
)

type NetMsg struct {
	Type        string       `json:"type"`
	Name        string       `json:"name,omitempty"`
	Text        string       `json:"text,omitempty"`
	Rules       *CustomRules `json:"rules,omitempty"`
	Roster      []int        `json:"roster,omitempty"`
	P1Roster    []int        `json:"p1_roster,omitempty"`
	P2Roster    []int        `json:"p2_roster,omitempty"`
	Ready       bool         `json:"ready,omitempty"`
	Seed        uint32       `json:"seed,omitempty"`
	UDPPort     int          `json:"udp_port,omitempty"`
	HostUDPPort int          `json:"host_udp_port,omitempty"`
	InputDelay  int          `json:"input_delay,omitempty"`
	PingTS      int64        `json:"ping_ts,omitempty"`
	Seq         uint32       `json:"seq,omitempty"`
	Side        int          `json:"side,omitempty"`
	Cmd         int          `json:"cmd,omitempty"`
	LeaderIdx   int          `json:"leader_idx,omitempty"`
	TargetIdx   int          `json:"target_idx,omitempty"`
	ExKey       uint32       `json:"ex_key,omitempty"`
	TriggerFrm  int          `json:"trigger_frame,omitempty"`
	StateHash   string       `json:"state_hash,omitempty"`
	Winner      int          `json:"winner,omitempty"`
	P1HP        int          `json:"p1_hp,omitempty"`
	P2HP        int          `json:"p2_hp,omitempty"`
}

// NetStats holds live GekkoNet UDP + Lobby latency and delay telemetry.
type NetStats struct {
	GekkoActive bool
	Connected   bool
	SyncCur     int
	SyncMax     int
	LastPingMs  int
	AvgPingMs   float64
	JitterMs    float64
	DelayFrames int
	FramesAhead float64
	Stalls      uint32
	KBSent      float64
	KBRecv      float64
	Desynced    bool
	LobbyPingMs int
}

type LogEntry struct {
	Time string
	Kind string // info, net, game, warn, err, chat
	Text string
}

// LobbySession coordinates peer-to-peer networking, custom rules, rosters,
// and the local GameIPC bridge to SBXtream.exe (winmm.dll).
type LobbySession struct {
	mu sync.Mutex

	role       NetRole
	playerName string
	peerName   string

	listener      net.Listener
	peerConn      net.Conn
	peerConnected bool
	listenAddr    string
	listenTCPPort int
	editionLabel  string

	rules       CustomRules
	localTeam   []int // In Hotseat: P1; in Host: P1; in Guest: P2
	hotseatP2   []int // In Hotseat: optional P2 custom team
	remoteTeam  []int // Opponent's committed team (hidden until match start in blind pick)
	localReady  bool
	remoteReady bool
	blindPick   bool

	inMatch     bool
	matchSeed   uint32
	desyncCount int
	winsP1      int
	winsP2      int
	draws       int

	// GekkoNet UDP P2P transport & live telemetry
	localUDPPort int
	peerUDPPort  int
	peerHostIP   string
	inputDelay   int
	netStats     NetStats

	// Pending match payload pushed automatically when SBXtream.exe connects (HELLO)
	pendingActive     bool
	pendingMode       int
	pendingSeed       uint32
	pendingRules      CustomRules
	pendingP1         []int
	pendingP2         []int
	pendingAutoLaunch bool
	pendingGekkoPort  int
	pendingGekkoPeer  string
	pendingGekkoDelay int
	pendingReplay     *ReplayFile

	// Local Replay recording
	autoRecordOnline bool
	autoRecordLocal  bool
	activeRecOnline  bool
	replaysDir       string
	activeRec        *ReplayFile
	lastSavedRep     string

	// Local BGM override & live now-playing status
	localBGMOverride bool
	localBGMKey      string
	nowPlayingBGM    string

	// State hash map by turn seq for desync detection
	localHashes  map[uint32]string
	remoteHashes map[uint32]string

	logs          []LogEntry
	ipc           *GameIPC
	discovery     *LanDiscovery
	onChange      func()
	onMatchLaunch func()
}

func NewLobbySession(ipcPort int, onChange func()) *LobbySession {
	return NewLobbySessionWithDiscovery(ipcPort, DefaultDiscoveryPort, onChange)
}

func NewLobbySessionWithDiscovery(ipcPort, discoveryPort int, onChange func()) *LobbySession {
	s := &LobbySession{
		role:         RoleHotseat,
		playerName:   "Player 1",
		editionLabel: "v1.19",
		rules:        DefaultStandardRules(),
		localTeam:    []int{1, 2, 3, 4, 28},   // Nanaka, Lolotte, Misa, Ria, Synn (cost 15)
		hotseatP2:    []int{15, 24, 17, 19, 25}, // Feena, Rin, Yui, Temari, Sakuyahime (cost 15)
		blindPick:    true,
		localUDPPort:     27850,
		inputDelay:       2,
		netStats:         NetStats{DelayFrames: 2},
		autoRecordOnline: true,
		autoRecordLocal:  false,
		replaysDir:       DefaultReplaysDir(),
		localHashes:  make(map[uint32]string),
		remoteHashes: make(map[uint32]string),
		onChange:     onChange,
	}
	s.ipc = NewGameIPC(ipcPort, s.handleGameEvent)
	s.ipc.Start()
	if discoveryPort > 0 {
		s.discovery = NewLanDiscovery(discoveryPort, s.notify)
		s.discovery.Start()
	}
	return s
}

func (s *LobbySession) SetEditionLabel(ed string) {
	s.mu.Lock()
	if ed == "" {
		ed = "v1.19"
	}
	s.editionLabel = ed
	s.refreshDiscoveryBeaconLocked()
	s.mu.Unlock()
}

func (s *LobbySession) SetOnMatchLaunch(fn func()) {
	s.mu.Lock()
	s.onMatchLaunch = fn
	s.mu.Unlock()
}

func isLocalMachineIP(ipStr string) bool {
	ipStr = strings.TrimSpace(ipStr)
	if ipStr == "" || ipStr == "localhost" || ipStr == "127.0.0.1" || ipStr == "::1" {
		return true
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP != nil && ipnet.IP.Equal(ip) {
			return true
		}
	}
	return false
}

func (s *LobbySession) DiscoveredRooms() []DiscoveredRoom {
	if s.discovery == nil {
		return nil
	}
	return s.discovery.Rooms()
}

func (s *LobbySession) SetReplaysDir(dir string) {
	s.mu.Lock()
	s.replaysDir = dir
	s.mu.Unlock()
}

func (s *LobbySession) SetAutoRecordOnline(enabled bool) {
	s.mu.Lock()
	s.autoRecordOnline = enabled
	s.mu.Unlock()
	s.notify()
}

func (s *LobbySession) SetAutoRecordLocal(enabled bool) {
	s.mu.Lock()
	s.autoRecordLocal = enabled
	s.mu.Unlock()
	s.notify()
}

func (s *LobbySession) SetLocalBGMOverride(enabled bool, key string) {
	s.mu.Lock()
	s.localBGMOverride = enabled
	s.localBGMKey = strings.TrimSpace(key)
	s.mu.Unlock()
	s.notify()
}

func (s *LobbySession) LocalBGMOverride() (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.localBGMOverride, s.localBGMKey
}

func (s *LobbySession) NowPlayingBGM() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nowPlayingBGM
}

func (s *LobbySession) PlayBGMLive(key string) error {
	k := strings.TrimSpace(key)
	if err := s.ipc.SendPlayBGM(k); err != nil {
		return err
	}
	s.mu.Lock()
	s.nowPlayingBGM = k
	s.addLogLocked("info", "Switched live in-game BGM to: %s", k)
	s.mu.Unlock()
	s.notify()
	return nil
}

func (s *LobbySession) applyLocalBGMOverrideLocked(r CustomRules) CustomRules {
	if s.localBGMOverride && isValidEngineBGMKey(s.localBGMKey) {
		r.BGMKey = s.localBGMKey
	}
	return r
}

func (s *LobbySession) startRecordingLocked(isOnline bool, modeLabel, p1Name, p2Name string, seed uint32, rules CustomRules, p1, p2 []int) {
	s.activeRecOnline = isOnline
	s.activeRec = &ReplayFile{
		Version:    ReplayFormatVersion,
		RecordedAt: time.Now().Format(time.RFC3339),
		Mode:       modeLabel,
		P1Name:     p1Name,
		P2Name:     p2Name,
		Seed:       seed,
		Rules:      rules,
		P1Roster:   append([]int(nil), p1...),
		P2Roster:   append([]int(nil), p2...),
		Winner:     -1,
	}
}

func (s *LobbySession) SaveCurrentReplay() (string, error) {
	s.mu.Lock()
	rec := s.activeRec
	dir := s.replaysDir
	if rec == nil || (len(rec.Turns) == 0 && len(rec.Rumbles) == 0) {
		s.mu.Unlock()
		return "", fmt.Errorf("no recorded turns to save yet")
	}
	cp := *rec
	cp.Turns = append([]ReplayTurn(nil), rec.Turns...)
	cp.Rumbles = append([]ReplayRumble(nil), rec.Rumbles...)
	cp.ExEvents = append([]ReplayEx(nil), rec.ExEvents...)
	s.mu.Unlock()

	path, err := SaveReplayFile(dir, &cp)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.lastSavedRep = path
	s.addLogLocked("info", "Saved replay (%d turns, %d rumbles, %d EX): %s", len(cp.Turns), len(cp.Rumbles), len(cp.ExEvents), path)
	s.mu.Unlock()
	s.notify()
	return path, nil
}

// PlayReplay arms SBXtream.exe in Replay Playback mode (mode=4) with the exact
// recorded seed, custom rules, rosters, and turn/rumble/EX timeline, then jumps
// straight into battle! Works both when SBXtream.exe is open and on fresh boot.
func (s *LobbySession) PlayReplay(rep *ReplayFile) error {
	if rep == nil {
		return fmt.Errorf("nil replay")
	}
	s.DisconnectPeer()
	s.mu.Lock()
	s.role = RoleHotseat
	s.inMatch = true
	s.activeRec = nil // do not re-record while watching a replay
	localRules := s.applyLocalBGMOverrideLocked(rep.Rules)
	s.setPendingLocked(PvpModeReplay, rep.Seed, localRules, rep.P1Roster, rep.P2Roster, true, 0, "", 0)
	s.pendingReplay = rep
	s.addLogLocked("info", "Launching Replay: %s vs %s (%d turns, seed=0x%08x)", rep.P1Name, rep.P2Name, len(rep.Turns), rep.Seed)
	s.mu.Unlock()
	s.notify()

	if err := s.ipc.SendReplayPayload(rep); err != nil {
		return nil // pendingReplay will auto-stream on HELLO!
	}
	_ = s.ipc.ArmMatch(localRules, PvpModeReplay, rep.Seed, rep.P1Roster, rep.P2Roster, true)
	return nil
}

func (s *LobbySession) JoinRoom(room DiscoveredRoom, playerName string) error {
	return s.Join(room.JoinAddr(), playerName)
}

func (s *LobbySession) refreshDiscoveryBeaconLocked() {
	if s.discovery == nil {
		return
	}
	if s.role == RoleHost && s.listener != nil && s.listenTCPPort > 0 {
		preset := s.rules.PresetName
		if preset == "" {
			preset = "Custom"
		}
		s.discovery.SetHosting(
			s.playerName,
			s.listenTCPPort,
			s.localUDPPort,
			preset,
			s.rules.SummaryLine(),
			s.editionLabel,
			s.inMatch || s.peerConnected,
		)
	} else {
		s.discovery.ClearHosting()
	}
}

func (s *LobbySession) SetLocalUDPPort(port int) {
	if port < 1024 || port > 65535 {
		return
	}
	s.mu.Lock()
	s.localUDPPort = port
	if s.peerConnected {
		_ = s.sendPeerLocked(NetMsg{Type: "HELLO", Name: s.playerName, UDPPort: s.localUDPPort})
	}
	s.mu.Unlock()
	s.notify()
}

func (s *LobbySession) SetInputDelay(frames int) {
	if frames < 0 {
		frames = 0
	}
	if frames > 15 {
		frames = 15
	}
	s.mu.Lock()
	s.inputDelay = frames
	s.netStats.DelayFrames = frames
	s.pendingGekkoDelay = frames
	s.mu.Unlock()
	if s.ipc != nil {
		_ = s.ipc.SendSetDelay(frames)
	}
	s.notify()
}

func (s *LobbySession) NetStatsSnapshot() NetStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.netStats
}

func (s *LobbySession) Close() {
	s.DisconnectPeer()
	if s.discovery != nil {
		s.discovery.Stop()
	}
	if s.ipc != nil {
		s.ipc.Stop()
	}
}

func (s *LobbySession) notify() {
	if s.onChange != nil {
		s.onChange()
	}
}

func (s *LobbySession) addLogLocked(kind, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	s.logs = append(s.logs, LogEntry{
		Time: time.Now().Format("15:04:05"),
		Kind: kind,
		Text: msg,
	})
	if len(s.logs) > 200 {
		s.logs = s.logs[len(s.logs)-200:]
	}
}

func (s *LobbySession) AddLog(kind, format string, args ...any) {
	s.mu.Lock()
	s.addLogLocked(kind, format, args...)
	s.mu.Unlock()
	s.notify()
}

func (s *LobbySession) DisconnectPeer() {
	s.mu.Lock()
	if s.listener != nil {
		_ = s.listener.Close()
		s.listener = nil
	}
	if s.peerConn != nil {
		_ = s.peerConn.Close()
		s.peerConn = nil
	}
	wasConnected := s.peerConnected
	s.peerConnected = false
	s.peerName = ""
	s.peerUDPPort = 0
	s.peerHostIP = ""
	s.listenTCPPort = 0
	s.remoteReady = false
	s.localReady = false
	s.remoteTeam = nil
	s.inMatch = false
	s.netStats = NetStats{DelayFrames: s.inputDelay}
	s.refreshDiscoveryBeaconLocked()
	if wasConnected {
		s.addLogLocked("warn", "Peer disconnected.")
	}
	s.mu.Unlock()
	if wasConnected && s.ipc != nil {
		_ = s.ipc.Abort()
	}
	s.notify()
}

func (s *LobbySession) sendPeerLocked(msg NetMsg) error {
	if s.peerConn == nil {
		return fmt.Errorf("no peer connected")
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = s.peerConn.Write(b)
	return err
}

// Host starts listening for a Guest peer on listenAddr (e.g. ":27850").
func (s *LobbySession) Host(listenAddr, playerName string) error {
	s.DisconnectPeer()
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}

	tcpPort := 27850
	if ta, ok := ln.Addr().(*net.TCPAddr); ok && ta.Port > 0 {
		tcpPort = ta.Port
	}

	s.mu.Lock()
	s.role = RoleHost
	if strings.TrimSpace(playerName) != "" {
		s.playerName = strings.TrimSpace(playerName)
	}
	s.listener = ln
	s.listenAddr = ln.Addr().String()
	s.listenTCPPort = tcpPort
	s.refreshDiscoveryBeaconLocked()
	s.addLogLocked("net", "Hosting PvP room on %s (auto-broadcasting to Radmin VPN / LAN...)", s.listenAddr)
	s.mu.Unlock()
	s.notify()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		s.attachPeerConn(conn)
	}()
	return nil
}

// Join connects as Guest to a Host peer at remoteAddr (e.g. "127.0.0.1:27850").
func (s *LobbySession) Join(remoteAddr, playerName string) error {
	s.DisconnectPeer()
	conn, err := net.DialTimeout("tcp", remoteAddr, 5*time.Second)
	if err != nil {
		return err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}

	s.mu.Lock()
	s.role = RoleGuest
	if strings.TrimSpace(playerName) != "" {
		s.playerName = strings.TrimSpace(playerName)
	}
	s.addLogLocked("net", "Connected to Host at %s", remoteAddr)
	s.mu.Unlock()

	s.attachPeerConn(conn)
	return nil
}

func (s *LobbySession) attachPeerConn(conn net.Conn) {
	remoteIP := "127.0.0.1"
	if conn != nil && conn.RemoteAddr() != nil {
		if h, _, err := net.SplitHostPort(conn.RemoteAddr().String()); err == nil && h != "" {
			if h == "::1" {
				h = "127.0.0.1"
			}
			remoteIP = h
		}
	}

	s.mu.Lock()
	s.peerConn = conn
	s.peerConnected = true
	s.peerHostIP = remoteIP
	s.localReady = false
	s.remoteReady = false
	rulesCopy := s.rules
	name := s.playerName
	role := s.role
	udpPort := s.localUDPPort
	_ = s.sendPeerLocked(NetMsg{Type: "HELLO", Name: name, UDPPort: udpPort})
	if role == RoleHost {
		_ = s.sendPeerLocked(NetMsg{Type: "RULES", Rules: &rulesCopy})
		s.refreshDiscoveryBeaconLocked()
	}
	s.mu.Unlock()
	s.notify()

	// Lobby TCP ping loop while connected (gives live RTT before battle starts)
	stopPing := make(chan struct{})
	go func(c net.Conn) {
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		sendPing := func() {
			s.mu.Lock()
			ok := s.peerConn == c && s.peerConnected
			if ok {
				_ = s.sendPeerLocked(NetMsg{Type: "PING", PingTS: time.Now().UnixMilli()})
			}
			s.mu.Unlock()
		}
		sendPing()
		for {
			select {
			case <-stopPing:
				return
			case <-ticker.C:
				sendPing()
			}
		}
	}(conn)

	go func() {
		defer close(stopPing)
		sc := bufio.NewScanner(conn)
		buf := make([]byte, 0, 64*1024)
		sc.Buffer(buf, 256*1024)
		for sc.Scan() {
			var msg NetMsg
			if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
				continue
			}
			s.handlePeerMsg(msg)
		}
		s.DisconnectPeer()
	}()
}

func (s *LobbySession) SendChat(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	s.mu.Lock()
	s.addLogLocked("chat", "%s: %s", s.playerName, text)
	_ = s.sendPeerLocked(NetMsg{Type: "CHAT", Name: s.playerName, Text: text})
	s.mu.Unlock()
	s.notify()
}

func (s *LobbySession) UpdateRules(r CustomRules) {
	s.mu.Lock()
	s.rules = r
	s.localReady = false
	s.remoteReady = false
	if s.role == RoleHost && s.peerConnected {
		cp := r
		_ = s.sendPeerLocked(NetMsg{Type: "RULES", Rules: &cp})
		s.addLogLocked("net", "Synced rules to Guest: %s", r.SummaryLine())
	}
	s.refreshDiscoveryBeaconLocked()
	s.mu.Unlock()
	s.notify()
}

// ToggleReady validates the local team, commits it to peer, and if Host+both ready starts the match!
func (s *LobbySession) ToggleReady() error {
	s.mu.Lock()
	if s.role == RoleHotseat {
		s.mu.Unlock()
		return s.ArmHotseat(true)
	}
	if !s.peerConnected {
		s.mu.Unlock()
		return fmt.Errorf("not connected to a peer yet")
	}

	nextReady := !s.localReady
	if nextReady {
		if _, err := s.rules.ValidateTeam(s.localTeam); err != nil {
			s.mu.Unlock()
			return err
		}
	}
	s.localReady = nextReady
	teamCopy := append([]int(nil), s.localTeam...)
	_ = s.sendPeerLocked(NetMsg{Type: "READY", Ready: nextReady, Roster: teamCopy})
	if nextReady {
		s.addLogLocked("net", "You are READY (%d characters locked).", len(teamCopy))
	} else {
		s.addLogLocked("net", "You unreadied.")
	}
	canStart := s.role == RoleHost && s.localReady && s.remoteReady
	s.mu.Unlock()
	s.notify()

	if canStart {
		return s.HostLaunchMatch()
	}
	return nil
}

func randomSeed32() uint32 {
	var b [4]byte
	_, _ = rand.Read(b[:])
	v := binary.LittleEndian.Uint32(b[:])
	if v == 0 {
		v = 0x1337C0DE
	}
	return v
}

// HostLaunchMatch negotiates seed & final rosters, sends START to Guest, and arms Host's winmm.dll.
func (s *LobbySession) HostLaunchMatch() error {
	s.mu.Lock()
	if s.role != RoleHost || !s.peerConnected {
		s.mu.Unlock()
		return fmt.Errorf("must be connected as Host")
	}
	if _, err := s.rules.ValidateTeam(s.localTeam); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("Host team invalid: %w", err)
	}
	if _, err := s.rules.ValidateTeam(s.remoteTeam); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("Guest team invalid: %w", err)
	}
	if !s.rules.AllowMirrors {
		set := map[int]bool{}
		for _, id := range s.localTeam {
			set[id] = true
		}
		for _, id := range s.remoteTeam {
			if set[id] {
				ch, _ := FindCharacterByID(id)
				s.mu.Unlock()
				return fmt.Errorf("mirror character %s disallowed by rules", ch.Name)
			}
		}
	}

	seed := randomSeed32()
	rulesCopy := s.rules
	p1 := append([]int(nil), s.localTeam...)
	p2 := append([]int(nil), s.remoteTeam...)
	localUDP := s.localUDPPort
	peerUDP := s.peerUDPPort
	if peerUDP < 1024 || peerUDP > 65535 {
		peerUDP = localUDP + 1
	}
	peerIP := s.peerHostIP
	if peerIP == "" {
		peerIP = "127.0.0.1"
	}
	remoteUDPAddr := fmt.Sprintf("%s:%d", peerIP, peerUDP)
	delay := s.inputDelay

	s.matchSeed = seed
	s.inMatch = true
	s.localHashes = make(map[uint32]string)
	s.remoteHashes = make(map[uint32]string)
	s.netStats = NetStats{GekkoActive: true, SyncMax: 5, DelayFrames: delay, LobbyPingMs: s.netStats.LobbyPingMs}
	localRules := s.applyLocalBGMOverrideLocked(rulesCopy)
	s.setPendingLocked(PvpModeNetHost, seed, localRules, p1, p2, true, localUDP, remoteUDPAddr, delay)
	s.pendingReplay = nil
	s.startRecordingLocked(true, "GekkoNet PvP", s.playerName, s.peerName, seed, rulesCopy, p1, p2)
	_ = s.sendPeerLocked(NetMsg{
		Type:        "START",
		Seed:        seed,
		Rules:       &rulesCopy,
		P1Roster:    p1,
		P2Roster:    p2,
		HostUDPPort: localUDP,
		InputDelay:  delay,
	})
	s.addLogLocked("net", "MATCH LAUNCHED via GekkoNet UDP (local :%d <-> %s, delay=%df, seed=0x%08x)", localUDP, remoteUDPAddr, delay, seed)
	onLaunch := s.onMatchLaunch
	s.mu.Unlock()
	s.notify()

	_ = s.ipc.SendGekkoConfig(localUDP, remoteUDPAddr, delay, 5000)
	if err := s.ipc.ArmMatch(localRules, PvpModeNetHost, seed, p1, p2, true); err != nil {
		// Game not launched yet; auto-launch SBXtream.exe so pendingActive arms & jumps into battle!
		if onLaunch != nil {
			go onLaunch()
		}
		return nil
	}
	return nil
}

func (s *LobbySession) setPendingLocked(mode int, seed uint32, rules CustomRules, p1, p2 []int, autoLaunch bool, gekkoPort int, gekkoPeer string, gekkoDelay int) {
	s.pendingActive = true
	s.pendingMode = mode
	s.pendingSeed = seed
	s.pendingRules = rules
	s.pendingP1 = append([]int(nil), p1...)
	s.pendingP2 = append([]int(nil), p2...)
	s.pendingAutoLaunch = autoLaunch
	s.pendingGekkoPort = gekkoPort
	s.pendingGekkoPeer = gekkoPeer
	s.pendingGekkoDelay = gekkoDelay
}

// ArmHotseat arms SBXtream.exe for Local 2P Hotseat + Custom Rules.
// If injectRosters is true, injects localTeam (P1) and hotseatP2 (P2) and jumps
// straight into battle (skipping Title, Character Select, and Stage Select!).
// Works both if SBXtream.exe is already open AND if launched right after!
func (s *LobbySession) ArmHotseat(injectRosters bool) error {
	s.mu.Lock()
	rulesCopy := s.rules
	var p1, p2 []int
	if injectRosters {
		if _, err := rulesCopy.ValidateTeam(s.localTeam); err != nil {
			s.mu.Unlock()
			return fmt.Errorf("P1 team: %w", err)
		}
		if _, err := rulesCopy.ValidateTeam(s.hotseatP2); err != nil {
			s.mu.Unlock()
			return fmt.Errorf("P2 team: %w", err)
		}
		p1 = append([]int(nil), s.localTeam...)
		p2 = append([]int(nil), s.hotseatP2...)
	}
	seed := randomSeed32()
	s.matchSeed = seed
	s.inMatch = true
	localRules := s.applyLocalBGMOverrideLocked(rulesCopy)
	s.setPendingLocked(PvpModeLocalHotseat, seed, localRules, p1, p2, injectRosters, 0, "", 0)
	s.pendingReplay = nil
	s.startRecordingLocked(false, "Hotseat 2P", s.playerName, "Player 2", seed, localRules, p1, p2)
	if injectRosters {
		s.addLogLocked("info", "LOCAL HOTSEAT 2P ARMED (%s) — jumping straight into battle!", localRules.SummaryLine())
	} else {
		s.addLogLocked("info", "LOCAL HOTSEAT 2P ARMED (%s) — pick teams in VS CPU.", localRules.SummaryLine())
	}
	s.mu.Unlock()
	s.notify()

	if err := s.ipc.ArmMatch(localRules, PvpModeLocalHotseat, seed, p1, p2, injectRosters); err != nil {
		// Keep pendingActive so Launch Game immediately arms & launches on HELLO!
		return nil
	}
	return nil
}

// ArmVsCPU boots straight into a VS CPU battle with the current Team Builder
// teams (localTeam = Player, hotseatP2 = CPU) and synchronized Custom Ruleset,
// leaving Side 1 under the game's built-in CPU AI!
func (s *LobbySession) ArmVsCPU(injectRosters bool) error {
	s.mu.Lock()
	rulesCopy := s.rules
	var p1, p2 []int
	if injectRosters {
		if _, err := rulesCopy.ValidateTeam(s.localTeam); err != nil {
			s.mu.Unlock()
			return fmt.Errorf("P1 team: %w", err)
		}
		if _, err := rulesCopy.ValidateTeam(s.hotseatP2); err != nil {
			s.mu.Unlock()
			return fmt.Errorf("CPU team: %w", err)
		}
		p1 = append([]int(nil), s.localTeam...)
		p2 = append([]int(nil), s.hotseatP2...)
	}
	seed := randomSeed32()
	s.matchSeed = seed
	s.inMatch = true
	localRules := s.applyLocalBGMOverrideLocked(rulesCopy)
	s.setPendingLocked(PvpModeVsCPU, seed, localRules, p1, p2, injectRosters, 0, "", 0)
	s.pendingReplay = nil
	s.activeRec = nil
	s.addLogLocked("info", "VS CPU ARMED (%s) — jumping straight into battle!", localRules.SummaryLine())
	s.mu.Unlock()
	s.notify()

	if err := s.ipc.ArmMatch(localRules, PvpModeVsCPU, seed, p1, p2, injectRosters); err != nil {
		return nil
	}
	return nil
}

func (s *LobbySession) Disarm() {
	s.mu.Lock()
	s.inMatch = false
	s.pendingActive = false
	s.localReady = false
	s.addLogLocked("info", "PvP mod disarmed (normal single-player VS CPU restored).")
	s.mu.Unlock()
	_ = s.ipc.Reset()
	s.notify()
}

func (s *LobbySession) handlePeerMsg(msg NetMsg) {
	switch msg.Type {
	case "HELLO":
		s.mu.Lock()
		s.peerName = msg.Name
		if s.peerName == "" {
			s.peerName = "Opponent"
		}
		if msg.UDPPort >= 1024 && msg.UDPPort <= 65535 {
			s.peerUDPPort = msg.UDPPort
		}
		// Prevent UDP port collision when running Host + Guest on the same PC
		if s.role == RoleGuest && isLocalMachineIP(s.peerHostIP) && s.peerUDPPort > 0 && s.localUDPPort == s.peerUDPPort {
			newPort := s.peerUDPPort + 1
			if newPort > 65535 {
				newPort = 27850
			}
			s.localUDPPort = newPort
			_ = s.sendPeerLocked(NetMsg{Type: "HELLO", Name: s.playerName, UDPPort: s.localUDPPort})
			s.addLogLocked("net", "Same-PC test detected: auto-switched Guest GekkoNet UDP port to :%d (Host is :%d).", s.localUDPPort, s.peerUDPPort)
		}
		s.addLogLocked("net", "Peer identified as %s (UDP :%d).", s.peerName, s.peerUDPPort)
		s.mu.Unlock()
		s.notify()

	case "PING":
		s.mu.Lock()
		_ = s.sendPeerLocked(NetMsg{Type: "PONG", PingTS: msg.PingTS})
		s.mu.Unlock()

	case "PONG":
		if msg.PingTS > 0 {
			rtt := int(time.Now().UnixMilli() - msg.PingTS)
			if rtt < 0 {
				rtt = 0
			}
			s.mu.Lock()
			s.netStats.LobbyPingMs = rtt
			if !s.netStats.GekkoActive {
				s.netStats.LastPingMs = rtt
			}
			s.mu.Unlock()
			s.notify()
		}

	case "CHAT":
		s.AddLog("chat", "%s: %s", msg.Name, msg.Text)

	case "RULES":
		if msg.Rules != nil {
			s.mu.Lock()
			s.rules = *msg.Rules
			s.localReady = false
			s.remoteReady = false
			s.addLogLocked("net", "Host updated rules: %s", s.rules.SummaryLine())
			s.mu.Unlock()
			s.notify()
		}

	case "READY":
		s.mu.Lock()
		s.remoteReady = msg.Ready
		s.remoteTeam = append([]int(nil), msg.Roster...)
		if msg.Ready {
			s.addLogLocked("net", "%s is READY (%d characters).", s.peerName, len(msg.Roster))
		} else {
			s.addLogLocked("net", "%s unreadied.", s.peerName)
		}
		canStart := s.role == RoleHost && s.localReady && s.remoteReady
		s.mu.Unlock()
		s.notify()
		if canStart {
			if err := s.HostLaunchMatch(); err != nil {
				s.AddLog("err", "Could not start match: %v", err)
			}
		}

	case "START":
		if msg.Rules == nil {
			return
		}
		s.mu.Lock()
		s.rules = *msg.Rules
		s.matchSeed = msg.Seed
		s.inMatch = true
		s.localHashes = make(map[uint32]string)
		s.remoteHashes = make(map[uint32]string)
		localUDP := s.localUDPPort
		hostUDP := msg.HostUDPPort
		if hostUDP < 1024 || hostUDP > 65535 {
			hostUDP = s.peerUDPPort
		}
		if hostUDP < 1024 || hostUDP > 65535 {
			hostUDP = 27850
		}
		peerIP := s.peerHostIP
		if peerIP == "" {
			peerIP = "127.0.0.1"
		}
		remoteUDPAddr := fmt.Sprintf("%s:%d", peerIP, hostUDP)
		delay := s.inputDelay
		s.netStats = NetStats{GekkoActive: true, SyncMax: 5, DelayFrames: delay, LobbyPingMs: s.netStats.LobbyPingMs}
		localRules := s.applyLocalBGMOverrideLocked(*msg.Rules)
		s.setPendingLocked(PvpModeNetGuest, msg.Seed, localRules, msg.P1Roster, msg.P2Roster, true, localUDP, remoteUDPAddr, delay)
		s.pendingReplay = nil
		s.startRecordingLocked(true, "GekkoNet PvP", s.peerName, s.playerName, msg.Seed, *msg.Rules, msg.P1Roster, msg.P2Roster)
		s.addLogLocked("net", "MATCH LAUNCHED via GekkoNet UDP (local :%d <-> %s, delay=%df, seed=0x%08x)", localUDP, remoteUDPAddr, delay, msg.Seed)
		onLaunch := s.onMatchLaunch
		s.mu.Unlock()
		s.notify()
		_ = s.ipc.SendGekkoConfig(localUDP, remoteUDPAddr, delay, 5000)
		if err := s.ipc.ArmMatch(localRules, PvpModeNetGuest, msg.Seed, msg.P1Roster, msg.P2Roster, true); err != nil {
			if onLaunch != nil {
				go onLaunch()
			}
		}

	case "TURN":
		s.recordRemoteHash(msg.Seq, msg.StateHash)
		s.AddLog("net", "← Remote Turn #%d: cmd=%d leader=%d target=%d", msg.Seq, msg.Cmd, msg.LeaderIdx, msg.TargetIdx)
		_ = s.ipc.SendNetTurn(msg.Seq, msg.Cmd, msg.LeaderIdx, msg.TargetIdx)

	case "RUMBLE":
		s.recordRemoteHash(0x80000000|msg.Seq, msg.StateHash)
		s.AddLog("net", "← Remote Rumble #%d: leader=%d (revealed)", msg.Seq, msg.LeaderIdx)
		_ = s.ipc.SendNetRumble(msg.Seq, msg.LeaderIdx)

	case "EX":
		s.AddLog("net", "← Remote EX #%d: key=0x%x frame=%d", msg.Seq, msg.ExKey, msg.TriggerFrm)
		_ = s.ipc.SendNetEx(msg.Seq, msg.ExKey, msg.TriggerFrm)
	}
}

func (s *LobbySession) recordLocalHash(seq uint32, hash string) {
	if hash == "" {
		return
	}
	s.mu.Lock()
	s.localHashes[seq] = hash
	if rem, ok := s.remoteHashes[seq]; ok && rem != hash {
		s.desyncCount++
		s.addLogLocked("err", "⚠ DESYNC at seq %d: local=%s remote=%s", seq&0x7FFFFFFF, hash, rem)
	}
	s.mu.Unlock()
}

func (s *LobbySession) recordRemoteHash(seq uint32, hash string) {
	if hash == "" {
		return
	}
	s.mu.Lock()
	s.remoteHashes[seq] = hash
	if loc, ok := s.localHashes[seq]; ok && loc != hash {
		s.desyncCount++
		s.addLogLocked("err", "⚠ DESYNC at seq %d: local=%s remote=%s", seq&0x7FFFFFFF, loc, hash)
	}
	s.mu.Unlock()
}

func (s *LobbySession) handleGameEvent(ev GameEvent) {
	switch ev.Type {
	case "HELLO":
		s.mu.Lock()
		s.addLogLocked("game", "Connected to SBXtream.exe (PID %s, IPC port %s).", argAt(ev.Args, 0), argAt(ev.Args, 1))
		hasPending := s.pendingActive
		mode := s.pendingMode
		seed := s.pendingSeed
		rules := s.pendingRules
		p1 := append([]int(nil), s.pendingP1...)
		p2 := append([]int(nil), s.pendingP2...)
		autoL := s.pendingAutoLaunch
		gkPort := s.pendingGekkoPort
		gkPeer := s.pendingGekkoPeer
		gkDelay := s.pendingGekkoDelay
		pendRep := s.pendingReplay
		s.mu.Unlock()
		s.notify()
		if hasPending {
			if pendRep != nil {
				_ = s.ipc.SendReplayPayload(pendRep)
			} else if gkPort >= 1024 && gkPeer != "" {
				_ = s.ipc.SendGekkoConfig(gkPort, gkPeer, gkDelay, 5000)
			}
			if err := s.ipc.ArmMatch(rules, mode, seed, p1, p2, autoL); err == nil && autoL {
				s.AddLog("game", "Auto-sent Team Builder rosters + rules + LAUNCH -> jumping straight into battle!")
			}
		}
	case "REC_TURN":
		if len(ev.Args) >= 5 {
			seq := parseU32(ev.Args[0])
			side, _ := strconv.Atoi(ev.Args[1])
			cmd, _ := strconv.Atoi(ev.Args[2])
			leader, _ := strconv.Atoi(ev.Args[3])
			target, _ := strconv.Atoi(ev.Args[4])
			s.mu.Lock()
			if s.activeRec != nil {
				s.activeRec.Turns = append(s.activeRec.Turns, ReplayTurn{
					Seq: seq, Side: side, Cmd: cmd, LeaderIdx: leader, TargetIdx: target,
				})
			}
			s.mu.Unlock()
		}
	case "REC_RUMBLE":
		if len(ev.Args) >= 3 {
			seq := parseU32(ev.Args[0])
			p1, _ := strconv.Atoi(ev.Args[1])
			p2, _ := strconv.Atoi(ev.Args[2])
			s.mu.Lock()
			if s.activeRec != nil {
				s.activeRec.Rumbles = append(s.activeRec.Rumbles, ReplayRumble{
					Seq: seq, P1Leader: p1, P2Leader: p2,
				})
			}
			s.mu.Unlock()
		}
	case "REC_EX":
		if len(ev.Args) >= 4 {
			seq := parseU32(ev.Args[0])
			side, _ := strconv.Atoi(ev.Args[1])
			key := parseU32(ev.Args[2])
			fr, _ := strconv.Atoi(ev.Args[3])
			s.mu.Lock()
			if s.activeRec != nil {
				s.activeRec.ExEvents = append(s.activeRec.ExEvents, ReplayEx{
					Seq: seq, Side: side, ExKey: key, TriggerFrame: fr,
				})
			}
			s.mu.Unlock()
		}
	case "NET_STATS":
		// NET_STATS <conn> <sync_cur> <sync_max> <ping_ms> <avg_x10> <jit_x10> <delay_f> <ahead_x10> <stalls> <tx_x10> <rx_x10> <desync>
		if len(ev.Args) >= 12 {
			connFlag, _ := strconv.Atoi(ev.Args[0])
			syncCur, _ := strconv.Atoi(ev.Args[1])
			syncMax, _ := strconv.Atoi(ev.Args[2])
			pingMs, _ := strconv.Atoi(ev.Args[3])
			avgX10, _ := strconv.Atoi(ev.Args[4])
			jitX10, _ := strconv.Atoi(ev.Args[5])
			delayF, _ := strconv.Atoi(ev.Args[6])
			aheadX10, _ := strconv.Atoi(ev.Args[7])
			stalls := parseU32(ev.Args[8])
			txX10, _ := strconv.Atoi(ev.Args[9])
			rxX10, _ := strconv.Atoi(ev.Args[10])
			desyncFlag, _ := strconv.Atoi(ev.Args[11])

			s.mu.Lock()
			wasDesync := s.netStats.Desynced
			s.netStats.GekkoActive = true
			s.netStats.Connected = connFlag != 0
			s.netStats.SyncCur = syncCur
			s.netStats.SyncMax = syncMax
			s.netStats.LastPingMs = pingMs
			s.netStats.AvgPingMs = float64(avgX10) / 10.0
			s.netStats.JitterMs = float64(jitX10) / 10.0
			s.netStats.DelayFrames = delayF
			s.inputDelay = delayF
			s.netStats.FramesAhead = float64(aheadX10) / 10.0
			s.netStats.Stalls = stalls
			s.netStats.KBSent = float64(txX10) / 10.0
			s.netStats.KBRecv = float64(rxX10) / 10.0
			s.netStats.Desynced = desyncFlag != 0
			if s.netStats.Desynced && !wasDesync {
				s.desyncCount++
				s.addLogLocked("err", "⚠ GekkoNet DESYNC detected by checksum verification!")
			}
			s.mu.Unlock()
			s.notify()
		}
	case "DISCONNECTED":
		s.AddLog("warn", "Disconnected from SBXtream.exe (waiting for game to launch...).")
	case "BATTLE_START":
		s.AddLog("game", "Battle started! mode=%s P1_HP=%s P2_HP=%s P1_EP=%s P2_EP=%s",
			argAt(ev.Args, 0), argAt(ev.Args, 1), argAt(ev.Args, 2), argAt(ev.Args, 3), argAt(ev.Args, 4))
	case "LOCAL_TURN":
		if len(ev.Args) >= 6 {
			seq := parseU32(ev.Args[0])
			side, _ := strconv.Atoi(ev.Args[1])
			cmd, _ := strconv.Atoi(ev.Args[2])
			leader, _ := strconv.Atoi(ev.Args[3])
			target, _ := strconv.Atoi(ev.Args[4])
			hash := ev.Args[5]
			s.recordLocalHash(seq, hash)
			s.mu.Lock()
			s.addLogLocked("game", "→ Local Turn #%d (side %d): cmd=%d leader=%d target=%d", seq, side, cmd, leader, target)
			_ = s.sendPeerLocked(NetMsg{
				Type: "TURN", Seq: seq, Side: side, Cmd: cmd, LeaderIdx: leader, TargetIdx: target, StateHash: hash,
			})
			s.mu.Unlock()
			s.notify()
		}
	case "WAIT_TURN":
		if len(ev.Args) >= 3 {
			seq := parseU32(ev.Args[0])
			hash := ev.Args[2]
			s.recordLocalHash(seq, hash)
			s.AddLog("game", "Waiting for opponent's Turn #%d...", seq)
		}
	case "LOCAL_RUMBLE":
		if len(ev.Args) >= 4 {
			seq := parseU32(ev.Args[0])
			side, _ := strconv.Atoi(ev.Args[1])
			leader, _ := strconv.Atoi(ev.Args[2])
			hash := ev.Args[3]
			s.recordLocalHash(0x80000000|seq, hash)
			s.mu.Lock()
			s.addLogLocked("game", "→ Secret Rumble #%d locked (leader=%d), waiting for opponent...", seq, leader)
			_ = s.sendPeerLocked(NetMsg{
				Type: "RUMBLE", Seq: seq, Side: side, LeaderIdx: leader, StateHash: hash,
			})
			s.mu.Unlock()
			s.notify()
		}
	case "LOCAL_EX":
		if len(ev.Args) >= 4 {
			seq := parseU32(ev.Args[0])
			side, _ := strconv.Atoi(ev.Args[1])
			key := parseU32(ev.Args[2])
			fr, _ := strconv.Atoi(ev.Args[3])
			s.mu.Lock()
			if key != 0 {
				s.addLogLocked("game", "→ Local EX #%d: key=0x%x frame=%d", seq, key, fr)
			}
			_ = s.sendPeerLocked(NetMsg{
				Type: "EX", Seq: seq, Side: side, ExKey: key, TriggerFrm: fr,
			})
			s.mu.Unlock()
			s.notify()
		}
	case "BGM_NOW":
		if len(ev.Args) >= 1 {
			k := ev.Args[0]
			s.mu.Lock()
			s.nowPlayingBGM = k
			s.addLogLocked("game", "In-game BGM changed to: %s", k)
			s.mu.Unlock()
			s.notify()
		}
	case "REMATCH_REQ":
		s.mu.Lock()
		canAutoReady := (s.role == RoleHost || s.role == RoleGuest) && s.peerConnected && !s.localReady
		s.addLogLocked("game", "In-game Quick Rematch requested.")
		s.mu.Unlock()
		if canAutoReady {
			if err := s.ToggleReady(); err != nil {
				s.AddLog("err", "Rematch ready failed: %v", err)
			}
		} else {
			s.notify()
		}
	case "REMATCH_LOCAL":
		s.AddLog("game", "In-game Quick Rematch started!")
	case "EXIT_GAME":
		s.AddLog("game", "Exited SBXtream.exe from post-match menu.")
	case "BATTLE_END":
		if len(ev.Args) >= 3 {
			w, _ := strconv.Atoi(ev.Args[0])
			p1hp, _ := strconv.Atoi(ev.Args[1])
			p2hp, _ := strconv.Atoi(ev.Args[2])
			var toSave *ReplayFile
			var repDir string
			s.mu.Lock()
			s.inMatch = false
			s.localReady = false
			s.remoteReady = false
			s.refreshDiscoveryBeaconLocked()
			switch w {
			case 0:
				s.winsP1++
				s.addLogLocked("game", "★ MATCH RESULT: Side 0 (Host / P1) WINS! (HP %s vs %s)", ev.Args[1], ev.Args[2])
			case 1:
				s.winsP2++
				s.addLogLocked("game", "★ MATCH RESULT: Side 1 (Guest / P2) WINS! (HP %s vs %s)", ev.Args[1], ev.Args[2])
			default:
				s.draws++
				s.addLogLocked("game", "★ MATCH RESULT: DRAW / TIME UP! (HP %s vs %s)", ev.Args[1], ev.Args[2])
			}
			shouldAutoSave := (s.activeRecOnline && s.autoRecordOnline) || (!s.activeRecOnline && s.autoRecordLocal)
			if shouldAutoSave && s.activeRec != nil {
				s.activeRec.Winner = w
				s.activeRec.P1FinalHP = p1hp
				s.activeRec.P2FinalHP = p2hp
				toSave = s.activeRec
				repDir = s.replaysDir
				s.activeRec = nil
			} else if s.activeRec != nil {
				// Keep final winner/HP in memory so user can still click "Save Current Match" manually
				s.activeRec.Winner = w
				s.activeRec.P1FinalHP = p1hp
				s.activeRec.P2FinalHP = p2hp
			}
			s.mu.Unlock()
			if toSave != nil {
				if p, err := SaveReplayFile(repDir, toSave); err == nil {
					s.mu.Lock()
					s.lastSavedRep = p
					s.addLogLocked("info", "Auto-saved local replay (%d turns, %d rumbles, %d EX): %s",
						len(toSave.Turns), len(toSave.Rumbles), len(toSave.ExEvents), p)
					s.mu.Unlock()
				}
			}
			s.notify()
		}
	}
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return "?"
}

func parseU32(s string) uint32 {
	v, _ := strconv.ParseUint(s, 10, 32)
	return uint32(v)
}
