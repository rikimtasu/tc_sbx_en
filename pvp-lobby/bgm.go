package main

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	BGMIndexRandom = 28 // Matches SBXtream.exe VSCPU Random BGM slot (0..27 + 28=Random)
	MaxBGMKeyLen   = 31 // StageData+0x238 is a 32-byte buffer (31 ASCII chars + NUL)
)

// BGMTrack describes a selectable in-game or user-imported custom BGM track.
type BGMTrack struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Category  string `json:"category"` // "vscpu", "extra", "custom"
	VSIndex   int    `json:"vs_index"` // 0..27 for official VS CPU BGMs, -1 otherwise
	Format    string `json:"format,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
	FilePath  string `json:"-"`
}

// BuiltinVSCPUBGMKeys mirrors the exact 28-entry pointer table at 0x005CD670 in SBXtream.exe v1.19.
var BuiltinVSCPUBGMKeys = []string{
	"BGM001",
	"BGM002",
	"BGM003",
	"BGM004",
	"BGM005",
	"BGM006",
	"BGM007",
	"BGM_P013",
	"BGM_P015",
	"BGM_W001R",
	"BGM_W002R",
	"BGM_W003R",
	"BGM_W004R",
	"BGM_P001",
	"BGM_P002",
	"BGM_P003",
	"BGM_P004",
	"BGM_P005",
	"BGM_P016",
	"BGM_P017",
	"BGM_P011",
	"BGM_P012",
	"star_inst",
	"sbop_full",
	"sbop_iyashi",
	"fortune_full",
	"mirakuru_onvo_201",
	"BGM_P018",
}

// BuiltinVSCPUBGMs returns all 28 official VS CPU battle BGMs.
func BuiltinVSCPUBGMs() []BGMTrack {
	out := make([]BGMTrack, 0, len(BuiltinVSCPUBGMKeys))
	for i, key := range BuiltinVSCPUBGMKeys {
		name := key
		if i < len(BGMNames) {
			name = BGMNames[i]
		}
		out = append(out, BGMTrack{
			Key:      key,
			Name:     name,
			Category: "vscpu",
			VSIndex:  i,
		})
	}
	return out
}

// BuiltinExtraBGMs lists curated bonus OST tracks verified present in bgm.dat / extendSBX110.dat.
var BuiltinExtraBGMs = []BGMTrack{
	{Key: "BGM_P014", Name: "PSS Battle Arrange (P014)", Category: "extra", VSIndex: -1},
	{Key: "BGM_P021", Name: "PSS Stage Theme I (P021)", Category: "extra", VSIndex: -1},
	{Key: "BGM_P022", Name: "PSS Stage Theme II (P022)", Category: "extra", VSIndex: -1},
	{Key: "BGM_P023", Name: "PSS Stage Theme III (P023)", Category: "extra", VSIndex: -1},
	{Key: "BGM_P101", Name: "Crusaders Arrange I (P101)", Category: "extra", VSIndex: -1},
	{Key: "BGM_P102", Name: "Crusaders Arrange II (P102)", Category: "extra", VSIndex: -1},
	{Key: "BGM_P103", Name: "Crusaders Arrange III (P103)", Category: "extra", VSIndex: -1},
	{Key: "BGM_P201", Name: "Special Stage Theme (P201)", Category: "extra", VSIndex: -1},
	{Key: "BGM_N001a", Name: "Patinyan Theme (N001a)", Category: "extra", VSIndex: -1},
	{Key: "BGM_W005", Name: "Boss Confrontation (W005)", Category: "extra", VSIndex: -1},
	{Key: "BGM_W007", Name: "Climax Battle (W007)", Category: "extra", VSIndex: -1},
	{Key: "BGM008_1", Name: "Original Battle Theme (008)", Category: "extra", VSIndex: -1},
	{Key: "BGM020", Name: "Dramatic Event (020)", Category: "extra", VSIndex: -1},
	{Key: "BGM_TRUST", Name: "Trust (Ending Theme)", Category: "extra", VSIndex: -1},
	{Key: "BGM_FC27DQ", Name: "Chiptune Boss Arrange (FC27DQ)", Category: "extra", VSIndex: -1},
	{Key: "BGM_FC21", Name: "8-bit Chiptune I (FC21)", Category: "extra", VSIndex: -1},
	{Key: "BGM_FC22", Name: "8-bit Chiptune II (FC22)", Category: "extra", VSIndex: -1},
	{Key: "BGM_FC24", Name: "8-bit Chiptune IV (FC24)", Category: "extra", VSIndex: -1},
	{Key: "BGM_FC26", Name: "8-bit Chiptune VI (FC26)", Category: "extra", VSIndex: -1},
	{Key: "sbop_oke", Name: "Hoshi no Yuuki (Off Vocal)", Category: "extra", VSIndex: -1},
	{Key: "mirakuru_karaoke_201", Name: "Miracle Milky Way (Off Vocal)", Category: "extra", VSIndex: -1},
}

type customBGMManifest struct {
	Tracks []BGMTrack `json:"tracks"`
}

// CustomBGMDir returns the non-destructive <game_dir>\bgm directory that
// SBXtream.exe checks via CreateFileA before falling back to bgm.dat.
func CustomBGMDir(gameExe string) string {
	g := strings.TrimSpace(gameExe)
	if g != "" {
		if info, err := os.Stat(g); err == nil {
			if info.IsDir() {
				return filepath.Join(g, "bgm")
			}
			return filepath.Join(filepath.Dir(g), "bgm")
		}
		if dir := filepath.Dir(g); dir != "" && dir != "." {
			return filepath.Join(dir, "bgm")
		}
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "bgm")
	}
	return "bgm"
}

func customBGMManifestPath(bgmDir string) string {
	return filepath.Join(bgmDir, "custom_bgm.json")
}

func loadCustomBGMManifest(bgmDir string) map[string]BGMTrack {
	res := make(map[string]BGMTrack)
	data, err := os.ReadFile(customBGMManifestPath(bgmDir))
	if err != nil {
		return res
	}
	var m customBGMManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return res
	}
	for _, tr := range m.Tracks {
		if tr.Key != "" {
			res[tr.Key] = tr
		}
	}
	return res
}

func saveCustomBGMManifest(bgmDir string, tracks []BGMTrack) error {
	if err := os.MkdirAll(bgmDir, 0o755); err != nil {
		return err
	}
	m := customBGMManifest{Tracks: tracks}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(customBGMManifestPath(bgmDir), data, 0o644)
}

func isValidEngineBGMKey(key string) bool {
	if len(key) == 0 || len(key) > MaxBGMKeyLen {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// ListCustomBGMs scans <game_dir>\bgm for valid .ogg/.wav files and merges
// friendly Unicode display names from custom_bgm.json.
func ListCustomBGMs(gameExe string) []BGMTrack {
	bgmDir := CustomBGMDir(gameExe)
	entries, err := os.ReadDir(bgmDir)
	if err != nil {
		return nil
	}
	meta := loadCustomBGMManifest(bgmDir)
	seen := make(map[string]bool)
	var out []BGMTrack

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".ogg" && ext != ".wav" {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if !isValidEngineBGMKey(stem) || seen[stem] {
			continue
		}
		seen[stem] = true
		info, _ := e.Info()
		var sz int64
		if info != nil {
			sz = info.Size()
		}
		displayName := stem
		if m, ok := meta[stem]; ok && strings.TrimSpace(m.Name) != "" {
			displayName = m.Name
		} else if strings.HasPrefix(stem, "c_") {
			displayName = strings.ReplaceAll(strings.TrimPrefix(stem, "c_"), "_", " ")
		}
		out = append(out, BGMTrack{
			Key:       stem,
			Name:      displayName,
			Category:  "custom",
			VSIndex:   -1,
			Format:    strings.TrimPrefix(ext, "."),
			SizeBytes: sz,
			FilePath:  filepath.Join(bgmDir, name),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// SanitizeCustomBGMKey builds a unique, engine-safe ASCII key ("c_<slug>", <= 28 chars)
// suitable for StageData+0x238 (32-byte buffer) and <game_dir>\bgm\<key>.(ogg|wav).
func SanitizeCustomBGMKey(baseName string, existing map[string]bool) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.ToLower(baseName) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
		if b.Len() >= 22 {
			break
		}
	}
	slug := strings.Trim(b.String(), "_")
	if slug == "" {
		sum := sha1.Sum([]byte(baseName))
		slug = "track_" + hex.EncodeToString(sum[:4])
	}
	baseKey := "c_" + slug
	if len(baseKey) > 26 {
		baseKey = baseKey[:26]
	}
	candidate := baseKey
	for n := 2; existing[candidate]; n++ {
		suf := fmt.Sprintf("_%d", n)
		prefix := baseKey
		if len(prefix)+len(suf) > MaxBGMKeyLen {
			prefix = prefix[:MaxBGMKeyLen-len(suf)]
		}
		candidate = prefix + suf
	}
	return candidate
}

func validateOggFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return fmt.Errorf("file too small to be valid OGG")
	}
	if string(hdr) != "OggS" {
		return fmt.Errorf("invalid OGG header (expected OggS)")
	}
	return nil
}

// validateNativePCMWAW verifies RIFF/WAVE header with PCM format (tag 1) and 1-2 channels,
// matching SBXtream.exe's native WAV loader at 0x004846D4..0x0048480A.
func validateNativePCMWAV(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	buf := make([]byte, 256)
	n, err := f.Read(buf)
	if err != nil && err != io.EOF {
		return false, err
	}
	if n < 44 || string(buf[0:4]) != "RIFF" || string(buf[8:12]) != "WAVE" {
		return false, fmt.Errorf("invalid WAV header (expected RIFF/WAVE)")
	}
	off := 12
	foundFmt := false
	foundData := false
	isPCM := false
	for off+8 <= n {
		cid := string(buf[off : off+4])
		csz := int(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
		if cid == "fmt " && off+8+16 <= n {
			foundFmt = true
			fmtTag := binary.LittleEndian.Uint16(buf[off+8 : off+10])
			ch := binary.LittleEndian.Uint16(buf[off+10 : off+12])
			bits := binary.LittleEndian.Uint16(buf[off+22 : off+24])
			if fmtTag == 1 && (ch == 1 || ch == 2) && (bits == 8 || bits == 16) {
				isPCM = true
			}
		} else if cid == "data" {
			foundData = true
			break
		}
		if csz < 0 {
			break
		}
		off += 8 + csz
		if csz%2 == 1 {
			off++
		}
	}
	return foundFmt && foundData && isPCM, nil
}

func findFFmpegPath() string {
	if exe, err := os.Executable(); err == nil {
		local := filepath.Join(filepath.Dir(exe), "ffmpeg.exe")
		if _, err := os.Stat(local); err == nil {
			return local
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}

func copyFileBytes(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(dst)
		return 0, err
	}
	return n, nil
}

// ImportCustomBGM imports an audio file (.ogg, .wav natively; .mp3/.flac/.m4a/.aac/.opus/.wma
// via ffmpeg auto-conversion) non-destructively into <game_dir>\bgm\.
func ImportCustomBGM(gameExe, srcPath, customTitle string) (BGMTrack, error) {
	srcPath = strings.Trim(strings.TrimSpace(srcPath), "\"")
	if srcPath == "" {
		return BGMTrack{}, fmt.Errorf("select an audio file to import")
	}
	info, err := os.Stat(srcPath)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return BGMTrack{}, fmt.Errorf("audio file not found or empty: %s", srcPath)
	}

	bgmDir := CustomBGMDir(gameExe)
	if err := os.MkdirAll(bgmDir, 0o755); err != nil {
		return BGMTrack{}, fmt.Errorf("failed to create bgm folder (%s): %w", bgmDir, err)
	}

	existingTracks := ListCustomBGMs(gameExe)
	existingKeys := make(map[string]bool, len(existingTracks))
	for _, tr := range existingTracks {
		existingKeys[tr.Key] = true
	}

	ext := strings.ToLower(filepath.Ext(srcPath))
	origStem := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	title := strings.TrimSpace(customTitle)
	if title == "" {
		title = origStem
	}
	key := SanitizeCustomBGMKey(title, existingKeys)

	var dstPath, outFmt string
	var outSize int64

	switch ext {
	case ".ogg":
		if err := validateOggFile(srcPath); err != nil {
			return BGMTrack{}, err
		}
		dstPath = filepath.Join(bgmDir, key+".ogg")
		outFmt = "ogg"
		outSize, err = copyFileBytes(srcPath, dstPath)
		if err != nil {
			return BGMTrack{}, err
		}

	case ".wav":
		nativeOK, verr := validateNativePCMWAV(srcPath)
		if verr != nil {
			return BGMTrack{}, verr
		}
		if nativeOK {
			dstPath = filepath.Join(bgmDir, key+".wav")
			outFmt = "wav"
			outSize, err = copyFileBytes(srcPath, dstPath)
			if err != nil {
				return BGMTrack{}, err
			}
		} else {
			ffmpeg := findFFmpegPath()
			if ffmpeg == "" {
				return BGMTrack{}, fmt.Errorf("WAV is not 16-bit PCM; install ffmpeg or convert to 16-bit PCM WAV / Ogg Vorbis")
			}
			dstPath, outFmt, outSize, err = transcodeCustomBGM(ffmpeg, srcPath, bgmDir, key)
			if err != nil {
				return BGMTrack{}, err
			}
		}

	case ".mp3", ".flac", ".m4a", ".aac", ".opus", ".wma":
		ffmpeg := findFFmpegPath()
		if ffmpeg == "" {
			return BGMTrack{}, fmt.Errorf("importing %s requires ffmpeg in PATH (or import .ogg / .wav directly)", ext)
		}
		dstPath, outFmt, outSize, err = transcodeCustomBGM(ffmpeg, srcPath, bgmDir, key)
		if err != nil {
			return BGMTrack{}, err
		}

	default:
		return BGMTrack{}, fmt.Errorf("unsupported audio format %q (supported: .ogg, .wav, .mp3, .flac, .m4a, .opus, .aac)", ext)
	}

	track := BGMTrack{
		Key:       key,
		Name:      title,
		Category:  "custom",
		VSIndex:   -1,
		Format:    outFmt,
		SizeBytes: outSize,
		FilePath:  dstPath,
	}

	updated := append(existingTracks, track)
	_ = saveCustomBGMManifest(bgmDir, updated)
	return track, nil
}

func transcodeCustomBGM(ffmpeg, srcPath, bgmDir, key string) (dstPath, outFmt string, outSize int64, err error) {
	// Prefer Ogg Vorbis (compact, native streaming in SBXtream via vorbisfile.dll)
	oggPath := filepath.Join(bgmDir, key+".ogg")
	cmd := exec.Command(ffmpeg, "-y", "-v", "error", "-i", srcPath, "-vn", "-ar", "44100", "-ac", "2", "-c:a", "libvorbis", "-q:a", "5", oggPath)
	if out, runErr := cmd.CombinedOutput(); runErr == nil {
		if st, serr := os.Stat(oggPath); serr == nil && st.Size() > 0 {
			return oggPath, "ogg", st.Size(), nil
		}
	} else {
		_ = os.Remove(oggPath)
		// Fallback to standard 16-bit PCM WAV (also natively supported by SBXtream)
		wavPath := filepath.Join(bgmDir, key+".wav")
		cmdWav := exec.Command(ffmpeg, "-y", "-v", "error", "-i", srcPath, "-vn", "-ar", "44100", "-ac", "2", "-c:a", "pcm_s16le", wavPath)
		if outWav, wavErr := cmdWav.CombinedOutput(); wavErr == nil {
			if st, serr := os.Stat(wavPath); serr == nil && st.Size() > 0 {
				return wavPath, "wav", st.Size(), nil
			}
		} else {
			_ = os.Remove(wavPath)
			return "", "", 0, fmt.Errorf("ffmpeg conversion failed: %s / %s", strings.TrimSpace(string(out)), strings.TrimSpace(string(outWav)))
		}
	}
	return "", "", 0, fmt.Errorf("ffmpeg produced empty output")
}

// DeleteCustomBGM removes an imported custom BGM file from <game_dir>\bgm\ and updates custom_bgm.json.
func DeleteCustomBGM(gameExe, key string) error {
	if !isValidEngineBGMKey(key) {
		return fmt.Errorf("invalid BGM key %q", key)
	}
	bgmDir := CustomBGMDir(gameExe)
	removed := false
	for _, ext := range []string{".ogg", ".wav"} {
		p := filepath.Join(bgmDir, key+ext)
		if err := os.Remove(p); err == nil {
			removed = true
		}
	}
	tracks := ListCustomBGMs(gameExe)
	var kept []BGMTrack
	for _, tr := range tracks {
		if tr.Key != key {
			kept = append(kept, tr)
		}
	}
	_ = saveCustomBGMManifest(bgmDir, kept)
	if !removed {
		return fmt.Errorf("custom BGM file not found for key %s", key)
	}
	return nil
}

// ResolveEngineBGMKey returns the engine BGM key string for a given CustomRules BGM selection.
// Returns "" when BGM == BGMIndexRandom (28) and bgmKey is empty.
func ResolveEngineBGMKey(bgmIdx int, bgmKey string) string {
	k := strings.TrimSpace(bgmKey)
	if k != "" && isValidEngineBGMKey(k) {
		return k
	}
	if bgmIdx >= 0 && bgmIdx < len(BuiltinVSCPUBGMKeys) {
		return BuiltinVSCPUBGMKeys[bgmIdx]
	}
	return ""
}

// ResolveBGMDisplayName returns a human-readable title for the active BGM selection.
func ResolveBGMDisplayName(bgmIdx int, bgmKey string, custom []BGMTrack) string {
	k := strings.TrimSpace(bgmKey)
	if k != "" {
		for _, tr := range custom {
			if tr.Key == k {
				return "[Custom] " + tr.Name
			}
		}
		for _, tr := range BuiltinExtraBGMs {
			if tr.Key == k {
				return tr.Name
			}
		}
		for i, bk := range BuiltinVSCPUBGMKeys {
			if bk == k && i < len(BGMNames) {
				return fmt.Sprintf("%02d. %s", i+1, BGMNames[i])
			}
		}
		return k
	}
	if bgmIdx == BGMIndexRandom {
		return "Random (Synced)"
	}
	if bgmIdx >= 0 && bgmIdx < len(BGMNames) {
		return fmt.Sprintf("%02d. %s", bgmIdx+1, BGMNames[bgmIdx])
	}
	return "01. " + BGMNames[0]
}
