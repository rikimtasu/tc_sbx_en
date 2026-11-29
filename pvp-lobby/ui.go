package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	tabLobby = iota
	tabRules
	tabTeams
	tabReplays
	tabLog
)

type LobbyApp struct {
	win     *mygo.Window
	session *LobbySession

	activeTab int
	scroll    ui.ScrollState

	// Inputs
	gameExeInput   string
	ipcPortInput   string
	udpPortInput   string
	allowMultiInst bool
	forceJPText    bool
	showManualIP   bool
	playerNameIn   string
	hostPortInput  string
	joinAddrInput  string
	chatInput      string

	// Custom Rules numeric text inputs (synced with rules)
	maxCostIn    string
	p1HPIn       string
	p2HPIn       string
	p1EPIn       string
	p2EPIn       string
	atkPerIn     string
	unisonPerIn  string
	assistPerIn  string
	rumblePerIn  string
	exPerIn      string
	stunFrameIn  string
	moveSpeedIn  string
	shieldBrkIn  string
	customTimeIn string

	// Team Builder UI state
	editingP2Team bool // only used in Hotseat mode
	useInGameTeam bool // in Hotseat mode, skip roster injection
	banEditMode   bool
	rosterFilter  string

	bannerIsErr bool
	bannerText  string

	autoRecord  bool
	replaysList []*ReplayFile
}

func NewLobbyApp(ipcPort int, gameExe, playerName string) *LobbyApp {
	app := &LobbyApp{
		gameExeInput:   gameExe,
		ipcPortInput:   strconv.Itoa(ipcPort),
		udpPortInput:   "27850",
		allowMultiInst: true,
		autoRecord:     true,
		playerNameIn:   playerName,
		hostPortInput:  ":27850",
		joinAddrInput:  "127.0.0.1:27850",
	}
	app.session = NewLobbySession(ipcPort, func() {
		if app.win != nil {
			app.win.Update(func() {
				app.syncRuleInputsFromSession()
			})
		}
	})
	app.syncRuleInputsFromSession()
	app.replaysList = ListReplayFiles(DefaultReplaysDir())
	return app
}

func (a *LobbyApp) setBanner(isErr bool, msg string) {
	a.bannerIsErr = isErr
	a.bannerText = msg
}

func (a *LobbyApp) syncRuleInputsFromSession() {
	a.session.mu.Lock()
	r := a.session.rules
	a.session.mu.Unlock()

	a.maxCostIn = strconv.Itoa(r.MaxCost)
	a.p1HPIn = strconv.Itoa(r.P1HP)
	a.p2HPIn = strconv.Itoa(r.P2HP)
	a.p1EPIn = strconv.Itoa(r.P1EP)
	a.p2EPIn = strconv.Itoa(r.P2EP)
	a.atkPerIn = strconv.Itoa(r.AtkPer)
	a.unisonPerIn = strconv.Itoa(r.UnisonPer)
	a.assistPerIn = strconv.Itoa(r.AssistPer)
	a.rumblePerIn = strconv.Itoa(r.RumblePer)
	a.exPerIn = strconv.Itoa(r.ExPer)
	a.stunFrameIn = strconv.Itoa(r.StunFrame)
	a.moveSpeedIn = strconv.Itoa(r.MoveSpeed)
	a.shieldBrkIn = strconv.Itoa(r.ShieldBreak)
	if r.TimeVal > 3 {
		a.customTimeIn = strconv.Itoa(r.TimeVal)
	} else {
		a.customTimeIn = "0"
	}
}

func parseIntOr(s string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return v
}

func (a *LobbyApp) applyRuleInputs() {
	a.session.mu.Lock()
	r := a.session.rules
	a.session.mu.Unlock()

	r.PresetName = "Custom"
	r.MaxCost = max(0, parseIntOr(a.maxCostIn, r.MaxCost))
	r.P1HP = max(0, parseIntOr(a.p1HPIn, 0))
	r.P2HP = max(0, parseIntOr(a.p2HPIn, 0))
	r.P1EP = parseIntOr(a.p1EPIn, -1)
	r.P2EP = parseIntOr(a.p2EPIn, -1)
	r.AtkPer = max(0, parseIntOr(a.atkPerIn, 0))
	r.UnisonPer = max(0, parseIntOr(a.unisonPerIn, 0))
	r.AssistPer = max(0, parseIntOr(a.assistPerIn, 0))
	r.RumblePer = max(0, parseIntOr(a.rumblePerIn, 0))
	r.ExPer = max(0, parseIntOr(a.exPerIn, 0))
	r.StunFrame = max(0, parseIntOr(a.stunFrameIn, 0))
	r.MoveSpeed = max(0, parseIntOr(a.moveSpeedIn, 0))
	r.ShieldBreak = max(0, parseIntOr(a.shieldBrkIn, 0))
	if ct := parseIntOr(a.customTimeIn, 0); ct > 3 {
		r.TimeVal = ct
	}
	a.session.UpdateRules(r)
	a.setBanner(false, "Custom rules applied: "+r.SummaryLine())
}

func (a *LobbyApp) view(c *ui.Context) {
	theme := *c.Theme().WithAccent(ui.Hex("#4f6ef7"))
	theme.Radius = 8
	c.SetTheme(&theme)
	t := c.Theme()

	connected, pid, btlState, pvpMode := a.session.ipc.Status()

	a.session.mu.Lock()
	role := a.session.role
	peerConn := a.session.peerConnected
	peerName := a.session.peerName
	listenAddr := a.session.listenAddr
	rules := a.session.rules
	localTeam := append([]int(nil), a.session.localTeam...)
	hotseatP2 := append([]int(nil), a.session.hotseatP2...)
	localReady := a.session.localReady
	remoteReady := a.session.remoteReady
	inMatch := a.session.inMatch
	winsP1, winsP2, draws := a.session.winsP1, a.session.winsP2, a.session.draws
	desyncs := a.session.desyncCount
	netStats := a.session.netStats
	inputDelay := a.session.inputDelay
	localUDP := a.session.localUDPPort
	peerUDP := a.session.peerUDPPort
	logs := append([]LogEntry(nil), a.session.logs...)
	a.session.mu.Unlock()

	ui.Column(c).Fill().Background(t.Background).Children(func() {
		// Top header + status badges
		ui.Column(c).Background(t.Surface).Padding(14).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Twinkle☆Crusaders SBXtream — PvP & Custom Rules Lobby").FontSize(17).Bold()
					ui.Text(c, rules.SummaryLine()).FontSize(12).TextColor(t.TextMuted)
				})
				if connected {
					ui.Badge(c, fmt.Sprintf("Game Connected (PID %d)", pid)).Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
				} else {
					ui.Badge(c, fmt.Sprintf("Waiting for SBXtream.exe (:%d)", a.session.ipc.Port())).Background(ui.Hex("#d97706")).TextColor(ui.Hex("#ffffff"))
				}
				if role != RoleHotseat && (peerConn || netStats.GekkoActive) {
					pingVal := netStats.LastPingMs
					if !netStats.GekkoActive {
						pingVal = netStats.LobbyPingMs
					}
					pingBg := ui.Hex("#16a34a")
					if netStats.Desynced || pingVal >= 120 {
						pingBg = ui.Hex("#dc2626")
					} else if pingVal >= 60 {
						pingBg = ui.Hex("#d97706")
					}
					ui.Badge(c, fmt.Sprintf("Ping %dms • Delay %df", pingVal, inputDelay)).Background(pingBg).TextColor(ui.Hex("#ffffff"))
				}
				switch role {
				case RoleHotseat:
					ui.Badge(c, "Local Hotseat 2P").Background(t.Accent).TextColor(t.AccentText)
				case RoleHost:
					if peerConn {
						ui.Badge(c, "Host • "+peerName).Background(ui.Hex("#2563eb")).TextColor(ui.Hex("#ffffff"))
					} else {
						ui.Badge(c, "Hosting "+listenAddr).Background(ui.Hex("#6366f1")).TextColor(ui.Hex("#ffffff"))
					}
				case RoleGuest:
					if peerConn {
						ui.Badge(c, "Guest • "+peerName).Background(ui.Hex("#9333ea")).TextColor(ui.Hex("#ffffff"))
					} else {
						ui.Badge(c, "Guest (Disconnected)").Background(ui.Hex("#dc2626")).TextColor(ui.Hex("#ffffff"))
					}
				}
			})

			// Tab bar
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				tabBtn := func(id int, label string) {
					if a.activeTab == id {
						ui.PrimaryButton(c.Key(fmt.Sprintf("tab_%d", id)), label)
					} else if ui.Button(c.Key(fmt.Sprintf("tab_%d", id)), label).Clicked() {
						a.activeTab = id
					}
				}
				tabBtn(tabLobby, "1. Lobby & Rooms")
				tabBtn(tabRules, "2. Custom Rules")
				tabBtn(tabTeams, "3. Team Builder")
				if a.activeTab == tabReplays {
					ui.PrimaryButton(c.Key("tab_replays"), fmt.Sprintf("4. Replays (%d)", len(a.replaysList)))
				} else if ui.Button(c.Key("tab_replays"), fmt.Sprintf("4. Replays (%d)", len(a.replaysList))).Clicked() {
					a.activeTab = tabReplays
					a.replaysList = ListReplayFiles(DefaultReplaysDir())
				}
				tabBtn(tabLog, fmt.Sprintf("5. Match Log (%d)", len(logs)))
				ui.Spacer(c)
				ui.Textf(c, "Score P1 %d – %d P2 (Draw %d)", winsP1, winsP2, draws).FontSize(12).TextColor(t.TextMuted)
			})
		})
		ui.Divider(c)

		// Banner if set
		if a.bannerText != "" {
			bg := ui.Hex("#1e3a8a")
			if a.bannerIsErr {
				bg = ui.Hex("#991b1b")
			}
			ui.Row(c).Background(bg).Padding(8).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, a.bannerText).FontSize(12).TextColor(ui.Hex("#ffffff")).Grow(1).Wrap()
				if ui.Button(c.Key("clear_banner"), "×").Clicked() {
					a.bannerText = ""
				}
			})
		}

		// Main scrollable tab body
		ui.Scroll(c).TrackScroll(&a.scroll).Grow(1).Padding(16).Gap(12).Children(func() {
			switch a.activeTab {
			case tabLobby:
				a.viewLobbyTab(c, t, connected, btlState, pvpMode, role, peerConn, peerName, listenAddr, localReady, remoteReady, inMatch, netStats, inputDelay, localUDP, peerUDP, logs)
			case tabRules:
				a.viewRulesTab(c, t, role, rules)
			case tabTeams:
				a.viewTeamsTab(c, t, role, rules, localTeam, hotseatP2)
			case tabReplays:
				a.viewReplaysTab(c, t, connected)
			case tabLog:
				a.viewLogTab(c, t, desyncs, logs)
			}
		})

		// Footer status bar
		ui.Divider(c)
		ui.Row(c).Background(t.Surface).Padding(10).AlignItems(ui.Center).Gap(10).Children(func() {
			if role == RoleHotseat {
				btnLbl := "Start Local 2P Battle Now"
				if a.useInGameTeam {
					btnLbl = "Arm Local 2P Hotseat"
				}
				if ui.PrimaryButton(c.Key("arm_hotseat"), btnLbl).Clicked() {
					if err := a.session.ArmHotseat(!a.useInGameTeam); err != nil {
						a.setBanner(true, err.Error())
					} else if !connected {
						// Automatically launch SBXtream.exe and jump straight into battle!
						p := parseIntOr(a.ipcPortInput, 27841)
						a.session.ipc.SetPort(p)
						if err := LaunchGameInstance(a.gameExeInput, p, a.allowMultiInst, a.forceJPText); err != nil {
							a.setBanner(true, "Armed, but failed to launch SBXtream.exe: "+err.Error())
						} else {
							a.setBanner(false, "Launching SBXtream.exe directly into your Team Builder 2P battle...")
						}
					} else if a.useInGameTeam {
						a.setBanner(false, "Local 2P Hotseat armed! Open Versus Mode → VS CPU in SBXtream.")
					} else {
						a.setBanner(false, "Launching straight into Local 2P battle (skipping Character/Stage Select)!")
					}
				}
			} else {
				lbl := "Ready & Lock Team"
				if localReady {
					lbl = "Unready"
				}
				if ui.PrimaryButton(c.Key("toggle_ready"), lbl).Disabled(!peerConn).Clicked() {
					if err := a.session.ToggleReady(); err != nil {
						a.setBanner(true, err.Error())
					} else {
						a.setBanner(false, "Ready status updated. Once both are Ready, both games jump straight into battle!")
					}
				}
			}
			if ui.Button(c.Key("disarm_pvp"), "Disarm (Normal VS CPU)").Disabled(!connected).Clicked() {
				a.session.Disarm()
				a.setBanner(false, "Returned SBXtream to normal single-player VS CPU mode.")
			}
			ui.Spacer(c)
			ui.Textf(c, "BattleState=0x%02x  Mode=%d  Desyncs=%d", btlState, pvpMode, desyncs).FontSize(11).TextColor(t.TextMuted)
		})
	})
}

func (a *LobbyApp) viewLobbyTab(
	c *ui.Context, t *ui.Theme,
	connected bool, btlState, pvpMode int,
	role NetRole, peerConn bool, peerName, listenAddr string,
	localReady, remoteReady, inMatch bool,
	netStats NetStats, inputDelay, localUDP, peerUDP int,
	logs []LogEntry,
) {
	// Card 1: Local SBXtream.exe Bridge & Launcher
	edition, hasWinmm, hasGekko := DetectGameInstall(a.gameExeInput)
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Game Bridge (SBXtream v1.19 — JP Original & EN Patched)").FontSize(14).Bold()
			ui.Spacer(c)
			edBg := ui.Hex("#334155")
			if edition == "JP 1.19 Original" {
				edBg = ui.Hex("#0284c7")
			} else if edition == "EN 1.19 Patched" {
				edBg = ui.Hex("#4f46e5")
			}
			ui.Badge(c, edition).Background(edBg).TextColor(ui.Hex("#ffffff"))
			if hasWinmm && hasGekko {
				ui.Badge(c, "PvP DLLs Ready").Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
			} else if edition != "Not found" {
				if ui.Button(c.Key("install_dlls"), "Install PvP DLLs").Clicked() {
					if err := InstallPvPDLLs(a.gameExeInput); err != nil {
						a.setBanner(true, "Install PvP DLLs failed: "+err.Error())
					} else {
						a.setBanner(false, "Installed winmm.dll + GekkoNet.dll into "+edition+" folder! Ready to launch.")
					}
				}
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "SBXtream.exe:").FontSize(12)
			ui.TextInput(c.Key("exe_path"), &a.gameExeInput).Grow(1).Placeholder("Path to SBXtream.exe (JP 1.19 or EN 1.19)")
			ui.Text(c, "IPC Port:").FontSize(12)
			inp := ui.TextInput(c.Key("ipc_port"), &a.ipcPortInput).Width(78)
			if inp.Submitted() {
				if p := parseIntOr(a.ipcPortInput, 27841); p >= 1024 && p <= 65535 {
					a.session.ipc.SetPort(p)
					a.setBanner(false, fmt.Sprintf("Switched local game IPC port to 127.0.0.1:%d", p))
				}
			}
			launchLbl := "Launch Game → Battle"
			if role == RoleHotseat && a.useInGameTeam {
				launchLbl = "Launch Game"
			}
			if ui.Button(c.Key("launch_game"), launchLbl).Clicked() {
				p := parseIntOr(a.ipcPortInput, 27841)
				a.session.ipc.SetPort(p)
				if !hasWinmm || !hasGekko {
					_ = InstallPvPDLLs(a.gameExeInput)
				}
				if role == RoleHotseat && !a.useInGameTeam {
					if err := a.session.ArmHotseat(true); err != nil {
						a.setBanner(true, err.Error())
						return
					}
				}
				if err := LaunchGameInstance(a.gameExeInput, p, a.allowMultiInst, a.forceJPText); err != nil {
					a.setBanner(true, err.Error())
				} else if role == RoleHotseat && !a.useInGameTeam {
					a.setBanner(false, fmt.Sprintf("Launched SBXtream.exe (%s, port %d) — skipping straight into battle!", edition, p))
				} else {
					a.setBanner(false, fmt.Sprintf("Launched SBXtream.exe (%s, IPC port %d).", edition, p))
				}
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Checkbox(c.Key("multi_inst"), &a.allowMultiInst, "Allow 2 instances on 1 PC")
			ui.Checkbox(c.Key("force_jp"), &a.forceJPText, "PvP-Only (skip EN text patch — auto on JP 1.19)")
			if role == RoleHotseat {
				ui.Checkbox(c.Key("ingame_pick"), &a.useInGameTeam, "Hotseat: pick teams in-game")
			}
		})
	})

	// Card 2: Mode Selection & Automatic Radmin VPN / LAN Room Browser
	a.session.SetEditionLabel(edition)
	rooms := a.session.DiscoveredRooms()
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Match Mode & Radmin VPN / LAN Room Browser").FontSize(14).Bold()
			ui.Spacer(c)
			ui.Checkbox(c.Key("show_manual_ip"), &a.showManualIP, "Manual IP (Advanced)")
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Your Name:").FontSize(12)
			ui.TextInput(c.Key("player_name"), &a.playerNameIn).Width(170)
			if ui.PrimaryButton(c.Key("btn_host"), "Host Room (P1 Left)").Clicked() {
				if err := a.session.Host(a.hostPortInput, a.playerNameIn); err != nil {
					a.setBanner(true, "Host failed: "+err.Error())
				} else {
					a.setBanner(false, "Room is live! Broadcasting automatically to everyone on your Radmin VPN / LAN.")
				}
			}
			if ui.Button(c.Key("mode_hotseat"), "Local Hotseat 2P").Clicked() {
				a.session.DisconnectPeer()
				a.session.mu.Lock()
				a.session.role = RoleHotseat
				a.session.mu.Unlock()
				a.setBanner(false, "Switched to Local Hotseat 2P mode.")
			}
			if peerConn || role != RoleHotseat {
				if ui.Button(c.Key("disconnect_peer"), "Leave / Stop Hosting").Clicked() {
					a.session.DisconnectPeer()
				}
			}
		})

		// Auto-discovered Radmin VPN / LAN Rooms list (zero IP typing!)
		ui.Column(c).Background(t.Background).Radius(8).Padding(10).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Textf(c, "Open Rooms (%d found on Radmin VPN / LAN)", len(rooms)).FontSize(12).Bold()
				ui.Spacer(c)
				if role == RoleHost && !peerConn {
					ui.Badge(c, "Broadcasting your room...").Background(ui.Hex("#2563eb")).TextColor(ui.Hex("#ffffff"))
				}
			})
			if len(rooms) == 0 {
				ui.Text(c, "No open rooms detected yet. Make sure both players are in the same Radmin VPN network (or LAN) and click 'Host Room'.").FontSize(11).TextColor(t.TextMuted).Wrap()
			} else {
				for idx, rm := range rooms {
					room := rm
					ui.Row(c).Background(t.Surface).Border(1, t.Border).Radius(6).Padding(8).AlignItems(ui.Center).Gap(8).Children(func() {
						tagBg := ui.Hex("#0284c7")
						if room.NetworkTag == "Radmin VPN" {
							tagBg = ui.Hex("#16a34a")
						} else if room.NetworkTag == "Local PC" {
							tagBg = ui.Hex("#6366f1")
						}
						ui.Badge(c, room.NetworkTag).Background(tagBg).TextColor(ui.Hex("#ffffff"))
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Textf(c, "%s  •  %s (%s)", room.HostName, room.Preset, room.Edition).FontSize(12).Bold()
							ui.Text(c, room.RulesSummary).FontSize(11).TextColor(t.TextMuted)
						})
						if room.InMatch {
							ui.Badge(c, "In Lobby / Match").Background(ui.Hex("#64748b")).TextColor(ui.Hex("#ffffff"))
						} else if ui.PrimaryButton(c.Key(fmt.Sprintf("join_room_%d_%s", idx, room.RoomID)), "Join Room").Disabled(peerConn).Clicked() {
							if err := a.session.JoinRoom(room, a.playerNameIn); err != nil {
								a.setBanner(true, "Join failed: "+err.Error())
							} else {
								a.setBanner(false, fmt.Sprintf("Joined %s's room via %s!", room.HostName, room.NetworkTag))
							}
						}
					})
				}
			}
		})

		// Optional manual IP fallback (hidden unless Advanced checkbox is toggled)
		if a.showManualIP {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Host Port:").FontSize(12)
				ui.TextInput(c.Key("host_addr"), &a.hostPortInput).Width(100).Placeholder(":27850")
				ui.Spacer(c)
				ui.Text(c, "Direct IP:Port:").FontSize(12)
				ui.TextInput(c.Key("join_addr"), &a.joinAddrInput).Width(160).Placeholder("26.x.x.x:27850")
				if ui.Button(c.Key("btn_join_manual"), "Connect Direct").Clicked() {
					if err := a.session.Join(a.joinAddrInput, a.playerNameIn); err != nil {
						a.setBanner(true, "Join failed: "+err.Error())
					} else {
						a.setBanner(false, "Connected directly to "+a.joinAddrInput+"!")
					}
				}
			})
		}

		// Ready status summary
		if role != RoleHotseat {
			ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
				lStr := "Not Ready"
				if localReady {
					lStr = "READY ✓"
				}
				rStr := "Waiting for peer..."
				if peerConn {
					if remoteReady {
						rStr = peerName + ": READY ✓"
					} else {
						rStr = peerName + ": Picking team..."
					}
				}
				ui.Textf(c, "You: %s   |   %s", lStr, rStr).FontSize(12).Bold()
				if inMatch {
					ui.Badge(c, "MATCH LAUNCHED — GekkoNet UDP Active").Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
				}
			})
		}

		// GekkoNet UDP Transport & Live Ping / Delay Telemetry
		ui.Divider(c)
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "GekkoNet UDP Port:").FontSize(12).Bold()
			udpIn := ui.TextInput(c.Key("udp_port"), &a.udpPortInput).Width(74)
			if udpIn.Submitted() || ui.Button(c.Key("apply_udp"), "Set").Clicked() {
				if p := parseIntOr(a.udpPortInput, localUDP); p >= 1024 && p <= 65535 {
					a.session.SetLocalUDPPort(p)
					a.setBanner(false, fmt.Sprintf("Set GekkoNet local UDP port to %d.", p))
				}
			}
			ui.Textf(c, "(Active :%d, Peer :%d)", localUDP, peerUDP).FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Text(c, "Input Delay:").FontSize(12).Bold()
			if ui.Button(c.Key("delay_dec"), "−").Disabled(inputDelay <= 0).Clicked() {
				a.session.SetInputDelay(inputDelay - 1)
			}
			ui.Textf(c, "%df", inputDelay).FontSize(13).Bold()
			if ui.Button(c.Key("delay_inc"), "+").Disabled(inputDelay >= 15).Clicked() {
				a.session.SetInputDelay(inputDelay + 1)
			}
			ui.Text(c, "(In-game: F9 / F10)").FontSize(11).TextColor(t.TextMuted)
		})

		ui.Row(c).Background(t.Background).Radius(6).Padding(8).AlignItems(ui.Center).Gap(14).Children(func() {
			statusTxt := "Idle"
			statusCol := t.TextMuted
			if netStats.Desynced {
				statusTxt = "DESYNC!"
				statusCol = ui.Hex("#ef4444")
			} else if netStats.GekkoActive && netStats.Connected {
				statusTxt = "GekkoNet UDP Connected"
				statusCol = ui.Hex("#22c55e")
			} else if netStats.GekkoActive {
				statusTxt = fmt.Sprintf("GekkoNet Syncing %d/%d", netStats.SyncCur, max(1, netStats.SyncMax))
				statusCol = ui.Hex("#38bdf8")
			} else if peerConn {
				statusTxt = "Lobby Peer Connected"
				statusCol = ui.Hex("#60a5fa")
			}
			ui.Text(c, statusTxt).FontSize(12).Bold().TextColor(statusCol)
			pingMs := netStats.LastPingMs
			if !netStats.GekkoActive {
				pingMs = netStats.LobbyPingMs
			}
			ui.Textf(c, "Ping: %d ms (avg %.1f ms)", pingMs, netStats.AvgPingMs).FontSize(12)
			ui.Textf(c, "Jitter: %.1f ms", netStats.JitterMs).FontSize(12)
			ui.Textf(c, "Delay: %df", inputDelay).FontSize(12)
			ui.Textf(c, "Ahead: %+.1ff", netStats.FramesAhead).FontSize(12)
			ui.Textf(c, "Stalls: %d", netStats.Stalls).FontSize(12)
			ui.Textf(c, "Net: %.1f/%.1f KB/s", netStats.KBSent, netStats.KBRecv).FontSize(11).TextColor(t.TextMuted)
		})

		ui.Text(c, "How to play: 1) Pick Custom Rules & Team (Tabs 2–3). 2) Click 'Launch Game → Battle' (Hotseat) or both Ready (Online). GekkoNet UDP handles lockstep sync, checksum verification, and live Ping/Delay HUD!").FontSize(11).TextColor(t.TextMuted).Wrap()
	})

	// Card 3: Quick Chat & Recent Events
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Text(c, "Lobby Chat & Live Status").FontSize(14).Bold()
		start := 0
		if len(logs) > 8 {
			start = len(logs) - 8
		}
		for i := start; i < len(logs); i++ {
			e := logs[i]
			col := t.TextMuted
			if e.Kind == "err" {
				col = ui.Hex("#ef4444")
			} else if e.Kind == "game" {
				col = ui.Hex("#22c55e")
			} else if e.Kind == "chat" {
				col = t.Text
			}
			ui.Textf(c, "[%s] %s", e.Time, e.Text).FontSize(12).TextColor(col).Wrap()
		}
		if peerConn {
			ui.Row(c).Gap(8).Children(func() {
				inp := ui.TextInput(c.Key("chat_in"), &a.chatInput).Grow(1).Placeholder("Type chat message and press Enter...")
				if inp.Submitted() || ui.Button(c.Key("chat_send"), "Send").Clicked() {
					a.session.SendChat(a.chatInput)
					a.chatInput = ""
				}
			})
		}
	})
}

func (a *LobbyApp) viewRulesTab(c *ui.Context, t *ui.Theme, role NetRole, rules CustomRules) {
	readOnly := role == RoleGuest
	if readOnly {
		ui.Text(c, "Guest view (read-only): Host controls the synchronized Custom Ruleset.").FontSize(12).TextColor(ui.Hex("#f59e0b"))
	}

	// Presets card
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Text(c, "Quick Ruleset Presets").FontSize(14).Bold()
		presets := RulePresets()
		ui.Row(c).Gap(6).Children(func() {
			for i := 0; i < 3; i++ {
				p := presets[i]
				if ui.Button(c.Key(fmt.Sprintf("preset_%d", i)), p.PresetName).Disabled(readOnly).Clicked() {
					a.session.UpdateRules(p)
					a.syncRuleInputsFromSession()
					a.setBanner(false, "Loaded preset: "+p.PresetName)
				}
			}
		})
		ui.Row(c).Gap(6).Children(func() {
			for i := 3; i < len(presets); i++ {
				p := presets[i]
				if ui.Button(c.Key(fmt.Sprintf("preset_%d", i)), p.PresetName).Disabled(readOnly).Clicked() {
					a.session.UpdateRules(p)
					a.syncRuleInputsFromSession()
					a.setBanner(false, "Loaded preset: "+p.PresetName)
				}
			}
		})
	})

	// Stage, Balance Profile, Party & Time
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Text(c, "Stage, Balance Profile & Team Limits").FontSize(14).Bold()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Stage:").FontSize(12)
			for i, name := range StageNames {
				short := strings.Split(name, " (")[0]
				if rules.Stage == i {
					ui.PrimaryButton(c.Key(fmt.Sprintf("st_%d", i)), short).Disabled(readOnly)
				} else if ui.Button(c.Key(fmt.Sprintf("st_%d", i)), short).Disabled(readOnly).Clicked() {
					rules.Stage = i
					rules.PresetName = "Custom"
					a.session.UpdateRules(rules)
				}
			}
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Balance Profile:").FontSize(12)
			if rules.BalanceProfile == "vs" {
				ui.PrimaryButton(c.Key("prof_vs"), "VS Balanced (_対戦)").Disabled(readOnly)
			} else if ui.Button(c.Key("prof_vs"), "VS Balanced (_対戦)").Disabled(readOnly).Clicked() {
				rules.BalanceProfile = "vs"
				a.session.UpdateRules(rules)
			}
			if rules.BalanceProfile == "sb" {
				ui.PrimaryButton(c.Key("prof_sb"), "Starlit Brave (_SB)").Disabled(readOnly)
			} else if ui.Button(c.Key("prof_sb"), "Starlit Brave (_SB)").Disabled(readOnly).Clicked() {
				rules.BalanceProfile = "sb"
				a.session.UpdateRules(rules)
			}

			ui.Spacer(c)
			ui.Text(c, "Party Size:").FontSize(12)
			for sz := 1; sz <= 5; sz++ {
				lbl := fmt.Sprintf("%dv%d", sz, sz)
				if rules.MaxPartySize == sz {
					ui.PrimaryButton(c.Key(fmt.Sprintf("sz_%d", sz)), lbl).Disabled(readOnly)
				} else if ui.Button(c.Key(fmt.Sprintf("sz_%d", sz)), lbl).Disabled(readOnly).Clicked() {
					rules.MaxPartySize = sz
					a.session.UpdateRules(rules)
				}
			}
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Time Limit:").FontSize(12)
			for _, tp := range TimePresets {
				if rules.TimeVal == tp.Value {
					ui.PrimaryButton(c.Key(fmt.Sprintf("tm_%d", tp.Value)), tp.Label).Disabled(readOnly)
				} else if ui.Button(c.Key(fmt.Sprintf("tm_%d", tp.Value)), tp.Label).Disabled(readOnly).Clicked() {
					rules.TimeVal = tp.Value
					a.customTimeIn = "0"
					a.session.UpdateRules(rules)
				}
			}
		})

		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			noUn := rules.NoUnion != 0
			if ui.Checkbox(c.Key("no_union"), &noUn, "Disable Unison").Disabled(readOnly).Changed() {
				if noUn {
					rules.NoUnion = 1
				} else {
					rules.NoUnion = 0
				}
				a.session.UpdateRules(rules)
			}
			noEx := rules.GodBorder == 0
			if ui.Checkbox(c.Key("no_ex"), &noEx, "Disable EX Skills").Disabled(readOnly).Changed() {
				if noEx {
					rules.GodBorder = 0
				} else {
					rules.GodBorder = -1
				}
				a.session.UpdateRules(rules)
			}
			mir := rules.AllowMirrors
			if ui.Checkbox(c.Key("allow_mir"), &mir, "Allow Mirror Matchups").Disabled(readOnly).Changed() {
				rules.AllowMirrors = mir
				a.session.UpdateRules(rules)
			}
			dup := rules.AllowDupes
			if ui.Checkbox(c.Key("allow_dup"), &dup, "Allow Duplicate Chars").Disabled(readOnly).Changed() {
				rules.AllowDupes = dup
				a.session.UpdateRules(rules)
			}
		})
	})

	// Fine-grained Numeric Overrides
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Text(c, "Engine Rule Overrides (0 or -1 = Engine Default)").FontSize(14).Bold()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Cost Cap:").FontSize(12)
			ui.TextInput(c.Key("in_cost"), &a.maxCostIn).Width(60).Disabled(readOnly)
			ui.Text(c, "P1 HP:").FontSize(12)
			ui.TextInput(c.Key("in_p1hp"), &a.p1HPIn).Width(75).Disabled(readOnly)
			ui.Text(c, "P2 HP:").FontSize(12)
			ui.TextInput(c.Key("in_p2hp"), &a.p2HPIn).Width(75).Disabled(readOnly)
			ui.Text(c, "P1 Start EX:").FontSize(12)
			ui.TextInput(c.Key("in_p1ep"), &a.p1EPIn).Width(60).Disabled(readOnly)
			ui.Text(c, "P2 Start EX:").FontSize(12)
			ui.TextInput(c.Key("in_p2ep"), &a.p2EPIn).Width(60).Disabled(readOnly)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Single %:").FontSize(12)
			ui.TextInput(c.Key("in_atk"), &a.atkPerIn).Width(58).Disabled(readOnly)
			ui.Text(c, "Unison %:").FontSize(12)
			ui.TextInput(c.Key("in_uni"), &a.unisonPerIn).Width(58).Disabled(readOnly)
			ui.Text(c, "Assist %:").FontSize(12)
			ui.TextInput(c.Key("in_ast"), &a.assistPerIn).Width(58).Disabled(readOnly)
			ui.Text(c, "Rumble %:").FontSize(12)
			ui.TextInput(c.Key("in_rmb"), &a.rumblePerIn).Width(58).Disabled(readOnly)
			ui.Text(c, "EX %:").FontSize(12)
			ui.TextInput(c.Key("in_exp"), &a.exPerIn).Width(58).Disabled(readOnly)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Stun Frames:").FontSize(12)
			ui.TextInput(c.Key("in_stun"), &a.stunFrameIn).Width(60).Disabled(readOnly)
			ui.Text(c, "Timeline Speed:").FontSize(12)
			ui.TextInput(c.Key("in_spd"), &a.moveSpeedIn).Width(60).Disabled(readOnly)
			ui.Text(c, "Shield Break:").FontSize(12)
			ui.TextInput(c.Key("in_shd"), &a.shieldBrkIn).Width(60).Disabled(readOnly)
			ui.Text(c, "Custom MaxFrame:").FontSize(12)
			ui.TextInput(c.Key("in_ctm"), &a.customTimeIn).Width(70).Disabled(readOnly)
			ui.Spacer(c)
			if ui.PrimaryButton(c.Key("apply_rules"), "Apply & Sync Rules").Disabled(readOnly).Clicked() {
				a.applyRuleInputs()
			}
		})
	})
}

func (a *LobbyApp) viewTeamsTab(c *ui.Context, t *ui.Theme, role NetRole, rules CustomRules, localTeam, hotseatP2 []int) {
	activeTeam := localTeam
	teamTitle := "Your Team (P1 Left)"
	if role == RoleGuest {
		teamTitle = "Your Team (P2 Right)"
	} else if role == RoleHotseat && a.editingP2Team {
		activeTeam = hotseatP2
		teamTitle = "Hotseat P2 Team (Right)"
	}

	cost, valErr := rules.ValidateTeam(activeTeam)

	// Selected Team Card
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, teamTitle).FontSize(14).Bold()
			capStr := "∞"
			if rules.MaxCost > 0 {
				capStr = strconv.Itoa(rules.MaxCost)
			}
			badgeBg := ui.Hex("#16a34a")
			if valErr != nil {
				badgeBg = ui.Hex("#dc2626")
			}
			ui.Badge(c, fmt.Sprintf("%d/%d Slots • Cost %d/%s", len(activeTeam), rules.MaxPartySize, cost, capStr)).
				Background(badgeBg).TextColor(ui.Hex("#ffffff"))
			ui.Spacer(c)
			if role == RoleHotseat {
				if ui.Button(c.Key("switch_p1p2"), "Switch P1 / P2 Team").Clicked() {
					a.editingP2Team = !a.editingP2Team
				}
			}
			if role != RoleGuest {
				ui.Checkbox(c.Key("ban_mode"), &a.banEditMode, "Banlist Edit Mode")
			}
			if ui.Button(c.Key("clear_team"), "Clear Team").Clicked() {
				a.session.mu.Lock()
				if role == RoleHotseat && a.editingP2Team {
					a.session.hotseatP2 = nil
				} else {
					a.session.localTeam = nil
					a.session.localReady = false
				}
				a.session.mu.Unlock()
			}
		})

		if valErr != nil {
			ui.Text(c, "⚠ "+valErr.Error()).FontSize(12).TextColor(ui.Hex("#ef4444"))
		}

		ui.Row(c).Gap(6).Children(func() {
			if len(activeTeam) == 0 {
				ui.Text(c, "(Click characters below to add to your team)").FontSize(12).TextColor(t.TextMuted)
			}
			for idx, id := range activeTeam {
				ch, _ := FindCharacterByID(id)
				lbl := fmt.Sprintf("%s (C%d) ×", ch.Name, ch.Cost)
				if ui.Button(c.Key(fmt.Sprintf("slot_%d_%d", idx, id)), lbl).Clicked() {
					a.session.mu.Lock()
					if role == RoleHotseat && a.editingP2Team {
						a.session.hotseatP2 = append(a.session.hotseatP2[:idx], a.session.hotseatP2[idx+1:]...)
					} else {
						a.session.localTeam = append(a.session.localTeam[:idx], a.session.localTeam[idx+1:]...)
						a.session.localReady = false
					}
					a.session.mu.Unlock()
				}
			}
		})
	})

	// Roster Picker / Banlist Grid
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			title := "Character Roster (39 Playable)"
			if a.banEditMode {
				title = "Banlist Editor (Click character to Ban / Unban)"
			}
			ui.Text(c, title).FontSize(14).Bold()
			ui.Spacer(c)
			ui.TextInput(c.Key("roster_filter"), &a.rosterFilter).Width(200).Placeholder("Filter by name or attribute...")
		})

		filt := strings.ToLower(strings.TrimSpace(a.rosterFilter))
		var visible []CharacterDef
		for _, ch := range AllCharacters {
			if filt == "" || strings.Contains(strings.ToLower(ch.Name), filt) || strings.Contains(ch.Attr, filt) {
				visible = append(visible, ch)
			}
		}

		// Render in rows of 3
		for i := 0; i < len(visible); i += 3 {
			end := i + 3
			if end > len(visible) {
				end = len(visible)
			}
			rowChars := visible[i:end]
			ui.Row(c).Gap(6).Children(func() {
				for _, ch := range rowChars {
					banned := rules.IsBanned(ch.ID)
					label := fmt.Sprintf("%s [C%d • %s • HP%d]", ch.Name, ch.Cost, strings.ToUpper(ch.Attr[:1]), ch.HP)
					if banned {
						label = "🚫 " + ch.Name + " (BANNED)"
					}
					btn := ui.Button(c.Key(fmt.Sprintf("ch_%d", ch.ID)), label).Grow(1)
					if !a.banEditMode && banned {
						btn.Disabled(true)
					}
					if btn.Clicked() {
						if a.banEditMode && role != RoleGuest {
							rules.ToggleBan(ch.ID)
							a.session.UpdateRules(rules)
						} else if !banned {
							a.session.mu.Lock()
							target := &a.session.localTeam
							if role == RoleHotseat && a.editingP2Team {
								target = &a.session.hotseatP2
							}
							if len(*target) < rules.MaxPartySize {
								*target = append(*target, ch.ID)
								a.session.localReady = false
							}
							a.session.mu.Unlock()
						}
					}
				}
			})
		}
	})
}

func (a *LobbyApp) viewReplaysTab(c *ui.Context, t *ui.Theme, connected bool) {
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "Local Match Replays (Auto-Recorded)").FontSize(14).Bold()
			ui.Spacer(c)
			prevAuto := a.autoRecord
			ui.Checkbox(c.Key("auto_rec"), &a.autoRecord, "Auto-record every Hotseat & Online match")
			if a.autoRecord != prevAuto {
				a.session.SetAutoRecord(a.autoRecord)
			}
			if ui.Button(c.Key("save_rec_now"), "Save Current Match").Clicked() {
				if p, err := a.session.SaveCurrentReplay(); err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.replaysList = ListReplayFiles(DefaultReplaysDir())
					a.setBanner(false, "Saved replay: "+filepath.Base(p))
				}
			}
			if ui.Button(c.Key("refresh_replays"), "Refresh").Clicked() {
				a.replaysList = ListReplayFiles(DefaultReplaysDir())
			}
		})
		ui.Textf(c, "Replays folder: %s", DefaultReplaysDir()).FontSize(11).TextColor(t.TextMuted)
		ui.Divider(c)

		if len(a.replaysList) == 0 {
			ui.Text(c, "No replays saved yet. Play any Local Hotseat 2P or GekkoNet PvP match and it will be automatically recorded here!").FontSize(12).TextColor(t.TextMuted).Wrap()
		} else {
			for idx, rp := range a.replaysList {
				rep := rp
				ui.Row(c).Background(t.Background).Border(1, t.Border).Radius(8).Padding(10).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Badge(c, rep.Mode).Background(ui.Hex("#4f46e5")).TextColor(ui.Hex("#ffffff"))
							ui.Textf(c, "%s  vs  %s", rep.P1Name, rep.P2Name).FontSize(13).Bold()
							ui.Textf(c, "•  %s", rep.WinnerLabel()).FontSize(12).TextColor(ui.Hex("#22c55e"))
						})
						ui.Textf(c, "P1: %s   |   P2: %s", rep.RosterSummary(rep.P1Roster), rep.RosterSummary(rep.P2Roster)).FontSize(11).TextColor(t.TextMuted).Wrap()
						ui.Textf(c, "%s  •  %s  •  %d turns / %d rumbles / %d EX  •  %s",
							rep.RecordedAt, rep.Rules.PresetName, len(rep.Turns), len(rep.Rumbles), len(rep.ExEvents), filepath.Base(rep.FilePath)).FontSize(11).TextColor(t.TextMuted)
					})
					if ui.PrimaryButton(c.Key(fmt.Sprintf("watch_rep_%d", idx)), "Watch Replay").Clicked() {
						if err := a.session.PlayReplay(rep); err != nil {
							a.setBanner(true, "Watch Replay failed: "+err.Error())
						} else if !connected {
							p := parseIntOr(a.ipcPortInput, 27841)
							a.session.ipc.SetPort(p)
							if err := LaunchGameInstance(a.gameExeInput, p, a.allowMultiInst, a.forceJPText); err != nil {
								a.setBanner(true, "Replay armed, but failed to launch SBXtream.exe: "+err.Error())
							} else {
								a.setBanner(false, "Launching SBXtream.exe straight into Replay playback!")
							}
						} else {
							a.setBanner(false, fmt.Sprintf("Playing back replay: %s vs %s (%d turns)!", rep.P1Name, rep.P2Name, len(rep.Turns)))
						}
					}
					if ui.Button(c.Key(fmt.Sprintf("del_rep_%d", idx)), "Delete").Clicked() {
						if rep.FilePath != "" {
							_ = os.Remove(rep.FilePath)
							a.replaysList = ListReplayFiles(DefaultReplaysDir())
							a.setBanner(false, "Deleted replay "+filepath.Base(rep.FilePath))
						}
					}
				})
			}
		}
	})
}

func (a *LobbyApp) viewLogTab(c *ui.Context, t *ui.Theme, desyncs int, logs []LogEntry) {
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Lockstep Packet & Desync Monitor").FontSize(14).Bold().Grow(1)
			if desyncs == 0 {
				ui.Badge(c, "SYNC HEALTHY (0 desyncs)").Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
			} else {
				ui.Badge(c, fmt.Sprintf("⚠ %d DESYNCS DETECTED", desyncs)).Background(ui.Hex("#dc2626")).TextColor(ui.Hex("#ffffff"))
			}
		})
		ui.Divider(c)
		for i := len(logs) - 1; i >= 0; i-- {
			e := logs[i]
			col := t.TextMuted
			switch e.Kind {
			case "err":
				col = ui.Hex("#ef4444")
			case "warn":
				col = ui.Hex("#f59e0b")
			case "game":
				col = ui.Hex("#22c55e")
			case "net":
				col = ui.Hex("#60a5fa")
			case "chat":
				col = t.Text
			}
			ui.Textf(c, "[%s] [%s] %s", e.Time, strings.ToUpper(e.Kind), e.Text).FontSize(12).TextColor(col).Wrap()
		}
	})
}
