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
	tabBGM
	tabReplays
	tabLog
	tabTranslate
)

type LobbyApp struct {
	win         *mygo.Window
	session     *LobbySession
	i18n        *I18n
	configPath  string
	isSecondary bool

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
	editingP2Team bool // used in Hotseat / VS CPU mode
	useInGameTeam bool // in Hotseat / VS CPU mode, skip roster injection
	banEditMode   bool
	rosterFilter  string

	bannerIsErr bool
	bannerText  string

	autoRecordOnline bool
	autoRecordLocal  bool
	replaysList      []*ReplayFile

	// BGM selection & Custom BGM import state
	bgmFilter        string
	bgmCategory      int // 0=Official VS 28, 1=Bonus OST, 2=Custom Imported
	bgmImportPath    string
	bgmImportTitle   string
	localBGMOverride bool
	localBGMKey      string
	customBGMs       []BGMTrack

	// Translation Editor state
	transFilter string
	transDraft  map[string]*string
}

func NewLobbyApp(ipcPort int, gameExe, playerName string) *LobbyApp {
	cfg := DefaultLobbyConfig()
	if ipcPort >= 1024 && ipcPort <= 65535 {
		cfg.IPCPort = ipcPort
	}
	if gameExe != "" {
		cfg.GameExe = gameExe
	}
	if playerName != "" {
		cfg.PlayerName = playerName
	}
	return NewLobbyAppFromConfig(cfg)
}

func NewLobbyAppFromConfig(cfg LobbyConfig) *LobbyApp {
	if cfg.IPCPort < 1024 || cfg.IPCPort > 65535 {
		cfg.IPCPort = 27841
	}
	if cfg.UDPPort < 1024 || cfg.UDPPort > 65535 {
		cfg.UDPPort = 27850
	}
	app := &LobbyApp{
		i18n:             NewI18n(DefaultLocalesDir(), cfg.Language),
		configPath:       DefaultConfigPath(),
		gameExeInput:     cfg.GameExe,
		ipcPortInput:     strconv.Itoa(cfg.IPCPort),
		udpPortInput:     strconv.Itoa(cfg.UDPPort),
		allowMultiInst:   cfg.AllowMultiInst,
		forceJPText:      cfg.ForceJPText,
		autoRecordOnline: cfg.AutoRecordOnline,
		autoRecordLocal:  cfg.AutoRecordLocal,
		localBGMOverride: cfg.LocalBGMOverride,
		localBGMKey:      cfg.LocalBGMKey,
		playerNameIn:     cfg.PlayerName,
		hostPortInput:    fmt.Sprintf(":%d", cfg.UDPPort),
		joinAddrInput:    fmt.Sprintf("127.0.0.1:%d", cfg.UDPPort),
	}
	app.session = NewLobbySession(cfg.IPCPort, func() {
		if app.win != nil {
			app.win.Update(func() {
				app.syncRuleInputsFromSession()
				app.session.mu.Lock()
				udp := app.session.localUDPPort
				app.session.mu.Unlock()
				if udp >= 1024 && udp <= 65535 {
					app.udpPortInput = strconv.Itoa(udp)
				}
			})
		}
	})
	app.session.SetOnMatchLaunch(func() {
		p := parseIntOr(app.ipcPortInput, 27841)
		app.session.ipc.SetPort(p)
		_, hasW, hasG := DetectGameInstall(app.gameExeInput)
		if !hasW || !hasG {
			_ = InstallPvPDLLs(app.gameExeInput)
		}
		if err := LaunchGameInstance(app.gameExeInput, p, app.allowMultiInst, app.forceJPText); err != nil {
			app.session.AddLog("err", "Auto-launch SBXtream.exe failed: %v", err)
			if app.win != nil {
				app.win.Update(func() {
					app.setBanner(true, "Match launched, but failed to auto-start SBXtream.exe: "+err.Error())
				})
			}
		} else {
			app.session.AddLog("game", "Auto-launched SBXtream.exe (IPC :%d) — jumping straight into online match!", p)
		}
	})
	app.session.mu.Lock()
	app.session.rules = cfg.Rules
	if len(cfg.P1Team) > 0 {
		app.session.localTeam = append([]int(nil), cfg.P1Team...)
	}
	if len(cfg.P2Team) > 0 {
		app.session.hotseatP2 = append([]int(nil), cfg.P2Team...)
	}
	app.session.localUDPPort = cfg.UDPPort
	app.session.inputDelay = cfg.InputDelay
	app.session.netStats.DelayFrames = cfg.InputDelay
	app.session.autoRecordOnline = cfg.AutoRecordOnline
	app.session.autoRecordLocal = cfg.AutoRecordLocal
	app.session.localBGMOverride = cfg.LocalBGMOverride
	app.session.localBGMKey = cfg.LocalBGMKey
	app.session.mu.Unlock()

	app.syncRuleInputsFromSession()
	app.refreshTransDraft()
	app.replaysList = ListReplayFiles(DefaultReplaysDir())
	app.customBGMs = ListCustomBGMs(cfg.GameExe)
	return app
}

func (a *LobbyApp) saveConfig() {
	if a.session == nil || a.isSecondary {
		return
	}
	a.session.mu.Lock()
	cfg := LobbyConfig{
		GameExe:          a.gameExeInput,
		IPCPort:          parseIntOr(a.ipcPortInput, 27841),
		UDPPort:          a.session.localUDPPort,
		InputDelay:       a.session.inputDelay,
		PlayerName:       a.playerNameIn,
		Language:         a.i18n.Lang(),
		AllowMultiInst:   a.allowMultiInst,
		ForceJPText:      a.forceJPText,
		AutoRecordOnline: a.autoRecordOnline,
		AutoRecordLocal:  a.autoRecordLocal,
		LocalBGMOverride: a.localBGMOverride,
		LocalBGMKey:      a.localBGMKey,
		Rules:            a.session.rules,
		P1Team:           append([]int(nil), a.session.localTeam...),
		P2Team:           append([]int(nil), a.session.hotseatP2...),
	}
	a.session.mu.Unlock()
	_ = SaveLobbyConfig(a.configPath, cfg)
}

func (a *LobbyApp) refreshTransDraft() {
	keys := a.i18n.Keys()
	a.transDraft = make(map[string]*string, len(keys))
	for _, k := range keys {
		v := a.i18n.GetCurrent(k)
		a.transDraft[k] = &v
	}
}

func (a *LobbyApp) setLanguage(lang string) {
	a.i18n.SetLang(lang)
	a.refreshTransDraft()
	a.saveConfig()
}

func (a *LobbyApp) displayCharName(ch CharacterDef) string {
	key := fmt.Sprintf("char.%d", ch.ID)
	if v := a.i18n.GetCurrent(key); v != "" {
		return v
	}
	return ch.Name
}

func (a *LobbyApp) setBanner(isErr bool, msg string) {
	a.bannerIsErr = isErr
	a.bannerText = msg
}

func (a *LobbyApp) launchVsCPU(connected bool) {
	a.saveConfig()
	p := parseIntOr(a.ipcPortInput, 27841)
	a.session.ipc.SetPort(p)
	_, hasWinmm, hasGekko := DetectGameInstall(a.gameExeInput)
	if !hasWinmm || !hasGekko {
		_ = InstallPvPDLLs(a.gameExeInput)
	}
	if err := a.session.ArmVsCPU(!a.useInGameTeam); err != nil {
		a.setBanner(true, err.Error())
		return
	}
	if !connected {
		if err := LaunchGameInstance(a.gameExeInput, p, a.allowMultiInst, a.forceJPText); err != nil {
			a.setBanner(true, err.Error())
			return
		}
		a.setBanner(false, a.i18n.T("banner.vscpu_launched"))
		return
	}
	a.setBanner(false, a.i18n.T("banner.vscpu_armed"))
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
	a.saveConfig()
	a.setBanner(false, a.i18n.Tf("banner.rules_applied", r.SummaryLine()))
}

func (a *LobbyApp) view(c *ui.Context) {
	theme := *c.Theme().WithAccent(ui.Hex("#4f6ef7"))
	theme.Radius = 8
	c.SetTheme(&theme)
	t := c.Theme()
	tr := a.i18n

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
		// Top header + status badges + EN / 日本語 / 中文 switcher
		ui.Column(c).Background(t.Surface).Padding(10).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, tr.T("app.title")).FontSize(16).Bold()
					ui.Text(c, rules.SummaryLine()).FontSize(12).TextColor(t.TextMuted)
				})
				if connected {
					ui.Badge(c, tr.Tf("header.game_connected", pid)).Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
				} else {
					ui.Badge(c, tr.Tf("header.game_waiting", a.session.ipc.Port())).Background(ui.Hex("#d97706")).TextColor(ui.Hex("#ffffff"))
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
					ui.Badge(c, tr.Tf("header.ping_delay", pingVal, inputDelay)).Background(pingBg).TextColor(ui.Hex("#ffffff"))
				}
				switch role {
				case RoleHotseat:
					ui.Badge(c, tr.T("header.role_hotseat")).Background(t.Accent).TextColor(t.AccentText)
				case RoleHost:
					if peerConn {
						ui.Badge(c, tr.Tf("header.role_host_conn", peerName)).Background(ui.Hex("#2563eb")).TextColor(ui.Hex("#ffffff"))
					} else {
						ui.Badge(c, tr.Tf("header.role_hosting", listenAddr)).Background(ui.Hex("#6366f1")).TextColor(ui.Hex("#ffffff"))
					}
				case RoleGuest:
					if peerConn {
						ui.Badge(c, tr.Tf("header.role_guest_conn", peerName)).Background(ui.Hex("#9333ea")).TextColor(ui.Hex("#ffffff"))
					} else {
						ui.Badge(c, tr.T("header.role_guest_disc")).Background(ui.Hex("#dc2626")).TextColor(ui.Hex("#ffffff"))
					}
				}
			})

			// Tab bar + live language switcher
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				tabBtn := func(id int, label string) {
					if a.activeTab == id {
						ui.PrimaryButton(c.Key(fmt.Sprintf("tab_%d", id)), label)
					} else if ui.Button(c.Key(fmt.Sprintf("tab_%d", id)), label).Clicked() {
						a.activeTab = id
					}
				}
				tabBtn(tabLobby, tr.T("tab.lobby"))
				tabBtn(tabRules, tr.T("tab.rules"))
				tabBtn(tabTeams, tr.T("tab.teams"))
				if a.activeTab == tabBGM {
					ui.PrimaryButton(c.Key("tab_bgm"), tr.T("tab.bgm"))
				} else if ui.Button(c.Key("tab_bgm"), tr.T("tab.bgm")).Clicked() {
					a.activeTab = tabBGM
					a.customBGMs = ListCustomBGMs(a.gameExeInput)
				}
				if a.activeTab == tabReplays {
					ui.PrimaryButton(c.Key("tab_replays"), tr.Tf("tab.replays", len(a.replaysList)))
				} else if ui.Button(c.Key("tab_replays"), tr.Tf("tab.replays", len(a.replaysList))).Clicked() {
					a.activeTab = tabReplays
					a.replaysList = ListReplayFiles(DefaultReplaysDir())
				}
				tabBtn(tabLog, tr.Tf("tab.log", len(logs)))
				if a.activeTab == tabTranslate {
					ui.PrimaryButton(c.Key("tab_trans"), tr.T("tab.translate"))
				} else if ui.Button(c.Key("tab_trans"), tr.T("tab.translate")).Clicked() {
					a.activeTab = tabTranslate
					a.refreshTransDraft()
				}
				ui.Spacer(c)

				// Compact language switcher (EN / 日本語 / 中文)
				langBtn := func(code, label string) {
					if tr.Lang() == code {
						ui.PrimaryButton(c.Key("lang_"+code), label)
					} else if ui.Button(c.Key("lang_"+code), label).Clicked() {
						a.setLanguage(code)
					}
				}
				langBtn("en", "EN")
				langBtn("ja", "日本語")
				langBtn("zh", "中文")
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
		ui.Scroll(c).TrackScroll(&a.scroll).Grow(1).Padding(12).Gap(10).Children(func() {
			switch a.activeTab {
			case tabLobby:
				a.viewLobbyTab(c, t, connected, btlState, pvpMode, role, peerConn, peerName, listenAddr, rules, localReady, remoteReady, inMatch, netStats, inputDelay, localUDP, peerUDP, logs)
			case tabRules:
				a.viewRulesTab(c, t, role, rules)
			case tabTeams:
				a.viewTeamsTab(c, t, role, rules, localTeam, hotseatP2)
			case tabBGM:
				a.viewBGMTab(c, t, role, rules, connected)
			case tabReplays:
				a.viewReplaysTab(c, t, connected)
			case tabLog:
				a.viewLogTab(c, t, desyncs, logs)
			case tabTranslate:
				a.viewTranslateTab(c, t)
			}
		})

		// Footer status bar
		ui.Divider(c)
		ui.Row(c).Background(t.Surface).Padding(10).AlignItems(ui.Center).Gap(8).Children(func() {
			if role == RoleHotseat {
				btnLbl := tr.T("footer.start_hotseat")
				if a.useInGameTeam {
					btnLbl = tr.T("footer.arm_hotseat")
				}
				if ui.PrimaryButton(c.Key("arm_hotseat"), btnLbl).Clicked() {
					a.saveConfig()
					if err := a.session.ArmHotseat(!a.useInGameTeam); err != nil {
						a.setBanner(true, err.Error())
					} else if !connected {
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
				if ui.Button(c.Key("quick_vscpu_footer"), tr.T("footer.launch_vscpu")).Clicked() {
					a.launchVsCPU(connected)
				}
			} else {
				lbl := tr.T("footer.ready_lock")
				if localReady {
					lbl = tr.T("footer.unready")
				}
				if ui.PrimaryButton(c.Key("toggle_ready"), lbl).Disabled(!peerConn).Clicked() {
					a.saveConfig()
					if err := a.session.ToggleReady(); err != nil {
						a.setBanner(true, err.Error())
					} else {
						a.setBanner(false, "Ready status updated. Once both are Ready, both games jump straight into battle!")
					}
				}
			}
			if ui.Button(c.Key("disarm_pvp"), tr.T("footer.disarm")).Disabled(!connected).Clicked() {
				a.session.Disarm()
				a.setBanner(false, tr.T("banner.disarmed"))
			}
			ui.Spacer(c)
			ui.Text(c, tr.Tf("header.score", winsP1, winsP2, draws)).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, tr.Tf("footer.status_fmt", btlState, pvpMode, desyncs)).FontSize(11).TextColor(t.TextMuted)
		})
	})
}

func (a *LobbyApp) viewLobbyTab(
	c *ui.Context, t *ui.Theme,
	connected bool, btlState, pvpMode int,
	role NetRole, peerConn bool, peerName, listenAddr string,
	rules CustomRules,
	localReady, remoteReady, inMatch bool,
	netStats NetStats, inputDelay, localUDP, peerUDP int,
	logs []LogEntry,
) {
	tr := a.i18n

	// Card 1: Local SBXtream.exe Bridge, Launcher & VS CPU Shortcut
	edition, hasWinmm, hasGekko := DetectGameInstall(a.gameExeInput)
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(12).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("lobby.bridge_title")).FontSize(14).Bold()
			ui.Spacer(c)
			edBg := ui.Hex("#334155")
			if edition == "JP 1.19 Original" {
				edBg = ui.Hex("#0284c7")
			} else if edition == "EN 1.19 Patched" {
				edBg = ui.Hex("#4f46e5")
			}
			ui.Badge(c, edition).Background(edBg).TextColor(ui.Hex("#ffffff"))
			if hasWinmm && hasGekko {
				ui.Badge(c, tr.T("lobby.dlls_ready")).Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
			} else if edition != "Not found" {
				if ui.Button(c.Key("install_dlls"), tr.T("lobby.install_dlls")).Clicked() {
					if err := InstallPvPDLLs(a.gameExeInput); err != nil {
						a.setBanner(true, "Install PvP DLLs failed: "+err.Error())
					} else {
						a.setBanner(false, "Installed winmm.dll + GekkoNet.dll into "+edition+" folder! Ready to launch.")
					}
				}
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("lobby.exe_label")).FontSize(12)
			ui.TextInput(c.Key("exe_path"), &a.gameExeInput).Grow(1).Placeholder(tr.T("lobby.exe_placeholder"))
			ui.Text(c, tr.T("lobby.ipc_port")).FontSize(12)
			inp := ui.TextInput(c.Key("ipc_port"), &a.ipcPortInput).Width(74)
			if inp.Submitted() {
				if p := parseIntOr(a.ipcPortInput, 27841); p >= 1024 && p <= 65535 {
					a.session.ipc.SetPort(p)
					a.saveConfig()
					a.setBanner(false, fmt.Sprintf("Switched local game IPC port to 127.0.0.1:%d", p))
				}
			}
			launchLbl := tr.T("lobby.launch_battle")
			if role == RoleHotseat && a.useInGameTeam {
				launchLbl = tr.T("lobby.launch_game")
			}
			if ui.Button(c.Key("launch_game"), launchLbl).Clicked() {
				a.saveConfig()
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
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if ui.PrimaryButton(c.Key("quick_vscpu_btn"), tr.T("footer.launch_vscpu")).Clicked() {
				a.launchVsCPU(connected)
			}
			if ui.Button(c.Key("create_vscpu_bat"), tr.T("lobby.create_vscpu_shortcut")).Clicked() {
				a.saveConfig()
				batPath, err := CreateVsCpuShortcut("")
				if err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.setBanner(false, tr.Tf("banner.shortcut_created", batPath))
				}
			}
			ui.Spacer(c)
			ui.Text(c, tr.T("lobby.cpu_difficulty")).FontSize(12).Bold()
			for d := 0; d < 4; d++ {
				lbl := tr.T(fmt.Sprintf("cpu.short_%d", d))
				if rules.CpuDifficulty == d {
					ui.PrimaryButton(c.Key(fmt.Sprintf("lobby_cpu_diff_%d", d)), lbl)
				} else if ui.Button(c.Key(fmt.Sprintf("lobby_cpu_diff_%d", d)), lbl).Clicked() {
					rules.CpuDifficulty = d
					a.session.UpdateRules(rules)
					a.saveConfig()
				}
			}
		})
		ui.Text(c, tr.T(fmt.Sprintf("cpu.diff_%d", rules.CpuDifficulty))).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
			if ui.Checkbox(c.Key("multi_inst"), &a.allowMultiInst, tr.T("lobby.allow_multi")).Changed() {
				a.saveConfig()
			}
			if ui.Checkbox(c.Key("force_jp"), &a.forceJPText, tr.T("lobby.force_jp")).Changed() {
				a.saveConfig()
			}
			if role == RoleHotseat {
				ui.Checkbox(c.Key("ingame_pick"), &a.useInGameTeam, tr.T("lobby.hotseat_ingame_pick"))
			}
		})
	})

	// Card 2: Mode Selection & Automatic Radmin VPN / LAN Room Browser
	a.session.SetEditionLabel(edition)
	rooms := a.session.DiscoveredRooms()
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("lobby.mode_title")).FontSize(14).Bold()
			ui.Spacer(c)
			ui.Checkbox(c.Key("show_manual_ip"), &a.showManualIP, tr.T("lobby.manual_ip"))
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("lobby.your_name")).FontSize(12)
			ui.TextInput(c.Key("player_name"), &a.playerNameIn).Width(170)
			if ui.PrimaryButton(c.Key("btn_host"), tr.T("lobby.host_room")).Clicked() {
				a.saveConfig()
				if err := a.session.Host(a.hostPortInput, a.playerNameIn); err != nil {
					a.setBanner(true, "Host failed: "+err.Error())
				} else {
					a.setBanner(false, "Room is live! Broadcasting automatically to everyone on your Radmin VPN / LAN.")
				}
			}
			if ui.Button(c.Key("mode_hotseat"), tr.T("lobby.local_hotseat")).Clicked() {
				a.session.DisconnectPeer()
				a.session.mu.Lock()
				a.session.role = RoleHotseat
				a.session.mu.Unlock()
				a.setBanner(false, "Switched to Local Hotseat 2P mode.")
			}
			if peerConn || role != RoleHotseat {
				if ui.Button(c.Key("disconnect_peer"), tr.T("lobby.leave_stop")).Clicked() {
					a.session.DisconnectPeer()
				}
			}
		})

		// Auto-discovered Radmin VPN / LAN Rooms list (zero IP typing!)
		ui.Column(c).Background(t.Background).Radius(8).Padding(10).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, tr.Tf("lobby.open_rooms", len(rooms))).FontSize(12).Bold()
				ui.Spacer(c)
				if role == RoleHost && !peerConn {
					ui.Badge(c, tr.T("lobby.broadcasting")).Background(ui.Hex("#2563eb")).TextColor(ui.Hex("#ffffff"))
				}
			})
			if len(rooms) == 0 {
				ui.Text(c, tr.T("lobby.no_rooms")).FontSize(11).TextColor(t.TextMuted).Wrap()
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
							ui.Badge(c, tr.T("lobby.in_match")).Background(ui.Hex("#64748b")).TextColor(ui.Hex("#ffffff"))
						} else if ui.PrimaryButton(c.Key(fmt.Sprintf("join_room_%d_%s", idx, room.RoomID)), tr.T("lobby.join_room")).Disabled(peerConn).Clicked() {
							a.saveConfig()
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
				ui.Text(c, tr.T("lobby.host_port")).FontSize(12)
				ui.TextInput(c.Key("host_addr"), &a.hostPortInput).Width(100).Placeholder(":27850")
				ui.Spacer(c)
				ui.Text(c, tr.T("lobby.direct_ip")).FontSize(12)
				ui.TextInput(c.Key("join_addr"), &a.joinAddrInput).Width(160).Placeholder("26.x.x.x:27850")
				if ui.Button(c.Key("btn_join_manual"), tr.T("lobby.connect_direct")).Clicked() {
					a.saveConfig()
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
				lStr := tr.T("lobby.not_ready")
				if localReady {
					lStr = tr.T("lobby.ready_check")
				}
				rStr := tr.T("lobby.waiting_peer")
				if peerConn {
					if remoteReady {
						rStr = peerName + ": " + tr.T("lobby.ready_check")
					} else {
						rStr = tr.Tf("lobby.picking_team", peerName)
					}
				}
				ui.Text(c, tr.Tf("lobby.you_peer_fmt", lStr, rStr)).FontSize(12).Bold()
				if inMatch {
					ui.Badge(c, tr.T("lobby.match_launched")).Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
				}
			})
		}

		// GekkoNet UDP Transport & Live Ping / Delay Telemetry
		ui.Divider(c)
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, tr.T("lobby.udp_port")).FontSize(12).Bold()
			udpIn := ui.TextInput(c.Key("udp_port"), &a.udpPortInput).Width(74)
			if udpIn.Submitted() || ui.Button(c.Key("apply_udp"), tr.T("lobby.set")).Clicked() {
				if p := parseIntOr(a.udpPortInput, localUDP); p >= 1024 && p <= 65535 {
					a.session.SetLocalUDPPort(p)
					a.saveConfig()
					a.setBanner(false, fmt.Sprintf("Set GekkoNet local UDP port to %d.", p))
				}
			}
			ui.Text(c, tr.Tf("lobby.active_peer_udp", localUDP, peerUDP)).FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Text(c, tr.T("lobby.input_delay")).FontSize(12).Bold()
			if ui.Button(c.Key("delay_dec"), "−").Disabled(inputDelay <= 0).Clicked() {
				a.session.SetInputDelay(inputDelay - 1)
				a.saveConfig()
			}
			ui.Textf(c, "%df", inputDelay).FontSize(13).Bold()
			if ui.Button(c.Key("delay_inc"), "+").Disabled(inputDelay >= 15).Clicked() {
				a.session.SetInputDelay(inputDelay + 1)
				a.saveConfig()
			}
			ui.Text(c, tr.T("lobby.ingame_delay_hint")).FontSize(11).TextColor(t.TextMuted)
		})

		ui.Row(c).Background(t.Background).Radius(6).Padding(8).AlignItems(ui.Center).Gap(14).Children(func() {
			statusTxt := tr.T("lobby.net_idle")
			statusCol := t.TextMuted
			if netStats.Desynced {
				statusTxt = tr.T("lobby.net_desync")
				statusCol = ui.Hex("#ef4444")
			} else if netStats.GekkoActive && netStats.Connected {
				statusTxt = tr.T("lobby.net_connected")
				statusCol = ui.Hex("#22c55e")
			} else if netStats.GekkoActive {
				statusTxt = tr.Tf("lobby.net_syncing", netStats.SyncCur, max(1, netStats.SyncMax))
				statusCol = ui.Hex("#38bdf8")
			} else if peerConn {
				statusTxt = tr.T("lobby.net_peer_conn")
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

		ui.Text(c, tr.T("lobby.howto")).FontSize(11).TextColor(t.TextMuted).Wrap()
	})

	// Card 3: Quick Chat & Recent Events
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Text(c, tr.T("lobby.chat_title")).FontSize(14).Bold()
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
				inp := ui.TextInput(c.Key("chat_in"), &a.chatInput).Grow(1).Placeholder(tr.T("lobby.chat_placeholder"))
				if inp.Submitted() || ui.Button(c.Key("chat_send"), tr.T("lobby.send")).Clicked() {
					a.session.SendChat(a.chatInput)
					a.chatInput = ""
				}
			})
		}
	})
}

func (a *LobbyApp) viewRulesTab(c *ui.Context, t *ui.Theme, role NetRole, rules CustomRules) {
	tr := a.i18n
	readOnly := role == RoleGuest
	if readOnly {
		ui.Text(c, tr.T("rules.guest_readonly")).FontSize(12).TextColor(ui.Hex("#f59e0b"))
	}

	// Presets card
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(12).Gap(8).Children(func() {
		ui.Text(c, tr.T("rules.presets_title")).FontSize(14).Bold()
		presets := RulePresets()
		for rowStart := 0; rowStart < len(presets); rowStart += 4 {
			rowEnd := rowStart + 4
			if rowEnd > len(presets) {
				rowEnd = len(presets)
			}
			ui.Row(c).Gap(6).Children(func() {
				for i := rowStart; i < rowEnd; i++ {
					p := presets[i]
					if ui.Button(c.Key(fmt.Sprintf("preset_%d", i)), p.PresetName).Disabled(readOnly).Clicked() {
						p.CpuDifficulty = rules.CpuDifficulty
						a.session.UpdateRules(p)
						a.syncRuleInputsFromSession()
						a.saveConfig()
						a.setBanner(false, tr.Tf("banner.preset_loaded", p.PresetName))
					}
				}
			})
		}
	})

	// Stage, Balance Profile, Party & Time
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Text(c, tr.T("rules.stage_section")).FontSize(14).Bold()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.T("rules.stage")).FontSize(12)
			for i, name := range StageNames {
				short := strings.Split(name, " (")[0]
				if rules.Stage == i {
					ui.PrimaryButton(c.Key(fmt.Sprintf("st_%d", i)), short).Disabled(readOnly)
				} else if ui.Button(c.Key(fmt.Sprintf("st_%d", i)), short).Disabled(readOnly).Clicked() {
					rules.Stage = i
					rules.PresetName = "Custom"
					a.session.UpdateRules(rules)
					a.saveConfig()
				}
			}
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.T("bgm.rules_quick")).FontSize(12)
			activeBGMName := ResolveBGMDisplayName(rules.BGM, rules.BGMKey, a.customBGMs)
			if a.localBGMOverride && a.localBGMKey != "" {
				activeBGMName = ResolveBGMDisplayName(rules.BGM, a.localBGMKey, a.customBGMs)
			}
			ui.Badge(c, activeBGMName).Background(ui.Hex("#0369a1")).TextColor(ui.Hex("#ffffff"))
			if ui.Button(c.Key("rules_bgm_prev"), "◀").Disabled(readOnly).Clicked() {
				next := rules.BGM - 1
				if next < 0 {
					next = len(BuiltinVSCPUBGMKeys) - 1
				}
				rules.BGM = next
				rules.BGMKey = ""
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
			if ui.Button(c.Key("rules_bgm_next"), "▶").Disabled(readOnly).Clicked() {
				next := (rules.BGM + 1) % len(BuiltinVSCPUBGMKeys)
				rules.BGM = next
				rules.BGMKey = ""
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
			if ui.Button(c.Key("rules_bgm_rand"), tr.T("bgm.random")).Disabled(readOnly).Clicked() {
				rules.BGM = BGMIndexRandom
				rules.BGMKey = ""
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
			ui.Spacer(c)
			if ui.Button(c.Key("rules_open_bgm"), tr.T("bgm.open_tab")).Clicked() {
				a.activeTab = tabBGM
				a.customBGMs = ListCustomBGMs(a.gameExeInput)
			}
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.T("rules.balance_profile")).FontSize(12)
			if rules.BalanceProfile == "vs" {
				ui.PrimaryButton(c.Key("prof_vs"), "VS Balanced (_対戦)").Disabled(readOnly)
			} else if ui.Button(c.Key("prof_vs"), "VS Balanced (_対戦)").Disabled(readOnly).Clicked() {
				rules.BalanceProfile = "vs"
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
			if rules.BalanceProfile == "sb" {
				ui.PrimaryButton(c.Key("prof_sb"), "Starlit Brave (_SB)").Disabled(readOnly)
			} else if ui.Button(c.Key("prof_sb"), "Starlit Brave (_SB)").Disabled(readOnly).Clicked() {
				rules.BalanceProfile = "sb"
				a.session.UpdateRules(rules)
				a.saveConfig()
			}

			ui.Spacer(c)
			ui.Text(c, tr.T("rules.party_size")).FontSize(12)
			for sz := 1; sz <= 5; sz++ {
				lbl := fmt.Sprintf("%dv%d", sz, sz)
				if rules.MaxPartySize == sz {
					ui.PrimaryButton(c.Key(fmt.Sprintf("sz_%d", sz)), lbl).Disabled(readOnly)
				} else if ui.Button(c.Key(fmt.Sprintf("sz_%d", sz)), lbl).Disabled(readOnly).Clicked() {
					rules.MaxPartySize = sz
					a.session.UpdateRules(rules)
					a.saveConfig()
				}
			}
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.T("rules.time_limit")).FontSize(12)
			for _, tp := range TimePresets {
				if rules.TimeVal == tp.Value {
					ui.PrimaryButton(c.Key(fmt.Sprintf("tm_%d", tp.Value)), tp.Label).Disabled(readOnly)
				} else if ui.Button(c.Key(fmt.Sprintf("tm_%d", tp.Value)), tp.Label).Disabled(readOnly).Clicked() {
					rules.TimeVal = tp.Value
					a.customTimeIn = "0"
					a.session.UpdateRules(rules)
					a.saveConfig()
				}
			}
			ui.Spacer(c)
			ui.Text(c, tr.T("lobby.cpu_difficulty")).FontSize(12)
			for d := 0; d < 4; d++ {
				lbl := tr.T(fmt.Sprintf("cpu.short_%d", d))
				if rules.CpuDifficulty == d {
					ui.PrimaryButton(c.Key(fmt.Sprintf("rules_cpu_diff_%d", d)), lbl).Disabled(readOnly)
				} else if ui.Button(c.Key(fmt.Sprintf("rules_cpu_diff_%d", d)), lbl).Disabled(readOnly).Clicked() {
					rules.CpuDifficulty = d
					a.session.UpdateRules(rules)
					a.saveConfig()
				}
			}
		})

		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			noUn := rules.NoUnion != 0
			if ui.Checkbox(c.Key("no_union"), &noUn, tr.T("rules.disable_unison")).Disabled(readOnly).Changed() {
				if noUn {
					rules.NoUnion = 1
				} else {
					rules.NoUnion = 0
				}
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
			noEx := rules.GodBorder == 0
			if ui.Checkbox(c.Key("no_ex"), &noEx, tr.T("rules.disable_ex")).Disabled(readOnly).Changed() {
				if noEx {
					rules.GodBorder = 0
				} else {
					rules.GodBorder = -1
				}
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
			mir := rules.AllowMirrors
			if ui.Checkbox(c.Key("allow_mir"), &mir, tr.T("rules.allow_mirrors")).Disabled(readOnly).Changed() {
				rules.AllowMirrors = mir
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
			dup := rules.AllowDupes
			if ui.Checkbox(c.Key("allow_dup"), &dup, tr.T("rules.allow_dupes")).Disabled(readOnly).Changed() {
				rules.AllowDupes = dup
				a.session.UpdateRules(rules)
				a.saveConfig()
			}
		})
	})

	// Fine-grained Numeric Overrides
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Text(c, tr.T("rules.overrides_title")).FontSize(14).Bold()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.T("rules.cost_cap")).FontSize(12)
			ui.TextInput(c.Key("in_cost"), &a.maxCostIn).Width(60).Disabled(readOnly)
			ui.Text(c, tr.T("rules.p1_hp")).FontSize(12)
			ui.TextInput(c.Key("in_p1hp"), &a.p1HPIn).Width(75).Disabled(readOnly)
			ui.Text(c, tr.T("rules.p2_hp")).FontSize(12)
			ui.TextInput(c.Key("in_p2hp"), &a.p2HPIn).Width(75).Disabled(readOnly)
			ui.Text(c, tr.T("rules.p1_ex")).FontSize(12)
			ui.TextInput(c.Key("in_p1ep"), &a.p1EPIn).Width(60).Disabled(readOnly)
			ui.Text(c, tr.T("rules.p2_ex")).FontSize(12)
			ui.TextInput(c.Key("in_p2ep"), &a.p2EPIn).Width(60).Disabled(readOnly)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.T("rules.single_pct")).FontSize(12)
			ui.TextInput(c.Key("in_atk"), &a.atkPerIn).Width(58).Disabled(readOnly)
			ui.Text(c, tr.T("rules.unison_pct")).FontSize(12)
			ui.TextInput(c.Key("in_uni"), &a.unisonPerIn).Width(58).Disabled(readOnly)
			ui.Text(c, tr.T("rules.assist_pct")).FontSize(12)
			ui.TextInput(c.Key("in_ast"), &a.assistPerIn).Width(58).Disabled(readOnly)
			ui.Text(c, tr.T("rules.rumble_pct")).FontSize(12)
			ui.TextInput(c.Key("in_rmb"), &a.rumblePerIn).Width(58).Disabled(readOnly)
			ui.Text(c, tr.T("rules.ex_pct")).FontSize(12)
			ui.TextInput(c.Key("in_exp"), &a.exPerIn).Width(58).Disabled(readOnly)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr.T("rules.stun_frames")).FontSize(12)
			ui.TextInput(c.Key("in_stun"), &a.stunFrameIn).Width(60).Disabled(readOnly)
			ui.Text(c, tr.T("rules.timeline_speed")).FontSize(12)
			ui.TextInput(c.Key("in_spd"), &a.moveSpeedIn).Width(60).Disabled(readOnly)
			ui.Text(c, tr.T("rules.shield_break")).FontSize(12)
			ui.TextInput(c.Key("in_shd"), &a.shieldBrkIn).Width(60).Disabled(readOnly)
			ui.Text(c, tr.T("rules.custom_maxframe")).FontSize(12)
			ui.TextInput(c.Key("in_ctm"), &a.customTimeIn).Width(70).Disabled(readOnly)
			ui.Spacer(c)
			if ui.PrimaryButton(c.Key("apply_rules"), tr.T("rules.apply_sync")).Disabled(readOnly).Clicked() {
				a.applyRuleInputs()
			}
		})
	})
}

func (a *LobbyApp) viewTeamsTab(c *ui.Context, t *ui.Theme, role NetRole, rules CustomRules, localTeam, hotseatP2 []int) {
	tr := a.i18n
	activeTeam := localTeam
	teamTitle := tr.T("teams.your_p1")
	if role == RoleGuest {
		teamTitle = tr.T("teams.your_p2")
	} else if role == RoleHotseat && a.editingP2Team {
		activeTeam = hotseatP2
		teamTitle = tr.T("teams.hotseat_p2")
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
			ui.Badge(c, tr.Tf("teams.slots_cost", len(activeTeam), rules.MaxPartySize, cost, capStr)).
				Background(badgeBg).TextColor(ui.Hex("#ffffff"))
			ui.Spacer(c)
			if role == RoleHotseat {
				if ui.Button(c.Key("switch_p1p2"), tr.T("teams.switch_p1p2")).Clicked() {
					a.editingP2Team = !a.editingP2Team
				}
			}
			if role != RoleGuest {
				ui.Checkbox(c.Key("ban_mode"), &a.banEditMode, tr.T("teams.banlist_mode"))
			}
			if ui.Button(c.Key("clear_team"), tr.T("teams.clear_team")).Clicked() {
				a.session.mu.Lock()
				if role == RoleHotseat && a.editingP2Team {
					a.session.hotseatP2 = nil
				} else {
					a.session.localTeam = nil
					a.session.localReady = false
				}
				a.session.mu.Unlock()
				a.saveConfig()
			}
		})

		if valErr != nil {
			ui.Text(c, "⚠ "+valErr.Error()).FontSize(12).TextColor(ui.Hex("#ef4444"))
		}

		ui.Row(c).Gap(6).Children(func() {
			if len(activeTeam) == 0 {
				ui.Text(c, tr.T("teams.click_to_add")).FontSize(12).TextColor(t.TextMuted)
			}
			for idx, id := range activeTeam {
				ch, _ := FindCharacterByID(id)
				lbl := fmt.Sprintf("%s (C%d) ×", a.displayCharName(ch), ch.Cost)
				if ui.Button(c.Key(fmt.Sprintf("slot_%d_%d", idx, id)), lbl).Clicked() {
					a.session.mu.Lock()
					if role == RoleHotseat && a.editingP2Team {
						a.session.hotseatP2 = append(a.session.hotseatP2[:idx], a.session.hotseatP2[idx+1:]...)
					} else {
						a.session.localTeam = append(a.session.localTeam[:idx], a.session.localTeam[idx+1:]...)
						a.session.localReady = false
					}
					a.session.mu.Unlock()
					a.saveConfig()
				}
			}
		})
	})

	// Roster Picker / Banlist Grid
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			title := tr.T("teams.roster_title")
			if a.banEditMode {
				title = tr.T("teams.banlist_title")
			}
			ui.Text(c, title).FontSize(14).Bold()
			ui.Spacer(c)
			ui.TextInput(c.Key("roster_filter"), &a.rosterFilter).Width(200).Placeholder(tr.T("teams.filter_placeholder"))
		})

		filt := strings.ToLower(strings.TrimSpace(a.rosterFilter))
		var visible []CharacterDef
		for _, ch := range AllCharacters {
			disp := a.displayCharName(ch)
			if filt == "" ||
				strings.Contains(strings.ToLower(ch.Name), filt) ||
				strings.Contains(strings.ToLower(disp), filt) ||
				strings.Contains(ch.Attr, filt) {
				visible = append(visible, ch)
			}
		}

		// Render in rows of 4 for wide window layout
		for i := 0; i < len(visible); i += 4 {
			end := i + 4
			if end > len(visible) {
				end = len(visible)
			}
			rowChars := visible[i:end]
			ui.Row(c).Gap(6).Children(func() {
				for _, ch := range rowChars {
					banned := rules.IsBanned(ch.ID)
					dispName := a.displayCharName(ch)
					label := fmt.Sprintf("%s [C%d • %s • HP%d]", dispName, ch.Cost, strings.ToUpper(ch.Attr[:1]), ch.HP)
					if banned {
						label = "🚫 " + dispName + " (" + tr.T("teams.banned_tag") + ")"
					}
					btn := ui.Button(c.Key(fmt.Sprintf("ch_%d", ch.ID)), label).Grow(1)
					if !a.banEditMode && banned {
						btn.Disabled(true)
					}
					if btn.Clicked() {
						if a.banEditMode && role != RoleGuest {
							rules.ToggleBan(ch.ID)
							a.session.UpdateRules(rules)
							a.saveConfig()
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
							a.saveConfig()
						}
					}
				}
			})
		}
	})
}

func (a *LobbyApp) viewReplaysTab(c *ui.Context, t *ui.Theme, connected bool) {
	tr := a.i18n
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, tr.T("replays.title")).FontSize(14).Bold()
			ui.Spacer(c)
			if ui.Button(c.Key("save_rec_now"), tr.T("replays.save_current")).Clicked() {
				if p, err := a.session.SaveCurrentReplay(); err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.replaysList = ListReplayFiles(DefaultReplaysDir())
					a.setBanner(false, "Saved replay: "+filepath.Base(p))
				}
			}
			if ui.Button(c.Key("refresh_replays"), tr.T("replays.refresh")).Clicked() {
				a.replaysList = ListReplayFiles(DefaultReplaysDir())
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(16).Children(func() {
			if ui.Checkbox(c.Key("auto_rec_online"), &a.autoRecordOnline, tr.T("replays.auto_online")).Changed() {
				a.session.SetAutoRecordOnline(a.autoRecordOnline)
				a.saveConfig()
			}
			if ui.Checkbox(c.Key("auto_rec_local"), &a.autoRecordLocal, tr.T("replays.auto_local")).Changed() {
				a.session.SetAutoRecordLocal(a.autoRecordLocal)
				a.saveConfig()
			}
		})
		ui.Text(c, tr.Tf("replays.folder", DefaultReplaysDir())).FontSize(11).TextColor(t.TextMuted)
		ui.Divider(c)

		if len(a.replaysList) == 0 {
			ui.Text(c, tr.T("replays.empty")).FontSize(12).TextColor(t.TextMuted).Wrap()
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
						ui.Text(c, tr.Tf("replays.meta_fmt",
							rep.RecordedAt, rep.Rules.PresetName, len(rep.Turns), len(rep.Rumbles), len(rep.ExEvents), filepath.Base(rep.FilePath))).FontSize(11).TextColor(t.TextMuted)
					})
					if ui.PrimaryButton(c.Key(fmt.Sprintf("watch_rep_%d", idx)), tr.T("replays.watch")).Clicked() {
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
					if ui.Button(c.Key(fmt.Sprintf("del_rep_%d", idx)), tr.T("replays.delete")).Clicked() {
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
	tr := a.i18n
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("log.title")).FontSize(14).Bold().Grow(1)
			if desyncs == 0 {
				ui.Badge(c, tr.T("log.sync_healthy")).Background(ui.Hex("#16a34a")).TextColor(ui.Hex("#ffffff"))
			} else {
				ui.Badge(c, tr.Tf("log.desyncs_detected", desyncs)).Background(ui.Hex("#dc2626")).TextColor(ui.Hex("#ffffff"))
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

func (a *LobbyApp) viewTranslateTab(c *ui.Context, t *ui.Theme) {
	tr := a.i18n
	lang := tr.Lang()
	filePath := tr.LocaleFilePath(lang)

	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("trans.title")).FontSize(14).Bold()
			ui.Spacer(c)
			if ui.PrimaryButton(c.Key("trans_save"), tr.T("trans.save")).Clicked() {
				for k, ptr := range a.transDraft {
					if ptr != nil {
						tr.SetValue(k, *ptr)
					}
				}
				if err := tr.SaveCurrent(); err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.setBanner(false, tr.Tf("banner.trans_saved", filePath))
				}
			}
			if ui.Button(c.Key("trans_reload"), tr.T("trans.reload")).Clicked() {
				if err := tr.ReloadCurrent(); err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.refreshTransDraft()
					a.setBanner(false, tr.Tf("banner.trans_reloaded", filePath))
				}
			}
			if ui.Button(c.Key("trans_reset"), tr.T("trans.reset")).Clicked() {
				if err := tr.ResetCurrentToBuiltin(); err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.refreshTransDraft()
					a.setBanner(false, tr.Tf("banner.trans_reset", lang))
				}
			}
		})

		ui.Text(c, tr.Tf("trans.subtitle", lang)).FontSize(12).TextColor(t.TextMuted).Wrap()
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.Tf("trans.file_path", filePath)).FontSize(11).TextColor(t.TextMuted).Grow(1)
			ui.TextInput(c.Key("trans_filter"), &a.transFilter).Width(220).Placeholder(tr.T("trans.filter_placeholder"))
		})
		ui.Divider(c)

		ui.Row(c).Gap(10).Children(func() {
			ui.Text(c, tr.T("trans.col_key")).FontSize(11).Bold().TextColor(t.TextMuted).Width(310)
			ui.Text(c, tr.Tf("trans.col_val", strings.ToUpper(lang))).FontSize(11).Bold().TextColor(t.TextMuted).Grow(1)
		})

		filt := strings.ToLower(strings.TrimSpace(a.transFilter))
		for _, key := range tr.Keys() {
			ptr, ok := a.transDraft[key]
			if !ok || ptr == nil {
				v := tr.GetCurrent(key)
				ptr = &v
				a.transDraft[key] = ptr
			}
			enRef := tr.GetBuiltinEN(key)
			if filt != "" &&
				!strings.Contains(strings.ToLower(key), filt) &&
				!strings.Contains(strings.ToLower(enRef), filt) &&
				!strings.Contains(strings.ToLower(*ptr), filt) {
				continue
			}
			k := key
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Width(310).Gap(1).Children(func() {
					ui.Text(c, k).FontSize(11).Bold()
					if lang != "en" {
						ui.Text(c, enRef).FontSize(10).TextColor(t.TextMuted).Wrap()
					}
				})
				prev := *ptr
				ui.TextInput(c.Key("tr_"+lang+"_"+k), ptr).Grow(1)
				if *ptr != prev {
					tr.SetValue(k, *ptr)
				}
			})
		}
	})
}

func (a *LobbyApp) selectBGMTrack(role NetRole, rules CustomRules, track BGMTrack) {
	tr := a.i18n
	readOnly := role == RoleGuest
	if readOnly || a.localBGMOverride {
		a.localBGMOverride = true
		a.localBGMKey = track.Key
		a.session.SetLocalBGMOverride(true, track.Key)
		a.saveConfig()
		a.setBanner(false, tr.Tf("banner.bgm_selected", track.Name))
		return
	}
	if track.VSIndex >= 0 && track.VSIndex < len(BuiltinVSCPUBGMKeys) {
		rules.BGM = track.VSIndex
		rules.BGMKey = ""
	} else {
		if rules.BGM < 0 || rules.BGM >= len(BuiltinVSCPUBGMKeys) {
			rules.BGM = 0 // safe built-in fallback if peer lacks custom track
		}
		rules.BGMKey = track.Key
	}
	a.session.UpdateRules(rules)
	a.saveConfig()
	a.setBanner(false, tr.Tf("banner.bgm_selected", track.Name))
}

func (a *LobbyApp) viewBGMTab(c *ui.Context, t *ui.Theme, role NetRole, rules CustomRules, connected bool) {
	tr := a.i18n
	readOnly := role == RoleGuest
	nowPlaying := a.session.NowPlayingBGM()

	activeKey := ResolveEngineBGMKey(rules.BGM, rules.BGMKey)
	activeDisplay := ResolveBGMDisplayName(rules.BGM, rules.BGMKey, a.customBGMs)
	if a.localBGMOverride && a.localBGMKey != "" {
		activeKey = a.localBGMKey
		activeDisplay = ResolveBGMDisplayName(rules.BGM, a.localBGMKey, a.customBGMs)
	}

	// Card 1: Active BGM & Live Switcher
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("bgm.title")).FontSize(14).Bold()
			ui.Spacer(c)
			if ui.Button(c.Key("bgm_random"), tr.T("bgm.random")).Disabled(readOnly && !a.localBGMOverride).Clicked() {
				if a.localBGMOverride {
					a.localBGMOverride = false
					a.localBGMKey = ""
					a.session.SetLocalBGMOverride(false, "")
				}
				if !readOnly {
					rules.BGM = BGMIndexRandom
					rules.BGMKey = ""
					a.session.UpdateRules(rules)
				}
				a.saveConfig()
				a.setBanner(false, tr.Tf("banner.bgm_selected", tr.T("bgm.random")))
			}
			canPlayNow := connected && activeKey != ""
			if ui.PrimaryButton(c.Key("bgm_play_active"), tr.T("bgm.play_now")).Disabled(!canPlayNow).Clicked() {
				if err := a.session.PlayBGMLive(activeKey); err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.setBanner(false, tr.Tf("banner.bgm_live", activeDisplay))
				}
			}
		})

		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, tr.T("bgm.active_label")).FontSize(12).Bold()
			ui.Badge(c, activeDisplay).Background(ui.Hex("#0369a1")).TextColor(ui.Hex("#ffffff"))
			if nowPlaying != "" {
				ui.Text(c, tr.T("bgm.now_playing")).FontSize(12).TextColor(t.TextMuted)
				ui.Badge(c, ResolveBGMDisplayName(-1, nowPlaying, a.customBGMs)).Background(ui.Hex("#15803d")).TextColor(ui.Hex("#ffffff"))
			}
		})

		if ui.Checkbox(c.Key("bgm_local_ov"), &a.localBGMOverride, tr.T("bgm.local_override")).Changed() {
			if a.localBGMOverride && a.localBGMKey == "" {
				a.localBGMKey = activeKey
			}
			a.session.SetLocalBGMOverride(a.localBGMOverride, a.localBGMKey)
			a.saveConfig()
		}
		ui.Text(c, tr.T("bgm.hotkey_hint")).FontSize(11).TextColor(t.TextMuted).Wrap()
	})

	// Card 2: Import Custom BGM (Non-Destructive)
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr.T("bgm.import_title")).FontSize(14).Bold()
			ui.Spacer(c)
			if ui.Button(c.Key("bgm_refresh_custom"), tr.T("bgm.refresh")).Clicked() {
				a.customBGMs = ListCustomBGMs(a.gameExeInput)
			}
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if ui.Button(c.Key("bgm_browse"), tr.T("bgm.import_browse")).Clicked() {
				go func() {
					picked, err := PickAudioFileDialog(tr.T("bgm.import_title"))
					if a.win != nil {
						a.win.Update(func() {
							if err != nil {
								a.setBanner(true, err.Error())
							} else if picked != "" {
								a.bgmImportPath = picked
								if strings.TrimSpace(a.bgmImportTitle) == "" {
									a.bgmImportTitle = strings.TrimSuffix(filepath.Base(picked), filepath.Ext(picked))
								}
							}
						})
					}
				}()
			}
			ui.TextInput(c.Key("bgm_import_path"), &a.bgmImportPath).Grow(1).Placeholder(tr.T("bgm.import_path_ph"))
			ui.TextInput(c.Key("bgm_import_title"), &a.bgmImportTitle).Width(220).Placeholder(tr.T("bgm.import_name_ph"))
			if ui.PrimaryButton(c.Key("bgm_import_go"), tr.T("bgm.import_submit")).Clicked() {
				track, err := ImportCustomBGM(a.gameExeInput, a.bgmImportPath, a.bgmImportTitle)
				if err != nil {
					a.setBanner(true, err.Error())
				} else {
					a.customBGMs = ListCustomBGMs(a.gameExeInput)
					a.bgmImportPath = ""
					a.bgmImportTitle = ""
					a.bgmCategory = 2
					a.selectBGMTrack(role, rules, track)
					a.setBanner(false, tr.Tf("banner.bgm_imported", track.Name, strings.ToUpper(track.Format)))
				}
			}
		})

		ui.Text(c, tr.Tf("bgm.folder_fmt", CustomBGMDir(a.gameExeInput))).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, tr.T("bgm.import_hint")).FontSize(11).TextColor(t.TextMuted).Wrap()
	})

	// Card 3: Track Browser (Official 28 VS / Bonus OST / Imported Custom)
	ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(10).Padding(14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			catBtn := func(cat int, lbl string) {
				if a.bgmCategory == cat {
					ui.PrimaryButton(c.Key(fmt.Sprintf("bgm_cat_%d", cat)), lbl)
				} else if ui.Button(c.Key(fmt.Sprintf("bgm_cat_%d", cat)), lbl).Clicked() {
					a.bgmCategory = cat
				}
			}
			catBtn(0, tr.T("bgm.cat_vscpu"))
			catBtn(1, tr.Tf("bgm.cat_extra", len(BuiltinExtraBGMs)))
			catBtn(2, tr.Tf("bgm.cat_custom", len(a.customBGMs)))
			ui.Spacer(c)
			ui.TextInput(c.Key("bgm_filter"), &a.bgmFilter).Width(220).Placeholder(tr.T("bgm.filter_ph"))
		})

		var list []BGMTrack
		switch a.bgmCategory {
		case 0:
			list = BuiltinVSCPUBGMs()
		case 1:
			list = BuiltinExtraBGMs
		case 2:
			list = a.customBGMs
		}

		filt := strings.ToLower(strings.TrimSpace(a.bgmFilter))
		var filtered []BGMTrack
		for _, trk := range list {
			if filt != "" &&
				!strings.Contains(strings.ToLower(trk.Name), filt) &&
				!strings.Contains(strings.ToLower(trk.Key), filt) {
				continue
			}
			filtered = append(filtered, trk)
		}

		if len(filtered) == 0 && a.bgmCategory == 2 {
			ui.Text(c, tr.T("bgm.empty_custom")).FontSize(12).TextColor(t.TextMuted).Wrap()
		}

		const cols = 2
		for rowStart := 0; rowStart < len(filtered); rowStart += cols {
			rowEnd := rowStart + cols
			if rowEnd > len(filtered) {
				rowEnd = len(filtered)
			}
			ui.Row(c).Gap(8).Children(func() {
				for i := rowStart; i < rowEnd; i++ {
					trk := filtered[i]
					isActive := (activeKey != "" && activeKey == trk.Key)
					bg := t.Background
					border := t.Border
					if isActive {
						bg = ui.Hex("#0c4a6e")
						border = ui.Hex("#38bdf8")
					}
					ui.Row(c.Key("bgm_card_"+trk.Key)).Grow(1).Background(bg).Border(1, border).Radius(8).Padding(8).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							title := trk.Name
							if trk.VSIndex >= 0 {
								title = fmt.Sprintf("%02d. %s", trk.VSIndex+1, trk.Name)
							}
							ui.Text(c, title).FontSize(12).Bold()
							sub := trk.Key
							if trk.Category == "custom" {
								mb := float64(trk.SizeBytes) / (1024.0 * 1024.0)
								sub = fmt.Sprintf("%s • %.2f MB • %s", strings.ToUpper(trk.Format), mb, trk.Key)
							}
							ui.Text(c, sub).FontSize(10).TextColor(t.TextMuted)
						})

						if isActive {
							ui.Badge(c, tr.T("bgm.selected_tag")).Background(ui.Hex("#0284c7")).TextColor(ui.Hex("#ffffff"))
						} else if ui.Button(c.Key("bgm_sel_"+trk.Key), tr.T("bgm.use_track")).Clicked() {
							a.selectBGMTrack(role, rules, trk)
						}

						if connected {
							if ui.Button(c.Key("bgm_play_"+trk.Key), "▶").Clicked() {
								if err := a.session.PlayBGMLive(trk.Key); err != nil {
									a.setBanner(true, err.Error())
								} else {
									a.setBanner(false, tr.Tf("banner.bgm_live", trk.Name))
								}
							}
						}

						if trk.Category == "custom" {
							if ui.Button(c.Key("bgm_del_"+trk.Key), tr.T("bgm.delete")).Clicked() {
								if err := DeleteCustomBGM(a.gameExeInput, trk.Key); err != nil {
									a.setBanner(true, err.Error())
								} else {
									if rules.BGMKey == trk.Key {
										rules.BGMKey = ""
										a.session.UpdateRules(rules)
									}
									if a.localBGMKey == trk.Key {
										a.localBGMKey = ""
										a.localBGMOverride = false
										a.session.SetLocalBGMOverride(false, "")
									}
									a.customBGMs = ListCustomBGMs(a.gameExeInput)
									a.saveConfig()
									a.setBanner(false, tr.Tf("banner.bgm_deleted", trk.Name))
								}
							}
						}
					})
				}
				if rowEnd-rowStart < cols {
					ui.Spacer(c)
				}
			})
		}
	})
}
