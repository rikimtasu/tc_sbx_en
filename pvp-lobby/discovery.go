package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"sync"
	"syscall"
	"time"
)

const DefaultDiscoveryPort = 27849

// RoomBeacon is broadcast over UDP on Radmin VPN, LAN, and loopback so Guests
// can join with one click without ever entering an IP address.
type RoomBeacon struct {
	Magic        string `json:"magic"`
	RoomID       string `json:"room_id"`
	HostName     string `json:"host_name"`
	TCPPort      int    `json:"tcp_port"`
	UDPPort      int    `json:"udp_port"`
	Preset       string `json:"preset"`
	RulesSummary string `json:"rules_summary"`
	Edition      string `json:"edition"`
	InMatch      bool   `json:"in_match"`
	Closing      bool   `json:"closing,omitempty"`
}

// DiscoveredRoom is an active PvP room detected on Radmin VPN, LAN, or local PC.
type DiscoveredRoom struct {
	RoomID       string
	HostName     string
	IP           string
	TCPPort      int
	UDPPort      int
	Preset       string
	RulesSummary string
	Edition      string
	InMatch      bool
	NetworkTag   string // "Radmin VPN", "LAN", or "Local PC"
	LastSeen     time.Time
}

func (r DiscoveredRoom) JoinAddr() string {
	return fmt.Sprintf("%s:%d", r.IP, r.TCPPort)
}

type LanDiscovery struct {
	mu           sync.Mutex
	port         int
	selfRoomID   string
	hosting      bool
	beacon       RoomBeacon
	rooms        map[string]DiscoveredRoom
	listenConn   net.PacketConn
	stopCh       chan struct{}
	stopped      bool
	onChange     func()
}

func randomRoomID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func NewLanDiscovery(port int, onChange func()) *LanDiscovery {
	if port <= 0 {
		port = DefaultDiscoveryPort
	}
	return &LanDiscovery{
		port:     port,
		rooms:    make(map[string]DiscoveredRoom),
		stopCh:   make(chan struct{}),
		onChange: onChange,
	}
}

func (d *LanDiscovery) Start() {
	go d.listenLoop()
	go d.broadcastLoop()
	go d.expireLoop()
}

func (d *LanDiscovery) Stop() {
	d.ClearHosting()
	d.mu.Lock()
	if !d.stopped {
		d.stopped = true
		close(d.stopCh)
	}
	if d.listenConn != nil {
		_ = d.listenConn.Close()
		d.listenConn = nil
	}
	d.mu.Unlock()
}

func (d *LanDiscovery) notify() {
	if d.onChange != nil {
		d.onChange()
	}
}

// SetHosting starts or updates the periodic room announcement beacon.
func (d *LanDiscovery) SetHosting(hostName string, tcpPort, udpPort int, preset, rulesSummary, edition string, inMatch bool) {
	d.mu.Lock()
	if d.selfRoomID == "" {
		d.selfRoomID = randomRoomID()
	}
	d.hosting = true
	d.beacon = RoomBeacon{
		Magic:        "SBX_PVP_V1",
		RoomID:       d.selfRoomID,
		HostName:     hostName,
		TCPPort:      tcpPort,
		UDPPort:      udpPort,
		Preset:       preset,
		RulesSummary: rulesSummary,
		Edition:      edition,
		InMatch:      inMatch,
	}
	b := d.beacon
	port := d.port
	d.mu.Unlock()

	go sendBeaconAllInterfaces(port, b)
}

// ClearHosting stops broadcasting and sends a goodbye beacon so Guests remove
// the room immediately.
func (d *LanDiscovery) ClearHosting() {
	d.mu.Lock()
	wasHosting := d.hosting
	b := d.beacon
	b.Closing = true
	d.hosting = false
	d.selfRoomID = ""
	port := d.port
	d.mu.Unlock()

	if wasHosting {
		sendBeaconAllInterfaces(port, b)
	}
}

func (d *LanDiscovery) Rooms() []DiscoveredRoom {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]DiscoveredRoom, 0, len(d.rooms))
	for _, r := range d.rooms {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].InMatch != out[j].InMatch {
			return !out[i].InMatch
		}
		if out[i].NetworkTag != out[j].NetworkTag {
			return networkTagRank(out[i].NetworkTag) < networkTagRank(out[j].NetworkTag)
		}
		return out[i].HostName < out[j].HostName
	})
	return out
}

func networkTagRank(tag string) int {
	switch tag {
	case "Radmin VPN":
		return 0
	case "LAN":
		return 1
	default:
		return 2
	}
}

func classifyIPTag(ip net.IP) string {
	ip4 := ip.To4()
	if ip4 == nil {
		return "LAN"
	}
	if ip4[0] == 127 {
		return "Local PC"
	}
	if ip4[0] == 26 {
		return "Radmin VPN"
	}
	return "LAN"
}

// LocalHostIPs returns human-readable Radmin VPN / LAN IPv4 addresses on this PC.
func LocalHostIPs() []string {
	var radmin, lan []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() {
				continue
			}
			if ip4[0] == 26 {
				radmin = append(radmin, ip4.String()+" (Radmin)")
			} else {
				lan = append(lan, ip4.String())
			}
		}
	}
	return append(radmin, lan...)
}

func listenReuseUDP(port int) (net.PacketConn, error) {
	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				sockErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
			}); err != nil {
				return err
			}
			return sockErr
		},
	}
	return lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf(":%d", port))
}

func (d *LanDiscovery) listenLoop() {
	pc, err := listenReuseUDP(d.port)
	if err != nil {
		return
	}
	d.mu.Lock()
	if d.stopped {
		d.mu.Unlock()
		_ = pc.Close()
		return
	}
	d.listenConn = pc
	d.mu.Unlock()

	buf := make([]byte, 2048)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			select {
			case <-d.stopCh:
				return
			default:
				time.Sleep(100 * time.Millisecond)
				continue
			}
		}
		var b RoomBeacon
		if err := json.Unmarshal(buf[:n], &b); err != nil {
			continue
		}
		if b.Magic != "SBX_PVP_V1" || b.RoomID == "" || b.TCPPort < 1024 || b.TCPPort > 65535 {
			continue
		}
		udpAddr, ok := addr.(*net.UDPAddr)
		if !ok || udpAddr.IP == nil {
			continue
		}
		ip4 := udpAddr.IP.To4()
		if ip4 == nil {
			continue
		}
		srcIP := ip4.String()
		srcTag := classifyIPTag(ip4)

		d.mu.Lock()
		// Ignore our own beacons so Host doesn't see itself in its own browser
		if d.selfRoomID != "" && b.RoomID == d.selfRoomID {
			d.mu.Unlock()
			continue
		}
		if b.Closing {
			_, existed := d.rooms[b.RoomID]
			delete(d.rooms, b.RoomID)
			d.mu.Unlock()
			if existed {
				d.notify()
			}
			continue
		}
		prev, existed := d.rooms[b.RoomID]
		// If we receive the same room from multiple NICs (e.g. Radmin + LAN + Local),
		// keep the preferred non-loopback address unless the previous entry expired.
		chosenIP := srcIP
		chosenTag := srcTag
		if existed && time.Since(prev.LastSeen) < 3*time.Second &&
			networkTagRank(prev.NetworkTag) < networkTagRank(srcTag) {
			chosenIP = prev.IP
			chosenTag = prev.NetworkTag
		}
		next := DiscoveredRoom{
			RoomID:       b.RoomID,
			HostName:     b.HostName,
			IP:           chosenIP,
			TCPPort:      b.TCPPort,
			UDPPort:      b.UDPPort,
			Preset:       b.Preset,
			RulesSummary: b.RulesSummary,
			Edition:      b.Edition,
			InMatch:      b.InMatch,
			NetworkTag:   chosenTag,
			LastSeen:     time.Now(),
		}
		changed := !existed ||
			prev.HostName != next.HostName ||
			prev.IP != next.IP ||
			prev.TCPPort != next.TCPPort ||
			prev.Preset != next.Preset ||
			prev.RulesSummary != next.RulesSummary ||
			prev.InMatch != next.InMatch ||
			prev.Edition != next.Edition
		d.rooms[b.RoomID] = next
		d.mu.Unlock()
		if changed {
			d.notify()
		}
	}
}

func (d *LanDiscovery) broadcastLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-d.stopCh:
			return
		case <-ticker.C:
			d.mu.Lock()
			hosting := d.hosting
			b := d.beacon
			port := d.port
			d.mu.Unlock()
			if hosting {
				sendBeaconAllInterfaces(port, b)
			}
		}
	}
}

func (d *LanDiscovery) expireLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-d.stopCh:
			return
		case <-ticker.C:
			changed := false
			now := time.Now()
			d.mu.Lock()
			for id, r := range d.rooms {
				if now.Sub(r.LastSeen) > 5*time.Second {
					delete(d.rooms, id)
					changed = true
				}
			}
			d.mu.Unlock()
			if changed {
				d.notify()
			}
		}
	}
}

// sendBeaconAllInterfaces broadcasts the room beacon on EVERY active IPv4
// interface's subnet-directed broadcast address (critical for Radmin VPN
// 26.255.255.255 on Windows, where global 255.255.255.255 only leaves the
// primary default-gateway NIC!) plus loopback 127.0.0.1 for local 2-instance tests.
func sendBeaconAllInterfaces(port int, b RoomBeacon) {
	payload, err := json.Marshal(b)
	if err != nil {
		return
	}

	type target struct {
		localIP string
		dstIP   string
	}
	seen := make(map[string]bool)
	var targets []target
	addTarget := func(localIP, dstIP string) {
		k := localIP + "->" + dstIP
		if !seen[k] {
			seen[k] = true
			targets = append(targets, target{localIP: localIP, dstIP: dstIP})
		}
	}

	// Always include loopback so 2 Lobby instances on the same PC discover each other
	addTarget("127.0.0.1", "127.0.0.1")

	if ifaces, err := net.Interfaces(); err == nil {
		for _, ifc := range ifaces {
			if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := ifc.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				ip4 := ipNet.IP.To4()
				mask := ipNet.Mask
				if ip4 == nil || len(mask) != 4 || ip4.IsLinkLocalUnicast() {
					continue
				}
				bcast := make(net.IP, 4)
				for i := 0; i < 4; i++ {
					bcast[i] = ip4[i] | ^mask[i]
				}
				addTarget(ip4.String(), bcast.String())
				addTarget(ip4.String(), "255.255.255.255")
			}
		}
	}

	for _, t := range targets {
		laddr := &net.UDPAddr{IP: net.ParseIP(t.localIP), Port: 0}
		raddr := &net.UDPAddr{IP: net.ParseIP(t.dstIP), Port: port}
		conn, err := net.DialUDP("udp4", laddr, raddr)
		if err != nil {
			continue
		}
		_, _ = conn.Write(payload)
		_ = conn.Close()
	}
}
