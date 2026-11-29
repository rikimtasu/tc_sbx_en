package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// LobbyConfig persists the user's current team, custom ruleset, language, and
// replay defaults to pvp_config.json so the 1-click --vs-cpu shortcut always
// boots straight into battle with their latest team and rules.
type LobbyConfig struct {
	GameExe          string      `json:"game_exe"`
	IPCPort          int         `json:"ipc_port"`
	UDPPort          int         `json:"udp_port"`
	InputDelay       int         `json:"input_delay"`
	PlayerName       string      `json:"player_name"`
	Language         string      `json:"language"` // "en", "ja", "zh"
	AllowMultiInst   bool        `json:"allow_multi_inst"`
	ForceJPText      bool        `json:"force_jp_text"`
	AutoRecordOnline bool        `json:"auto_record_online"`
	AutoRecordLocal  bool        `json:"auto_record_local"`
	LocalBGMOverride bool        `json:"local_bgm_override"`
	LocalBGMKey      string      `json:"local_bgm_key,omitempty"`
	Rules            CustomRules `json:"rules"`
	P1Team           []int       `json:"p1_team"`
	P2Team           []int       `json:"p2_team"`
}

func DefaultConfigPath() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "pvp_config.json")
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, "pvp_config.json")
	}
	return "pvp_config.json"
}

func DefaultLobbyConfig() LobbyConfig {
	return LobbyConfig{
		GameExe:          detectDefaultGameExe(),
		IPCPort:          27841,
		UDPPort:          27850,
		InputDelay:       2,
		PlayerName:       "Player 1",
		Language:         "en",
		AllowMultiInst:   true,
		ForceJPText:      false,
		AutoRecordOnline: true,
		AutoRecordLocal:  false, // By default Local/Hotseat do NOT auto-save replays
		Rules:            DefaultStandardRules(),
		P1Team:           []int{1, 2, 3, 4, 28},
		P2Team:           []int{15, 24, 17, 19, 25},
	}
}

func LoadLobbyConfig(path string) LobbyConfig {
	cfg := DefaultLobbyConfig()
	if path == "" {
		path = DefaultConfigPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.IPCPort < 1024 || cfg.IPCPort > 65535 {
		cfg.IPCPort = 27841
	}
	if cfg.UDPPort < 1024 || cfg.UDPPort > 65535 {
		cfg.UDPPort = 27850
	}
	if cfg.Language != "en" && cfg.Language != "ja" && cfg.Language != "zh" {
		cfg.Language = "en"
	}
	if cfg.Rules.CpuDifficulty < 0 || cfg.Rules.CpuDifficulty > 3 {
		cfg.Rules.CpuDifficulty = 1
	}
	if cfg.Rules.BGM < 0 || cfg.Rules.BGM > BGMIndexRandom {
		cfg.Rules.BGM = 0
	}
	if len(cfg.P1Team) == 0 {
		cfg.P1Team = []int{1, 2, 3, 4, 28}
	}
	if len(cfg.P2Team) == 0 {
		cfg.P2Team = []int{15, 24, 17, 19, 25}
	}
	return cfg
}

func SaveLobbyConfig(path string, cfg LobbyConfig) error {
	if path == "" {
		path = DefaultConfigPath()
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// CreateVsCpuShortcut writes a 1-click batch launcher next to SBX_PvP_Lobby.exe
// that boots SBXtream.exe straight into VS CPU with the saved team & custom ruleset.
func CreateVsCpuShortcut(lobbyDir string) (string, error) {
	if lobbyDir == "" {
		if exe, err := os.Executable(); err == nil {
			lobbyDir = filepath.Dir(exe)
		} else if wd, err := os.Getwd(); err == nil {
			lobbyDir = wd
		}
	}
	batPath := filepath.Join(lobbyDir, "Launch_SBX_VS_CPU.bat")
	content := "@echo off\r\n" +
		"cd /d \"%~dp0\"\r\n" +
		"start \"\" \"%~dp0SBX_PvP_Lobby.exe\" --vs-cpu\r\n"
	if err := os.WriteFile(batPath, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write shortcut failed: %w", err)
	}
	return batPath, nil
}
