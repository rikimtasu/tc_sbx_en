package main

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GameEvent is a parsed event received from SBXtream.exe's winmm.dll IPC server.
type GameEvent struct {
	Type string // HELLO, PONG, ARMED, BATTLE_START, LOCAL_TURN, WAIT_TURN, LOCAL_RUMBLE, LOCAL_EX, BATTLE_END, DISCONNECTED
	Args []string
	Raw  string
}

// GameIPC manages the localhost TCP connection to SBXtream.exe (winmm.dll).
type GameIPC struct {
	mu          sync.Mutex
	port        int
	conn        net.Conn
	connected   bool
	pid         int
	battleState int
	pvpMode     int
	stopCh      chan struct{}
	onEvent     func(GameEvent)
}

func NewGameIPC(port int, onEvent func(GameEvent)) *GameIPC {
	return &GameIPC{
		port:    port,
		stopCh:  make(chan struct{}),
		onEvent: onEvent,
	}
}

func (g *GameIPC) Port() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.port
}

func (g *GameIPC) SetPort(port int) {
	g.mu.Lock()
	changed := g.port != port
	g.port = port
	if changed && g.conn != nil {
		_ = g.conn.Close()
		g.conn = nil
		g.connected = false
	}
	g.mu.Unlock()
}

func (g *GameIPC) Status() (connected bool, pid int, battleState int, pvpMode int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.connected, g.pid, g.battleState, g.pvpMode
}

func (g *GameIPC) Start() {
	go g.loop()
}

func (g *GameIPC) Stop() {
	select {
	case <-g.stopCh:
	default:
		close(g.stopCh)
	}
	g.mu.Lock()
	if g.conn != nil {
		_ = g.conn.Close()
		g.conn = nil
	}
	g.mu.Unlock()
}

func (g *GameIPC) Send(line string) error {
	g.mu.Lock()
	c := g.conn
	g.mu.Unlock()
	if c == nil {
		return fmt.Errorf("not connected to SBXtream.exe on 127.0.0.1:%d", g.Port())
	}
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	_, err := c.Write([]byte(line))
	return err
}

func (g *GameIPC) ArmMatch(rules CustomRules, mode int, seed uint32, p1Roster, p2Roster []int, autoLaunch bool) error {
	if err := g.Send(rules.FormatRosterCommand(0, p1Roster)); err != nil {
		return err
	}
	if err := g.Send(rules.FormatRosterCommand(1, p2Roster)); err != nil {
		return err
	}
	if err := g.Send(rules.FormatBGMKeyCommand()); err != nil {
		return err
	}
	if err := g.Send(rules.FormatArmCommand(mode, seed)); err != nil {
		return err
	}
	if autoLaunch && len(p1Roster) > 0 && len(p2Roster) > 0 {
		return g.Send("LAUNCH")
	}
	return nil
}

func (g *GameIPC) SendPlayBGM(key string) error {
	k := strings.TrimSpace(key)
	if k == "" || !isValidEngineBGMKey(k) {
		return fmt.Errorf("invalid BGM key %q", key)
	}
	return g.Send("PLAY_BGM " + k)
}

func (g *GameIPC) SendLaunch() error {
	return g.Send("LAUNCH")
}

func (g *GameIPC) Reset() error {
	return g.Send("RESET")
}

func (g *GameIPC) Abort() error {
	return g.Send("ABORT")
}

func (g *GameIPC) SendNetTurn(seq uint32, cmd, leaderIdx, targetIdx int) error {
	return g.Send(fmt.Sprintf("NET_TURN %d %d %d %d", seq, cmd, leaderIdx, targetIdx))
}

func (g *GameIPC) SendNetRumble(seq uint32, leaderIdx int) error {
	return g.Send(fmt.Sprintf("NET_RUMBLE %d %d", seq, leaderIdx))
}

func (g *GameIPC) SendNetEx(seq uint32, exKey uint32, triggerFrame int) error {
	return g.Send(fmt.Sprintf("NET_EX %d %d %d", seq, exKey, triggerFrame))
}

func (g *GameIPC) SendGekkoConfig(localUDPPort int, remoteAddr string, inputDelay int, disconnectMs int) error {
	if localUDPPort < 1024 || localUDPPort > 65535 || strings.TrimSpace(remoteAddr) == "" {
		return nil
	}
	if inputDelay < 0 {
		inputDelay = 0
	}
	if inputDelay > 15 {
		inputDelay = 15
	}
	if disconnectMs <= 0 {
		disconnectMs = 5000
	}
	return g.Send(fmt.Sprintf("GEKKO %d %s %d %d", localUDPPort, strings.TrimSpace(remoteAddr), inputDelay, disconnectMs))
}

func (g *GameIPC) SendSetDelay(frames int) error {
	if frames < 0 {
		frames = 0
	}
	if frames > 15 {
		frames = 15
	}
	return g.Send(fmt.Sprintf("SET_DELAY %d", frames))
}

func (g *GameIPC) SendReplayPayload(rep *ReplayFile) error {
	if rep == nil {
		return nil
	}
	if err := g.Send("REP_CLEAR"); err != nil {
		return err
	}
	for _, t := range rep.Turns {
		if err := g.Send(fmt.Sprintf("REP_TURN %d %d %d %d", t.Side, t.Cmd, t.LeaderIdx, t.TargetIdx)); err != nil {
			return err
		}
	}
	for _, r := range rep.Rumbles {
		if err := g.Send(fmt.Sprintf("REP_RUMBLE %d %d", r.P1Leader, r.P2Leader)); err != nil {
			return err
		}
	}
	for _, e := range rep.ExEvents {
		if err := g.Send(fmt.Sprintf("REP_EX %d %d %d", e.Side, e.ExKey, e.TriggerFrame)); err != nil {
			return err
		}
	}
	return nil
}

func (g *GameIPC) loop() {
	for {
		select {
		case <-g.stopCh:
			return
		default:
		}

		port := g.Port()
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		conn, err := net.DialTimeout("tcp", addr, 800*time.Millisecond)
		if err != nil {
			select {
			case <-g.stopCh:
				return
			case <-time.After(1 * time.Second):
				continue
			}
		}

		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}

		g.mu.Lock()
		g.conn = conn
		g.connected = true
		g.mu.Unlock()

		// Periodic PING goroutine while connected
		donePing := make(chan struct{})
		go func(c net.Conn) {
			ticker := time.NewTicker(1500 * time.Millisecond)
			defer ticker.Stop()
			_, _ = c.Write([]byte("PING\n"))
			for {
				select {
				case <-donePing:
					return
				case <-g.stopCh:
					return
				case <-ticker.C:
					_, _ = c.Write([]byte("PING\n"))
				}
			}
		}(conn)

		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			raw := strings.TrimSpace(sc.Text())
			if raw == "" {
				continue
			}
			fields := strings.Fields(raw)
			ev := GameEvent{Type: fields[0], Args: fields[1:], Raw: raw}
			g.updateFromEvent(ev)
			if g.onEvent != nil {
				g.onEvent(ev)
			}
		}

		close(donePing)
		_ = conn.Close()

		g.mu.Lock()
		if g.conn == conn {
			g.conn = nil
		}
		g.connected = false
		g.pid = 0
		g.mu.Unlock()

		if g.onEvent != nil {
			g.onEvent(GameEvent{Type: "DISCONNECTED"})
		}

		select {
		case <-g.stopCh:
			return
		case <-time.After(600 * time.Millisecond):
		}
	}
}

func (g *GameIPC) updateFromEvent(ev GameEvent) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch ev.Type {
	case "HELLO":
		if len(ev.Args) >= 1 {
			g.pid, _ = strconv.Atoi(ev.Args[0])
		}
	case "PONG":
		if len(ev.Args) >= 3 {
			g.pid, _ = strconv.Atoi(ev.Args[0])
			g.battleState, _ = strconv.Atoi(ev.Args[1])
			g.pvpMode, _ = strconv.Atoi(ev.Args[2])
		}
	case "ARMED":
		if len(ev.Args) >= 1 {
			g.pvpMode, _ = strconv.Atoi(ev.Args[0])
		}
	}
}
