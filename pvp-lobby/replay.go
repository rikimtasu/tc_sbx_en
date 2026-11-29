package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const ReplayFormatVersion = 1

type ReplayTurn struct {
	Seq       uint32 `json:"seq"`
	Side      int    `json:"side"`
	Cmd       int    `json:"cmd"`
	LeaderIdx int    `json:"leader_idx"`
	TargetIdx int    `json:"target_idx"`
}

type ReplayRumble struct {
	Seq      uint32 `json:"seq"`
	P1Leader int    `json:"p1_leader"`
	P2Leader int    `json:"p2_leader"`
}

type ReplayEx struct {
	Seq          uint32 `json:"seq"`
	Side         int    `json:"side"`
	ExKey        uint32 `json:"ex_key"`
	TriggerFrame int    `json:"trigger_frame"`
}

// ReplayFile is a self-contained deterministic SBXtream battle recording.
type ReplayFile struct {
	Version    int            `json:"version"`
	RecordedAt string         `json:"recorded_at"`
	Mode       string         `json:"mode"` // "Hotseat 2P" or "GekkoNet PvP"
	P1Name     string         `json:"p1_name"`
	P2Name     string         `json:"p2_name"`
	Seed       uint32         `json:"seed"`
	Rules      CustomRules    `json:"rules"`
	P1Roster   []int          `json:"p1_roster"`
	P2Roster   []int          `json:"p2_roster"`
	Winner     int            `json:"winner"` // -1=unfinished, 0=P1, 1=P2, 2=Draw
	P1FinalHP  int            `json:"p1_final_hp"`
	P2FinalHP  int            `json:"p2_final_hp"`
	Turns      []ReplayTurn   `json:"turns"`
	Rumbles    []ReplayRumble `json:"rumbles"`
	ExEvents   []ReplayEx     `json:"ex_events"`

	// Runtime metadata (not serialized)
	FilePath string `json:"-"`
}

func DefaultReplaysDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "replays")
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, "replays")
	}
	return "replays"
}

func sanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_-")
	if out == "" {
		return "match"
	}
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}

func SaveReplayFile(dir string, rep *ReplayFile) (string, error) {
	if rep == nil {
		return "", fmt.Errorf("nil replay")
	}
	if dir == "" {
		dir = DefaultReplaysDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if rep.Version == 0 {
		rep.Version = ReplayFormatVersion
	}
	if rep.RecordedAt == "" {
		rep.RecordedAt = time.Now().Format(time.RFC3339)
	}

	ts := time.Now().Format("2006-01-02_150405")
	preset := rep.Rules.PresetName
	if preset == "" {
		preset = "Custom"
	}
	baseName := fmt.Sprintf("%s_%s_vs_%s_%s",
		ts,
		sanitizeFilename(rep.P1Name),
		sanitizeFilename(rep.P2Name),
		sanitizeFilename(preset),
	)
	fullPath := filepath.Join(dir, baseName+".sbxrep.json")
	for suffix := 2; ; suffix++ {
		if _, err := os.Stat(fullPath); os.IsNotExist(err) {
			break
		}
		fullPath = filepath.Join(dir, fmt.Sprintf("%s_%d.sbxrep.json", baseName, suffix))
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(fullPath, data, 0o644); err != nil {
		return "", err
	}
	rep.FilePath = fullPath
	return fullPath, nil
}

func LoadReplayFile(path string) (*ReplayFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rep ReplayFile
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	rep.FilePath = path
	return &rep, nil
}

func ListReplayFiles(dir string) []*ReplayFile {
	if dir == "" {
		dir = DefaultReplaysDir()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []*ReplayFile
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".sbxrep.json") {
			continue
		}
		if rep, err := LoadReplayFile(filepath.Join(dir, e.Name())); err == nil {
			out = append(out, rep)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RecordedAt > out[j].RecordedAt
	})
	return out
}

func (r *ReplayFile) WinnerLabel() string {
	switch r.Winner {
	case 0:
		return fmt.Sprintf("P1 (%s) Won", r.P1Name)
	case 1:
		return fmt.Sprintf("P2 (%s) Won", r.P2Name)
	case 2:
		return "Draw"
	default:
		return "In Progress / Partial"
	}
}

func (r *ReplayFile) RosterSummary(ids []int) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if ch, ok := FindCharacterByID(id); ok {
			names = append(names, ch.Name)
		}
	}
	return strings.Join(names, ", ")
}
