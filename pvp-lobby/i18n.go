package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// I18n manages English ("en"), Japanese ("ja"), and Simplified Chinese ("zh")
// UI translations with user-editable JSON files in <dir>/locales/{en,ja,zh}.json.
type I18n struct {
	mu      sync.RWMutex
	dir     string
	lang    string
	tables  map[string]map[string]string
	builtin map[string]map[string]string
}

func DefaultLocalesDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "locales")
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, "locales")
	}
	return "locales"
}

func normalizeLang(lang string) string {
	switch lang {
	case "ja", "zh", "en":
		return lang
	default:
		return "en"
	}
}

func NewI18n(dir, lang string) *I18n {
	if dir == "" {
		dir = DefaultLocalesDir()
	}
	lang = normalizeLang(lang)
	bi := builtinTranslations()
	inst := &I18n{
		dir:     dir,
		lang:    lang,
		tables:  make(map[string]map[string]string, 3),
		builtin: bi,
	}
	_ = os.MkdirAll(dir, 0o755)
	for _, code := range []string{"en", "ja", "zh"} {
		inst.tables[code] = inst.loadOrCreateLocaleLocked(code)
	}
	return inst
}

func (i *I18n) LocaleFilePath(lang string) string {
	return filepath.Join(i.dir, normalizeLang(lang)+".json")
}

func (i *I18n) LocalesDir() string {
	return i.dir
}

func (i *I18n) loadOrCreateLocaleLocked(code string) map[string]string {
	merged := make(map[string]string, len(i.builtin["en"]))
	for k, v := range i.builtin["en"] {
		merged[k] = v
	}
	for k, v := range i.builtin[code] {
		merged[k] = v
	}

	path := i.LocaleFilePath(code)
	data, err := os.ReadFile(path)
	if err != nil {
		_ = writeLocaleJSON(path, merged)
		return merged
	}
	var disk map[string]string
	if err := json.Unmarshal(data, &disk); err != nil {
		return merged
	}
	added := false
	for k, v := range merged {
		if _, ok := disk[k]; !ok {
			disk[k] = v
			added = true
		}
	}
	if added {
		_ = writeLocaleJSON(path, disk)
	}
	return disk
}

func writeLocaleJSON(path string, tbl map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Go's encoding/json sorts map keys alphabetically and preserves UTF-8 cleanly.
	b, err := json.MarshalIndent(tbl, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}

func (i *I18n) Lang() string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.lang
}

func (i *I18n) SetLang(lang string) {
	i.mu.Lock()
	i.lang = normalizeLang(lang)
	i.mu.Unlock()
}

func (i *I18n) T(key string) string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if tbl, ok := i.tables[i.lang]; ok {
		if v, exists := tbl[key]; exists && v != "" {
			return v
		}
	}
	if tbl, ok := i.tables["en"]; ok {
		if v, exists := tbl[key]; exists && v != "" {
			return v
		}
	}
	return key
}

func (i *I18n) Tf(key string, args ...any) string {
	return fmt.Sprintf(i.T(key), args...)
}

func (i *I18n) Keys() []string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	seen := make(map[string]struct{}, len(i.builtin["en"])+16)
	for k := range i.builtin["en"] {
		seen[k] = struct{}{}
	}
	if tbl, ok := i.tables[i.lang]; ok {
		for k := range tbl {
			seen[k] = struct{}{}
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (i *I18n) GetCurrent(key string) string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if tbl, ok := i.tables[i.lang]; ok {
		return tbl[key]
	}
	return ""
}

func (i *I18n) GetBuiltinEN(key string) string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.builtin["en"][key]
}

func (i *I18n) SetValue(key, val string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if _, ok := i.tables[i.lang]; !ok {
		i.tables[i.lang] = make(map[string]string)
	}
	i.tables[i.lang][key] = val
}

func (i *I18n) SaveCurrent() error {
	i.mu.RLock()
	lang := i.lang
	path := i.LocaleFilePath(lang)
	cp := make(map[string]string, len(i.tables[lang]))
	for k, v := range i.tables[lang] {
		cp[k] = v
	}
	i.mu.RUnlock()
	return writeLocaleJSON(path, cp)
}

func (i *I18n) ReloadCurrent() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	lang := i.lang
	path := i.LocaleFilePath(lang)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var disk map[string]string
	if err := json.Unmarshal(data, &disk); err != nil {
		return err
	}
	for k, v := range i.builtin["en"] {
		if _, ok := disk[k]; !ok {
			if bv, ok2 := i.builtin[lang][k]; ok2 {
				disk[k] = bv
			} else {
				disk[k] = v
			}
		}
	}
	i.tables[lang] = disk
	return nil
}

func (i *I18n) ResetCurrentToBuiltin() error {
	i.mu.Lock()
	lang := i.lang
	fresh := make(map[string]string, len(i.builtin["en"]))
	for k, v := range i.builtin["en"] {
		fresh[k] = v
	}
	for k, v := range i.builtin[lang] {
		fresh[k] = v
	}
	i.tables[lang] = fresh
	path := i.LocaleFilePath(lang)
	i.mu.Unlock()
	return writeLocaleJSON(path, fresh)
}

func builtinTranslations() map[string]map[string]string {
	en := map[string]string{
		"app.title":                    "Twinkle☆Crusaders SBXtream — PvP & Custom Rules Lobby",
		"header.game_connected":        "Game Connected (PID %d)",
		"header.game_waiting":          "Waiting for SBXtream.exe (:%d)",
		"header.ping_delay":            "Ping %dms • Delay %df",
		"header.role_hotseat":          "Local Hotseat 2P",
		"header.role_host_conn":        "Host • %s",
		"header.role_hosting":          "Hosting %s",
		"header.role_guest_conn":       "Guest • %s",
		"header.role_guest_disc":       "Guest (Disconnected)",
		"header.score":                 "Score P1 %d – %d P2 (Draw %d)",
		"header.edit_trans":            "Edit UI Text",
		"tab.lobby":                    "1. Lobby & Rooms",
		"tab.rules":                    "2. Custom Rules",
		"tab.teams":                    "3. Team Builder",
		"tab.replays":                  "4. Replays (%d)",
		"tab.log":                      "5. Match Log (%d)",
		"tab.translate":                "6. Translations",
		"footer.start_hotseat":         "Start Local 2P Battle Now",
		"footer.arm_hotseat":           "Arm Local 2P Hotseat",
		"footer.launch_vscpu":          "Quick VS CPU (Team + Rules)",
		"footer.ready_lock":            "Ready & Lock Team",
		"footer.unready":               "Unready",
		"footer.disarm":                "Disarm (Normal VS CPU)",
		"footer.status_fmt":            "BattleState=0x%02x  Mode=%d  Desyncs=%d",
		"lobby.bridge_title":           "Game Bridge (SBXtream v1.19 — JP Original & EN Patched)",
		"lobby.dlls_ready":             "PvP DLLs Ready",
		"lobby.install_dlls":           "Install PvP DLLs",
		"lobby.exe_label":              "SBXtream.exe:",
		"lobby.exe_placeholder":        "Path to SBXtream.exe (JP 1.19 or EN 1.19)",
		"lobby.ipc_port":               "IPC Port:",
		"lobby.launch_battle":          "Launch Game → Battle",
		"lobby.launch_game":            "Launch Game",
		"lobby.create_vscpu_shortcut":  "Create VS CPU Shortcut (.bat)",
		"lobby.cpu_difficulty":         "VS CPU Difficulty:",
		"cpu.diff_0":                   "Easy (80% HP / 70% DMG)",
		"cpu.diff_1":                   "Normal (Vanilla 100%)",
		"cpu.diff_2":                   "Hard (135% HP / 125% DMG / +100 EX)",
		"cpu.diff_3":                   "Very Hard (175% HP / 150% DMG / 300 EX)",
		"cpu.short_0":                  "Easy",
		"cpu.short_1":                  "Normal",
		"cpu.short_2":                  "Hard",
		"cpu.short_3":                  "Very Hard",
		"lobby.allow_multi":            "Allow 2 instances on 1 PC",
		"lobby.force_jp":               "PvP-Only (skip EN text patch — auto on JP 1.19)",
		"lobby.hotseat_ingame_pick":    "Hotseat: pick teams in-game",
		"lobby.mode_title":             "Match Mode & Radmin VPN / LAN Room Browser",
		"lobby.manual_ip":              "Manual IP (Advanced)",
		"lobby.your_name":              "Your Name:",
		"lobby.host_room":              "Host Room (P1 Left)",
		"lobby.local_hotseat":          "Local Hotseat 2P",
		"lobby.leave_stop":             "Leave / Stop Hosting",
		"lobby.open_rooms":             "Open Rooms (%d found on Radmin VPN / LAN)",
		"lobby.broadcasting":           "Broadcasting your room...",
		"lobby.no_rooms":               "No open rooms detected yet. Make sure both players are in the same Radmin VPN network (or LAN) and click 'Host Room'.",
		"lobby.in_match":               "In Lobby / Match",
		"lobby.join_room":              "Join Room",
		"lobby.host_port":              "Host Port:",
		"lobby.direct_ip":              "Direct IP:Port:",
		"lobby.connect_direct":         "Connect Direct",
		"lobby.not_ready":              "Not Ready",
		"lobby.ready_check":            "READY ✓",
		"lobby.waiting_peer":           "Waiting for peer...",
		"lobby.picking_team":           "%s: Picking team...",
		"lobby.you_peer_fmt":           "You: %s   |   %s",
		"lobby.match_launched":         "MATCH LAUNCHED — GekkoNet UDP Active",
		"lobby.udp_port":               "GekkoNet UDP Port:",
		"lobby.set":                    "Set",
		"lobby.active_peer_udp":        "(Active :%d, Peer :%d)",
		"lobby.input_delay":            "Input Delay:",
		"lobby.ingame_delay_hint":      "(In-game: F9 / F10)",
		"lobby.net_idle":               "Idle",
		"lobby.net_desync":             "DESYNC!",
		"lobby.net_connected":          "GekkoNet UDP Connected",
		"lobby.net_syncing":            "GekkoNet Syncing %d/%d",
		"lobby.net_peer_conn":          "Lobby Peer Connected",
		"lobby.howto":                  "How to play: 1) Pick Custom Rules & Team (Tabs 2–3). 2) Click 'Quick VS CPU', 'Start Local 2P Battle', or both Ready (Online). GekkoNet UDP handles lockstep sync & live Ping/Delay HUD!",
		"lobby.chat_title":             "Lobby Chat & Live Status",
		"lobby.chat_placeholder":       "Type chat message and press Enter...",
		"lobby.send":                   "Send",
		"rules.guest_readonly":         "Guest view (read-only): Host controls the synchronized Custom Ruleset.",
		"rules.presets_title":          "Quick Ruleset Presets",
		"rules.stage_section":          "Stage, Balance Profile & Team Limits",
		"rules.stage":                  "Stage:",
		"rules.balance_profile":        "Balance Profile:",
		"rules.party_size":             "Party Size:",
		"rules.time_limit":             "Time Limit:",
		"rules.disable_unison":         "Disable Unison",
		"rules.disable_ex":             "Disable EX Skills",
		"rules.allow_mirrors":          "Allow Mirror Matchups",
		"rules.allow_dupes":            "Allow Duplicate Chars",
		"rules.overrides_title":        "Engine Rule Overrides (0 or -1 = Engine Default)",
		"rules.cost_cap":               "Cost Cap:",
		"rules.p1_hp":                  "P1 HP:",
		"rules.p2_hp":                  "P2 HP:",
		"rules.p1_ex":                  "P1 Start EX:",
		"rules.p2_ex":                  "P2 Start EX:",
		"rules.single_pct":             "Single %:",
		"rules.unison_pct":             "Unison %:",
		"rules.assist_pct":             "Assist %:",
		"rules.rumble_pct":             "Rumble %:",
		"rules.ex_pct":                 "EX %:",
		"rules.stun_frames":            "Stun Frames:",
		"rules.timeline_speed":         "Timeline Speed:",
		"rules.shield_break":           "Shield Break:",
		"rules.custom_maxframe":        "Custom MaxFrame:",
		"rules.apply_sync":             "Apply & Sync Rules",
		"teams.your_p1":                "Your Team (P1 Left)",
		"teams.your_p2":                "Your Team (P2 Right)",
		"teams.hotseat_p2":             "Side 2 Team (P2 / CPU Right)",
		"teams.slots_cost":             "%d/%d Slots • Cost %d/%s",
		"teams.switch_p1p2":            "Switch P1 / P2 Team",
		"teams.banlist_mode":           "Banlist Edit Mode",
		"teams.clear_team":             "Clear Team",
		"teams.click_to_add":           "(Click characters below to add to your team)",
		"teams.roster_title":           "Character Roster (39 Playable)",
		"teams.banlist_title":          "Banlist Editor (Click character to Ban / Unban)",
		"teams.filter_placeholder":     "Filter by name or attribute...",
		"teams.banned_tag":             "BANNED",
		"replays.title":                "Match Replays & Recording",
		"replays.auto_online":          "Auto-record Online PvP matches",
		"replays.auto_local":           "Auto-record Local / Hotseat matches",
		"replays.save_current":         "Save Current Match",
		"replays.refresh":              "Refresh",
		"replays.folder":               "Replays folder: %s",
		"replays.empty":                "No replays saved yet. Online PvP matches auto-save by default; Local/Hotseat matches can be saved manually or enabled above.",
		"replays.watch":                "Watch Replay",
		"replays.delete":               "Delete",
		"replays.meta_fmt":             "%s  •  %s  •  %d turns / %d rumbles / %d EX  •  %s",
		"log.title":                    "Lockstep Packet & Desync Monitor",
		"log.sync_healthy":             "SYNC HEALTHY (0 desyncs)",
		"log.desyncs_detected":         "⚠ %d DESYNCS DETECTED",
		"trans.title":                  "GUI Translation Editor",
		"trans.subtitle":               "Edit any label below and click Save to update locales/%s.json live. You can also edit the JSON file directly and click Reload.",
		"trans.file_path":              "Active file: %s",
		"trans.filter_placeholder":     "Filter by key or text...",
		"trans.save":                   "Save Translation",
		"trans.reload":                 "Reload from Disk",
		"trans.reset":                  "Reset to Default",
		"trans.col_key":                "Key / English Reference",
		"trans.col_val":                "Translation (%s)",
		"banner.vscpu_launched":        "Launching SBXtream.exe straight into VS CPU with your current team & custom rules!",
		"banner.vscpu_armed":           "Armed VS CPU! Jumping straight into battle with your current team & custom rules.",
		"banner.shortcut_created":      "Created 1-click VS CPU shortcut: %s (saved your current team & rules to pvp_config.json)",
		"banner.trans_saved":           "Saved translations to %s!",
		"banner.trans_reloaded":        "Reloaded translations from %s.",
		"banner.trans_reset":           "Reset %s translations to built-in defaults.",
		"banner.rules_applied":         "Custom rules applied: %s",
		"banner.preset_loaded":         "Loaded preset: %s",
		"banner.disarmed":              "Returned SBXtream to normal single-player VS CPU mode.",
	}

	ja := map[string]string{
		"app.title":                    "ティンクル☆くるせいだーす SBXtream — PvP＆カスタムルール ロビー",
		"header.game_connected":        "ゲーム接続中 (PID %d)",
		"header.game_waiting":          "SBXtream.exe 待機中 (:%d)",
		"header.ping_delay":            "Ping %dms • 遅延 %df",
		"header.role_hotseat":          "ローカル対戦 2P",
		"header.role_host_conn":        "ホスト • %s",
		"header.role_hosting":          "ホスト待機中 %s",
		"header.role_guest_conn":       "ゲスト • %s",
		"header.role_guest_disc":       "ゲスト (切断)",
		"header.score":                 "戦績 P1 %d – %d P2 (引分 %d)",
		"header.edit_trans":            "翻訳編集",
		"tab.lobby":                    "1. ロビー＆ルーム",
		"tab.rules":                    "2. カスタムルール",
		"tab.teams":                    "3. チーム編成",
		"tab.replays":                  "4. リプレイ (%d)",
		"tab.log":                      "5. 対戦ログ (%d)",
		"tab.translate":                "6. 翻訳エディタ",
		"footer.start_hotseat":         "ローカル2P対戦を今すぐ開始",
		"footer.arm_hotseat":           "ローカル2P対戦を待機",
		"footer.launch_vscpu":          "即VS CPU起動 (現在の編成＆ルール)",
		"footer.ready_lock":            "準備完了＆編成確定",
		"footer.unready":               "準備解除",
		"footer.disarm":                "解除 (通常VS CPUに戻す)",
		"footer.status_fmt":            "戦闘状態=0x%02x  モード=%d  同期ズレ=%d",
		"lobby.bridge_title":           "ゲーム連携 (SBXtream v1.19 — 日本語原作＆英語版対応)",
		"lobby.dlls_ready":             "PvP DLL 準備完了",
		"lobby.install_dlls":           "PvP DLL を導入",
		"lobby.exe_label":              "SBXtream.exe:",
		"lobby.exe_placeholder":        "SBXtream.exe のパス (日本語版 1.19 / 英語版 1.19)",
		"lobby.ipc_port":               "IPCポート:",
		"lobby.launch_battle":          "ゲーム起動 → 即対戦",
		"lobby.launch_game":            "ゲーム起動",
		"lobby.create_vscpu_shortcut":  "VS CPU直起動ショートカット作成 (.bat)",
		"lobby.cpu_difficulty":         "VS CPU 難易度:",
		"cpu.diff_0":                   "Easy (HP80% / 攻撃70%)",
		"cpu.diff_1":                   "Normal (標準 100%)",
		"cpu.diff_2":                   "Hard (HP135% / 攻撃125% / EX+100)",
		"cpu.diff_3":                   "Very Hard (HP175% / 攻撃150% / EX300)",
		"cpu.short_0":                  "Easy",
		"cpu.short_1":                  "Normal",
		"cpu.short_2":                  "Hard",
		"cpu.short_3":                  "Very Hard",
		"lobby.allow_multi":            "1台のPCで2重起動を許可",
		"lobby.force_jp":               "PvP専用 (英語テキストパッチ無効・日本語版は自動)",
		"lobby.hotseat_ingame_pick":    "ローカル2P: ゲーム内でチーム選択する",
		"lobby.mode_title":             "対戦モード＆Radmin VPN / LAN ルーム一覧",
		"lobby.manual_ip":              "手動IP入力 (上級者向け)",
		"lobby.your_name":              "プレイヤー名:",
		"lobby.host_room":              "ルーム作成 (P1 左側)",
		"lobby.local_hotseat":          "ローカル2P対戦",
		"lobby.leave_stop":             "退室 / ホスト終了",
		"lobby.open_rooms":             "公開ルーム (Radmin VPN / LAN で %d 件検出)",
		"lobby.broadcasting":           "ルームをブロードキャスト中...",
		"lobby.no_rooms":               "ルームが見つかりません。同じ Radmin VPN ネットワーク(またはLAN)に参加し「ルーム作成」を押してください。",
		"lobby.in_match":               "対戦中 / 満員",
		"lobby.join_room":              "ルームに参加",
		"lobby.host_port":              "ホストポート:",
		"lobby.direct_ip":              "直接接続 IP:Port:",
		"lobby.connect_direct":         "直接接続",
		"lobby.not_ready":              "準備中",
		"lobby.ready_check":            "準備完了 ✓",
		"lobby.waiting_peer":           "対戦相手を待機中...",
		"lobby.picking_team":           "%s: チーム編成中...",
		"lobby.you_peer_fmt":           "自分: %s   |   %s",
		"lobby.match_launched":         "対戦開始 — GekkoNet UDP 稼働中",
		"lobby.udp_port":               "GekkoNet UDPポート:",
		"lobby.set":                    "適用",
		"lobby.active_peer_udp":        "(自分 :%d, 相手 :%d)",
		"lobby.input_delay":            "入力遅延:",
		"lobby.ingame_delay_hint":      "(ゲーム内: F9 / F10)",
		"lobby.net_idle":               "待機中",
		"lobby.net_desync":             "同期ズレ発生!",
		"lobby.net_connected":          "GekkoNet UDP 接続済み",
		"lobby.net_syncing":            "GekkoNet 同期中 %d/%d",
		"lobby.net_peer_conn":          "ロビー相手と接続済み",
		"lobby.howto":                  "使い方: 1) タブ2〜3でカスタムルールとチームを編成。2)「即VS CPU起動」「ローカル2P対戦」または両者「準備完了」(オンライン)で即戦闘開始！",
		"lobby.chat_title":             "ロビーチャット＆状態ログ",
		"lobby.chat_placeholder":       "チャットメッセージを入力して Enter...",
		"lobby.send":                   "送信",
		"rules.guest_readonly":         "ゲスト閲覧モード (読み取り専用): カスタムルールはホストが管理します。",
		"rules.presets_title":          "クイックルール プリセット",
		"rules.stage_section":          "ステージ・バランス設定・パーティ上限",
		"rules.stage":                  "ステージ:",
		"rules.balance_profile":        "バランス:",
		"rules.party_size":             "パーティ人数:",
		"rules.time_limit":             "制限時間:",
		"rules.disable_unison":         "ユニゾン禁止",
		"rules.disable_ex":             "EXスキル禁止",
		"rules.allow_mirrors":          "ミラー対戦許可",
		"rules.allow_dupes":            "同一キャラ重複許可",
		"rules.overrides_title":        "詳細ルール上書き (0 または -1 = デフォルト)",
		"rules.cost_cap":               "コスト上限:",
		"rules.p1_hp":                  "P1 HP:",
		"rules.p2_hp":                  "P2 HP:",
		"rules.p1_ex":                  "P1 初期EX:",
		"rules.p2_ex":                  "P2 初期EX:",
		"rules.single_pct":             "単体攻撃 %:",
		"rules.unison_pct":             "ユニゾン %:",
		"rules.assist_pct":             "アシスト %:",
		"rules.rumble_pct":             "ランブル %:",
		"rules.ex_pct":                 "EX %:",
		"rules.stun_frames":            "スタン時間:",
		"rules.timeline_speed":         "行動速度:",
		"rules.shield_break":           "ガード破壊:",
		"rules.custom_maxframe":        "任意最大時間:",
		"rules.apply_sync":             "ルールを適用＆同期",
		"teams.your_p1":                "自分のチーム (P1 左側)",
		"teams.your_p2":                "自分のチーム (P2 右側)",
		"teams.hotseat_p2":             "2P / CPU チーム (右側)",
		"teams.slots_cost":             "%d/%d 枠 • コスト %d/%s",
		"teams.switch_p1p2":            "P1 / P2 チーム切替",
		"teams.banlist_mode":           "BANリスト編集モード",
		"teams.clear_team":             "編成をクリア",
		"teams.click_to_add":           "(下のキャラをクリックしてチームに追加)",
		"teams.roster_title":           "キャラクター一覧 (全39名)",
		"teams.banlist_title":          "BANリスト編集 (クリックでBAN切替)",
		"teams.filter_placeholder":     "キャラ名・属性で絞り込み...",
		"teams.banned_tag":             "BAN",
		"replays.title":                "リプレイ管理＆録画設定",
		"replays.auto_online":          "オンライン対戦を自動録画する",
		"replays.auto_local":           "ローカル / ホットシート対戦も自動録画する",
		"replays.save_current":         "現在の対戦を保存",
		"replays.refresh":              "再読込",
		"replays.folder":               "保存フォルダ: %s",
		"replays.empty":                "保存されたリプレイはまだありません。オンライン対戦は既定で自動録画されます。ローカル対戦は上の設定または手動保存が使えます。",
		"replays.watch":                "リプレイ再生",
		"replays.delete":               "削除",
		"replays.meta_fmt":             "%s  •  %s  •  %d ターン / %d ランブル / %d EX  •  %s",
		"log.title":                    "ロックステップ通信＆同期監視モニター",
		"log.sync_healthy":             "同期正常 (ズレ 0 件)",
		"log.desyncs_detected":         "⚠ 同期ズレを %d 件検出",
		"trans.title":                  "GUI 翻訳エディタ",
		"trans.subtitle":               "各項目を編集して「保存」を押すと locales/%s.json に即時反映されます。JSONを直接編集して「再読込」も可能です。",
		"trans.file_path":              "編集中のファイル: %s",
		"trans.filter_placeholder":     "キーまたはテキストで検索...",
		"trans.save":                   "翻訳を保存",
		"trans.reload":                 "ファイルから再読込",
		"trans.reset":                  "デフォルトに戻す",
		"trans.col_key":                "キー / 英語原文",
		"trans.col_val":                "翻訳テキスト (%s)",
		"banner.vscpu_launched":        "現在のチーム＆カスタムルールで SBXtream.exe の VS CPU へ直接起動しています！",
		"banner.vscpu_armed":           "VS CPU をセットしました！現在のチーム＆カスタムルールで即対戦を開始します。",
		"banner.shortcut_created":      "ワンクリック VS CPU ショートカットを作成しました: %s (現在の編成＆ルールも pvp_config.json に保存済み)",
		"banner.trans_saved":           "翻訳を %s に保存しました！",
		"banner.trans_reloaded":        "%s から翻訳を再読込しました。",
		"banner.trans_reset":           "%s の翻訳を初期値にリセットしました。",
		"banner.rules_applied":         "カスタムルールを適用しました: %s",
		"banner.preset_loaded":         "プリセットを読込: %s",
		"banner.disarmed":              "通常のシングルプレイ VS CPU モードに戻しました。",
	}

	zh := map[string]string{
		"app.title":                    "闪耀十字军 SBXtream — PvP 联机与自定义规则大厅",
		"header.game_connected":        "游戏已连接 (PID %d)",
		"header.game_waiting":          "等待 SBXtream.exe 连接 (:%d)",
		"header.ping_delay":            "延迟 %dms • 输入缓冲 %df",
		"header.role_hotseat":          "本地双人同屏 2P",
		"header.role_host_conn":        "房主 • %s",
		"header.role_hosting":          "建房等待中 %s",
		"header.role_guest_conn":       "客机 • %s",
		"header.role_guest_disc":       "客机 (已断开)",
		"header.score":                 "比分 P1 %d – %d P2 (平 %d)",
		"header.edit_trans":            "编辑翻译",
		"tab.lobby":                    "1. 联机大厅",
		"tab.rules":                    "2. 自定义规则",
		"tab.teams":                    "3. 队伍编成",
		"tab.replays":                  "4. 录像回放 (%d)",
		"tab.log":                      "5. 对战日志 (%d)",
		"tab.translate":                "6. 翻译编辑",
		"footer.start_hotseat":         "立即开始本地 2P 对战",
		"footer.arm_hotseat":           "启用本地 2P 同屏模式",
		"footer.launch_vscpu":          "一键直进 VS CPU (当前队伍+规则)",
		"footer.ready_lock":            "准备并锁定队伍",
		"footer.unready":               "取消准备",
		"footer.disarm":                "恢复默认单人模式",
		"footer.status_fmt":            "战斗状态=0x%02x  模式=%d  不同步=%d",
		"lobby.bridge_title":           "游戏桥接 (SBXtream v1.19 — 支持日文原版与英文补丁版)",
		"lobby.dlls_ready":             "PvP DLL 就绪",
		"lobby.install_dlls":           "一键安装 PvP DLL",
		"lobby.exe_label":              "SBXtream.exe:",
		"lobby.exe_placeholder":        "SBXtream.exe 路径 (日文原版 1.19 或英文版 1.19)",
		"lobby.ipc_port":               "IPC 端口:",
		"lobby.launch_battle":          "启动游戏 → 直进战斗",
		"lobby.launch_game":            "启动游戏",
		"lobby.create_vscpu_shortcut":  "生成 VS CPU 快捷启动 (.bat)",
		"lobby.cpu_difficulty":         "VS CPU 难度:",
		"cpu.diff_0":                   "简单 (80% 血量 / 70% 伤害)",
		"cpu.diff_1":                   "普通 (原版 100%)",
		"cpu.diff_2":                   "困难 (135% 血量 / 125% 伤害 / +100 EX)",
		"cpu.diff_3":                   "极难 (175% 血量 / 150% 伤害 / 300 EX)",
		"cpu.short_0":                  "简单",
		"cpu.short_1":                  "普通",
		"cpu.short_2":                  "困难",
		"cpu.short_3":                  "极难",
		"lobby.allow_multi":            "允许单机双开",
		"lobby.force_jp":               "仅启用 PvP (跳过英文补丁，日文原版自动启用)",
		"lobby.hotseat_ingame_pick":    "本地2P：在游戏内手动选人",
		"lobby.mode_title":             "对战模式与 Radmin VPN / 局域网房间列表",
		"lobby.manual_ip":              "手动输入 IP (高级)",
		"lobby.your_name":              "玩家昵称:",
		"lobby.host_room":              "创建房间 (P1 左侧)",
		"lobby.local_hotseat":          "本地双人 2P",
		"lobby.leave_stop":             "退出房间 / 停止建房",
		"lobby.open_rooms":             "可用房间 (Radmin VPN / 局域网发现 %d 个)",
		"lobby.broadcasting":           "正在广播你的房间...",
		"lobby.no_rooms":               "暂未发现房间。请确认双方已加入同一个 Radmin VPN 网络（或同一局域网），然后点击“创建房间”。",
		"lobby.in_match":               "对战中 / 已满",
		"lobby.join_room":              "一键加入",
		"lobby.host_port":              "房主端口:",
		"lobby.direct_ip":              "直连 IP:端口:",
		"lobby.connect_direct":         "直接连接",
		"lobby.not_ready":              "未准备",
		"lobby.ready_check":            "已准备 ✓",
		"lobby.waiting_peer":           "等待对手加入...",
		"lobby.picking_team":           "%s: 正在编队...",
		"lobby.you_peer_fmt":           "你: %s   |   %s",
		"lobby.match_launched":         "对战已启动 — GekkoNet UDP 联机中",
		"lobby.udp_port":               "GekkoNet UDP 端口:",
		"lobby.set":                    "设置",
		"lobby.active_peer_udp":        "(本地 :%d, 对手 :%d)",
		"lobby.input_delay":            "输入延迟:",
		"lobby.ingame_delay_hint":      "(游戏内可按 F9 / F10 调节)",
		"lobby.net_idle":               "空闲",
		"lobby.net_desync":             "发生不同步!",
		"lobby.net_connected":          "GekkoNet UDP 已连接",
		"lobby.net_syncing":            "GekkoNet 同步中 %d/%d",
		"lobby.net_peer_conn":          "大厅已连接对手",
		"lobby.howto":                  "用法：1) 在第 2~3 页配置自定义规则与队伍；2) 点击“一键直进 VS CPU”、“本地 2P 对战”或双方点击“准备”即可直接跳过选单进入战斗！",
		"lobby.chat_title":             "大厅聊天与实时状态",
		"lobby.chat_placeholder":       "输入聊天内容并按回车发送...",
		"lobby.send":                   "发送",
		"rules.guest_readonly":         "客机只读模式：当前同步的自定义规则由房主控制。",
		"rules.presets_title":          "快捷规则预设",
		"rules.stage_section":          "舞台、平衡配置与队伍上限",
		"rules.stage":                  "战斗舞台:",
		"rules.balance_profile":        "数值平衡:",
		"rules.party_size":             "队伍人数:",
		"rules.time_limit":             "时间限制:",
		"rules.disable_unison":         "禁用合体攻击 (Unison)",
		"rules.disable_ex":             "禁用 EX 技能",
		"rules.allow_mirrors":          "允许镜像对局",
		"rules.allow_dupes":            "允许队内重复角色",
		"rules.overrides_title":        "引擎参数覆盖 (填 0 或 -1 表示默认)",
		"rules.cost_cap":               "Cost 上限:",
		"rules.p1_hp":                  "P1 血量:",
		"rules.p2_hp":                  "P2 血量:",
		"rules.p1_ex":                  "P1 初始EX:",
		"rules.p2_ex":                  "P2 初始EX:",
		"rules.single_pct":             "单体伤害 %:",
		"rules.unison_pct":             "合体伤害 %:",
		"rules.assist_pct":             "援护伤害 %:",
		"rules.rumble_pct":             "拼点伤害 %:",
		"rules.ex_pct":                 "EX 伤害 %:",
		"rules.stun_frames":            "眩晕帧数:",
		"rules.timeline_speed":         "行动条速度:",
		"rules.shield_break":           "破盾倍率:",
		"rules.custom_maxframe":        "自定义最大帧:",
		"rules.apply_sync":             "应用并同步规则",
		"teams.your_p1":                "你的队伍 (P1 左侧)",
		"teams.your_p2":                "你的队伍 (P2 右侧)",
		"teams.hotseat_p2":             "右侧队伍 (2P / CPU)",
		"teams.slots_cost":             "%d/%d 人 • Cost %d/%s",
		"teams.switch_p1p2":            "切换 P1 / P2 队伍",
		"teams.banlist_mode":           "禁选名单编辑",
		"teams.clear_team":             "清空队伍",
		"teams.click_to_add":           "(点击下方角色加入队伍)",
		"teams.roster_title":           "可选角色列表 (共 39 名)",
		"teams.banlist_title":          "禁选名单编辑 (点击角色切换禁选)",
		"teams.filter_placeholder":     "按角色名或属性筛选...",
		"teams.banned_tag":             "已禁",
		"replays.title":                "对战录像与自动录制",
		"replays.auto_online":          "自动录制在线 PvP 对战",
		"replays.auto_local":           "自动录制本地 / 双人同屏对战",
		"replays.save_current":         "手动保存当前对局",
		"replays.refresh":              "刷新列表",
		"replays.folder":               "录像目录: %s",
		"replays.empty":                "暂无录像。在线 PvP 默认自动录制；本地/双人模式默认不自动保存，可手动保存或勾选上方选项开启。",
		"replays.watch":                "播放录像",
		"replays.delete":               "删除",
		"replays.meta_fmt":             "%s  •  %s  •  %d 回合 / %d 拼点 / %d EX  •  %s",
		"log.title":                    "帧同步数据包与不同步监控",
		"log.sync_healthy":             "同步正常 (0 次不同步)",
		"log.desyncs_detected":         "⚠ 检测到 %d 次不同步",
		"trans.title":                  "界面翻译编辑器",
		"trans.subtitle":               "修改下方任意文本并点击“保存翻译”即可实时写入 locales/%s.json；也可以直接用编辑器修改 JSON 后点击“重新加载”。",
		"trans.file_path":              "当前语言文件: %s",
		"trans.filter_placeholder":     "按词条键名或内容筛选...",
		"trans.save":                   "保存翻译",
		"trans.reload":                 "从文件重新加载",
		"trans.reset":                  "恢复默认翻译",
		"trans.col_key":                "键名 / 英文参考",
		"trans.col_val":                "当前语言翻译 (%s)",
		"banner.vscpu_launched":        "正在启动 SBXtream.exe，并以当前队伍与自定义规则直进 VS CPU！",
		"banner.vscpu_armed":           "已就绪！正以当前队伍与自定义规则直接进入 VS CPU 战斗。",
		"banner.shortcut_created":      "已创建一键 VS CPU 启动脚本：%s（当前队伍与规则已保存到 pvp_config.json）",
		"banner.trans_saved":           "翻译已保存至 %s！",
		"banner.trans_reloaded":        "已从 %s 重新加载翻译。",
		"banner.trans_reset":           "已将 %s 翻译恢复为内置默认值。",
		"banner.rules_applied":         "已应用自定义规则: %s",
		"banner.preset_loaded":         "已加载规则预设: %s",
		"banner.disarmed":              "已恢复为普通单人 VS CPU 模式。",
	}

	return map[string]map[string]string{
		"en": en,
		"ja": ja,
		"zh": zh,
	}
}
