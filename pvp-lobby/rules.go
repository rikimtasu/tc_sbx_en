package main

import (
	"fmt"
	"strings"
)

const (
	PvpModeOff          = 0
	PvpModeLocalHotseat = 1
	PvpModeNetHost      = 2
	PvpModeNetGuest     = 3
	PvpModeReplay       = 4
	PvpModeVsCPU        = 5
)

// CustomRules defines the complete synchronized ruleset for a PvP match.
type CustomRules struct {
	PresetName     string `json:"preset_name"`
	BalanceProfile string `json:"balance_profile"` // "vs" (_対戦) or "sb" (_SB)

	Stage   int    `json:"stage"`             // 0..3 (VSCPU01..VSCPU04)
	BGM     int    `json:"bgm"`               // 0..27 built-in VS CPU, 28 = Random (Synced)
	BGMKey  string `json:"bgm_key,omitempty"` // optional explicit BGM.ini section or custom bgm/<key>.(ogg|wav)
	TimeVal int    `json:"time_val"`          // 0..3 presets, or >3 custom maxframe

	MaxCost       int   `json:"max_cost"`       // Team cost cap (default 15, 0 = unlimited)
	MaxPartySize  int   `json:"max_party_size"` // 1..5
	AllowMirrors  bool  `json:"allow_mirrors"`  // Allow same char on both sides
	AllowDupes    bool  `json:"allow_dupes"`    // Allow duplicate chars on same team
	BannedCharIDs []int `json:"banned_char_ids"`

	// Direct StageData (0x008187D8) overrides (0 / -1 = engine default)
	P1HP       int `json:"p1_hp"`
	P2HP       int `json:"p2_hp"`
	P1EP       int `json:"p1_ep"`       // -1 = default, 0..300
	P2EP       int `json:"p2_ep"`       // -1 = default, 0..300
	DamageArea int `json:"damage_area"` // -1 = stage default, 0=Off, 1=Barrier, 2=Barrier x2
	NoUnion    int `json:"no_union"`    // 0=Allowed, 1=Disabled
	GodBorder  int `json:"god_border"`  // -1=default (31), 0=EX Disabled
	ByExGauge  int `json:"by_ex_gauge"` // 0=default, 1..4 EX gain multiplier

	// Symmetric damage multipliers (0 = default 100%)
	AtkPer    int `json:"atk_per"`
	UnisonPer int `json:"unison_per"`
	AssistPer int `json:"assist_per"`
	RumblePer int `json:"rumble_per"`
	ExPer     int `json:"ex_per"`

	// Direct SettingData (0x00806AA0) overrides (0 = default)
	StunFrame   int `json:"stun_frame"`
	MoveSpeed   int `json:"move_speed"`
	ShieldBreak int `json:"shield_break"`
	ExOffAtk    int `json:"ex_off_atk"`
	ExDefAtk    int `json:"ex_def_atk"`

	// VS CPU Difficulty (0=Easy, 1=Normal, 2=Hard, 3=Very Hard)
	CpuDifficulty int `json:"cpu_difficulty"`
}

var CpuDifficultyNames = []string{
	"Easy",
	"Normal",
	"Hard",
	"Very Hard",
}

func DefaultStandardRules() CustomRules {
	return CustomRules{
		PresetName:     "Standard VS (PSP-Style)",
		BalanceProfile: "vs",
		Stage:          0,
		BGM:            0,
		TimeVal:        1, // 500 frames
		MaxCost:        15,
		MaxPartySize:   5,
		AllowMirrors:   true,
		AllowDupes:     false,
		P1EP:           -1,
		P2EP:           -1,
		DamageArea:     -1,
		GodBorder:      -1,
		CpuDifficulty:  1, // Normal
	}
}

func RulePresets() []CustomRules {
	std := DefaultStandardRules()

	turbo := DefaultStandardRules()
	turbo.PresetName = "Turbo EX Blitz (2x EX, Fast)"
	turbo.Stage = 3 // Re-Crea
	turbo.ByExGauge = 2
	turbo.MoveSpeed = 48
	turbo.P1EP = 150
	turbo.P2EP = 150
	turbo.AtkPer = 125

	pure := DefaultStandardRules()
	pure.PresetName = "Pure Tactics (No EX, No Bosses)"
	pure.GodBorder = 0
	pure.MaxCost = 14
	pure.BannedCharIDs = []int{36, 56, 57, 5} // Bylous Berserk, Lullshare, Illear, Azel

	glass := DefaultStandardRules()
	glass.PresetName = "Glass Cannon (200% DMG, Low HP)"
	glass.Stage = 2 // Barrier x2
	glass.DamageArea = 2
	glass.P1HP = 6000
	glass.P2HP = 6000
	glass.AtkPer = 200
	glass.UnisonPer = 200
	glass.ExPer = 175
	glass.RumblePer = 200

	duel3 := DefaultStandardRules()
	duel3.PresetName = "3v3 Compact Duel (Cost 10)"
	duel3.MaxPartySize = 3
	duel3.MaxCost = 10
	duel3.TimeVal = 0 // 300 frames

	boss := DefaultStandardRules()
	boss.PresetName = "Unlimited Boss Rush (_SB Stats)"
	boss.BalanceProfile = "sb"
	boss.MaxCost = 0 // unlimited
	boss.TimeVal = 3 // infinite
	boss.P1EP = 300
	boss.P2EP = 300
	boss.ByExGauge = 3

	zeroCost := DefaultStandardRules()
	zeroCost.PresetName = "0 Cost / Free Pick (No Cost Limit)"
	zeroCost.MaxCost = 0 // unlimited cost cap

	return []CustomRules{std, turbo, pure, glass, duel3, boss, zeroCost}
}

func (r CustomRules) IsBanned(charID int) bool {
	for _, id := range r.BannedCharIDs {
		if id == charID {
			return true
		}
	}
	return false
}

func (r *CustomRules) ToggleBan(charID int) {
	for i, id := range r.BannedCharIDs {
		if id == charID {
			r.BannedCharIDs = append(r.BannedCharIDs[:i], r.BannedCharIDs[i+1:]...)
			return
		}
	}
	r.BannedCharIDs = append(r.BannedCharIDs, charID)
}

// ValidateTeam checks a list of CharacterDef IDs against MaxPartySize, MaxCost,
// Banlist, and duplicate constraints.
func (r CustomRules) ValidateTeam(charIDs []int) (totalCost int, err error) {
	maxSize := r.MaxPartySize
	if maxSize <= 0 || maxSize > 5 {
		maxSize = 5
	}
	if len(charIDs) == 0 {
		return 0, fmt.Errorf("team must have at least 1 character")
	}
	if len(charIDs) > maxSize {
		return 0, fmt.Errorf("team exceeds max size (%d > %d)", len(charIDs), maxSize)
	}
	seen := map[int]bool{}
	for _, id := range charIDs {
		ch, ok := FindCharacterByID(id)
		if !ok {
			return 0, fmt.Errorf("unknown character ID %d", id)
		}
		if r.IsBanned(id) {
			return 0, fmt.Errorf("%s is banned under current rules", ch.Name)
		}
		if !r.AllowDupes && seen[id] {
			return 0, fmt.Errorf("duplicate character %s not allowed", ch.Name)
		}
		seen[id] = true
		totalCost += ch.Cost
	}
	if r.MaxCost > 0 && totalCost > r.MaxCost {
		return totalCost, fmt.Errorf("team cost %d exceeds cap %d", totalCost, r.MaxCost)
	}
	return totalCost, nil
}

// FormatBGMKeyCommand builds the BGM_KEY IPC line expected by patch-src/pvp_mod.c.
func (r CustomRules) FormatBGMKeyCommand() string {
	k := strings.TrimSpace(r.BGMKey)
	if k == "" || !isValidEngineBGMKey(k) {
		return "BGM_KEY -"
	}
	return "BGM_KEY " + k
}

// FormatArmCommand builds the exact ARM IPC line expected by patch-src/pvp_mod.c.
func (r CustomRules) FormatArmCommand(mode int, seed uint32) string {
	diff := r.CpuDifficulty
	if diff < 0 || diff > 3 {
		diff = 1
	}
	return fmt.Sprintf(
		"ARM %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d",
		mode, seed, r.Stage, r.BGM, r.TimeVal,
		r.P1HP, r.P2HP, r.P1EP, r.P2EP,
		r.DamageArea, r.NoUnion, r.GodBorder, r.ByExGauge,
		r.AtkPer, r.UnisonPer, r.AssistPer, r.RumblePer, r.ExPer,
		r.StunFrame, r.MoveSpeed, r.ShieldBreak, r.ExOffAtk, r.ExDefAtk,
		diff,
	)
}

// FormatRosterCommand builds a ROSTER IPC line with CP932-hex character keys.
func (r CustomRules) FormatRosterCommand(side int, charIDs []int) string {
	if len(charIDs) == 0 {
		return fmt.Sprintf("ROSTER %d 0", side)
	}
	var parts []string
	parts = append(parts, fmt.Sprintf("ROSTER %d %d", side, len(charIDs)))
	for _, id := range charIDs {
		ch, ok := FindCharacterByID(id)
		if !ok {
			continue
		}
		parts = append(parts, ch.SectionHex(r.BalanceProfile))
	}
	return strings.Join(parts, " ")
}

func (r CustomRules) SummaryLine() string {
	costStr := "Unlimited"
	if r.MaxCost > 0 {
		costStr = fmt.Sprintf("Cost ≤ %d", r.MaxCost)
	}
	exStr := "EX On"
	if r.GodBorder == 0 {
		exStr = "No EX"
	} else if r.ByExGauge > 1 {
		exStr = fmt.Sprintf("EX x%d", r.ByExGauge)
	}
	prof := "VS"
	if r.BalanceProfile == "sb" {
		prof = "SB"
	}
	st := "Normal"
	if r.Stage >= 0 && r.Stage < len(StageNames) {
		st = StageNames[r.Stage]
	}
	return fmt.Sprintf("%s | %dv%d %s | %s | %s", prof, r.MaxPartySize, r.MaxPartySize, costStr, exStr, st)
}
