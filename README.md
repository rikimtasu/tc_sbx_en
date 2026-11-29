# Twinkle☆Crusaders -Starlit Brave!! Xtream- (SBXtream) — English Translation & GekkoNet PvP Netplay Project

Non-destructive English translation patch and **GekkoNet-powered PC PvP Netplay + Custom Rules mod** for **Twinkle☆Crusaders -Starlit Brave!! Xtream-** (PC v1.19, `SBXtream.exe` / `extendSBX119.dat`), supporting both **English-Patched v1.19** and **Japanese Original v1.19** (including direct JP ↔ EN cross-play).

## PC Networked PvP & Custom Rules (Powered by GekkoNet)

- **GekkoNet Rollback Netcode Core ([HeatXD/GekkoNet](https://github.com/HeatXD/GekkoNet)):** Built as a standalone 32-bit `GekkoNet.dll` loaded dynamically by `winmm.dll` directly inside `SBXtream.exe`. Uses GekkoNet's P2P UDP transport (`gekko_default_adapter`), redundant input framing, automatic handshake/disconnect detection, configurable local input delay (`0–15f`), and built-in checksum desync verification (`GekkoSaveEvent` / `GekkoDesyncDetected`) running in GekkoNet's deterministic lockstep mode (`max_input_prediction_window = 0`) for SBXtream's closed-source battle engine.
- **Live Ping & Input Delay Display:**
  - **In-Game Direct3D9 HUD Overlay (`pvp_hud.c`):** Resource-free screen-space translucent pill rendered right before `IDirect3DDevice9::EndScene` showing color-coded live `PING`, `AVG`, `JIT`, `DLY`, and `STALLS` (with **`F9` / `F10`** hotkeys to adjust input delay live mid-match).
  - **Lobby GUI Telemetry (`pvp-lobby/`):** Live header ping/delay badge, pre-match lobby RTT, live GekkoNet UDP metrics (`Ping`, `Avg`, `Jitter`, `Delay`, `Frames Ahead`, `Stalls`, `TX/RX KB/s`), and `−` / `+` live delay controls.
- **Gameplay & Rules Features:**
  - **Direct-to-Battle Launch:** Skips Title, Character Select, and Stage Select screens straight into battle with Team Builder rosters.
  - **Zero-IP Radmin VPN / LAN Room Browser:** Host automatically broadcasts room beacons across every active IPv4 subnet (including Radmin VPN `26.255.255.255`, LAN, and localhost); Guests click **Join Room** with zero IP typing (optional collapsible Manual IP fallback).
  - **Quick VS CPU Boot Shortcut:** Boot `SBXtream.exe` straight into VS CPU (native CPU AI on Side 1) with your current Team Builder rosters and Custom Ruleset via the 1-click **Quick VS CPU (Team + Rules)** button, **`--vs-cpu`** CLI flag, or **Create VS CPU Shortcut (.bat)** (`Launch_SBX_VS_CPU.bat` backed by `pvp_config.json`).
  - **Local Replay Recording & Playback:** Auto-records Online GekkoNet PvP matches by default to `replays/*.sbxrep.json` (Local/Hotseat auto-recording is off by default, toggleable in the **Replays** tab, with manual **Save Current Match** always available) and plays them back live inside `SBXtream.exe` (`REPLAY | TURN X/Y` HUD).
  - **Multilingual Lobby GUI (`EN` / `日本語` / `中文`) + Live Translation Editor:** Switch UI language live in the header and customize any UI label via the built-in **6. Translations** tab or by editing `locales/{en,ja,zh}.json` directly.
  - **Canonical Sides + Local Hotseat 2P:** Host = Side 0 (Left), Guest = Side 1 (Right), plus 1-PC Local Hotseat 2P testing mode and optional multi-instance launch (`SBX_PVP_MULTI=1`).
  - **Side-1 Battle UI Fixes:** Blits Side-1 acting nameplates into `BattleCommandPanel` and dynamically rebuilds target-select nameplates/bar colors for Side-1 turns.
  - **Secret Simultaneous Rumble & EX Sync:** Both players pick Rumble leaders simultaneously without revealing choices, and EX timing windows replay on the exact trigger frame.
  - **Custom Rulesets:** Synchronized presets (`Standard 15-Cost`, `Turbo EX Blitz`, `Sudden Death`, `No-Unison 1v1`, `High-Cost Chaos`, `Vanilla 5v5`), HP/EP/damage/speed/stun/time/stage/BGM overrides, 39-character Team Builder, and Banlist.
- **Japanese Original v1.19 Support:** `winmm.dll` auto-detects `extendSBX_EN.dat` (or `SBX_PVP_ONLY=1`), skipping the English text engine patch on untouched Japanese Original v1.19 installs while keeping full PvP, GekkoNet, Custom Rules, and D3D9 HUD support. `SBX_PvP_Lobby.exe` includes a 1-click **Install PvP DLLs** button for both JP Original 1.19 and EN 1.19 folders.
- **Zero Impact on Normal Play:** Single-player Story, Brave Mode, and unarmed `VS CPU` remain completely untouched.

## Workspace Layout

- `glossary/` — Unified character & term glossaries (`speakers.json`, `gpt_dict_characters.txt`, `gpt_dict_terms.txt`, `scene_titles.json`, `characters.md`, `terms.md`) combining `TC_PSS` with all 11 SBXtream crossover guest speakers (`Sakuyahime`, `Kayoko`, `Feena`, `Yui`, `Suzuno`, `Temari`, `Chelsea`, `Rin`, `Saber`, `Macaron`, `Tsubame`).
- `patch-src/` — Native 32-bit `winmm.dll` proxy targeting `SBXtream.exe` v1.19 (auto-detecting **EN 1.19 Patched** vs **Japanese Original 1.19** via `extendSBX_EN.dat` / `SBX_PVP_ONLY`), combining the Barlow Semi Condensed English text engine with the **GekkoNet UDP PvP, Local Hotseat 2P, Custom Rules, Side-1 UI nameplate/target fixes, and resource-free D3D9 Ping & Delay HUD** (`pvp_mod.c`, `pvp_hud.c`, `build_gekko.py`, `tc_sbx_patch.log`).
- `third_party/GekkoNet/` — Vendored [HeatXD/GekkoNet](https://github.com/HeatXD/GekkoNet) C++20 P2P netcode library built as a standalone 32-bit `GekkoNet.dll` (`python patch-src/build_gekko.py`).
- `pvp-lobby/` — Pure-Go native GUI lobby app (`SBX_PvP_Lobby.exe`, `CGO_ENABLED=0` via `mygo`) for **Local Hotseat 2P** and **2-PC GekkoNet UDP PvP** (Host = P1 Left, Guest = P2 Right, with JP 1.19 Original & EN 1.19 cross-play) featuring direct-to-battle launch, 1-click PvP DLL installer, live **Ping / Jitter / Input Delay (`0–15f`, in-game `F9`/`F10`) / Stalls** telemetry, synchronized **Custom Rulesets**, 6 presets, 39-character Team Builder, Banlist editor, secret simultaneous Rumble picks, and EX timing sync.
- `tools/sbx/` — `GAMEDAT PAC2` archive tools, `EPA` image codec, `PJADV` script extractor/packer, multi-source reuse porter, validator, QC scanner, release zip builder, and Tier 1 + Tier 2 UI localization scripts (`tools/sbx/ui/`).
- `work/sbx_extract/` — Pristine extracted v1.19 Japanese script (`gt_input/`, `metadata/`, `original/` — `1,201` rows across 2 scenes).
- `work/sbx_trans/` — Active English translation JSONs (`gt_output/` — `1,201 / 1,201` translated: `886` ported from `TC_PSS`/`TC_Remaster`/`GoGo` + `315` newly translated SBX lines), `port_report.json`, `validation.json`, `worklist_summary.json`.
- `work/ui_orig/`, `work/ui_en/`, `work/ui_epa_out/` — Extracted original SBX UI `.EPA`s + metadata (`562` sheets), `313` localized PNGs (`92` pixel-identical reused from `TC_PSS` + `64` Tier 1 + `157` Tier 2), and round-trip verified `.EPA` outputs.
- `work/sbx_build/` — Built non-destructive override archive (`extendSBX_EN.dat`: `scenario.dat`, `textdata.bin`, `GAME.ini` with English window title, and `313` localized `.EPA`s) and `build_report.json`.
- `patcher/` — Cross-platform pure-Go native GUI & CLI patcher built with [`github.com/egoist/mygo`](https://github.com/egoist/mygo) (`CGO_ENABLED=0`, no WebView dependency) for Windows, Linux / Steam Deck, and macOS: PE v1.19 verification, SHA-256 integrity checks, case-insensitive filesystem support, CRLF/CP932-safe `archive.ini` patching, drag-and-drop folder selection, and Wine/Proton `winmm=native,builtin` DLL override helpers.
- `dist/` — Distributable release folder and zip (`TC_SBX_EN_Patch_v0.1.zip`) with `extendSBX_EN.dat`, `winmm.dll`, `patch_manifest.json`, cross-platform `SBX_Patcher` binaries (`Windows`, `Linux amd64/arm64`, `macOS arm64/amd64`), and `README.txt` with SHA-256 checksums.
- `tests/` — Automated verification tests (`test_engine_sigs.py`).

## Common Commands

```powershell
# 1. Build 32-bit GekkoNet.dll + winmm.dll and verify SBXtream.exe hook signatures
python patch-src/build_gekko.py
python patch-src/build.py
python -m unittest discover -s tests -v

# 2. Extract pristine v1.19 script from extendSBX119.dat
python tools/sbx/scenario.py extract --out work/sbx_extract

# 3. Port reused translations, apply SBX-specific translations, and apply QC fixes
python tools/sbx/reuse_port.py
python tools/sbx/apply_sbx_trans.py
python tools/sbx/apply_qc_fixes.py

# 4. Validate translation JSONs, worklist, and QC checks
python tools/sbx/validate.py
python tools/sbx/worklist.py
python tools/sbx/qc_scan.py

# 5. Extract UI assets, reuse pixel-identical TC_PSS sheets, and regenerate Tier 1 + Tier 2 UI PNGs
python tools/sbx/dump_ui_rects.py
python tools/sbx/extract_ui_assets.py
python tools/sbx/ui/loc_tier1_menus.py
python tools/sbx/ui/loc_tier1_select.py
python tools/sbx/ui/loc_tier1_results_cards.py
python tools/sbx/ui/loc_tier2_ex_and_trophies.py
python tools/sbx/ui/loc_tier2_nld_names.py
python tools/sbx/ui/loc_tier2_status_cards.py

# 6. Encode all 313 .EPA assets, pack extendSBX_EN.dat, and run full round-trip verification
python tools/sbx/ui/pack_ui.py        # add --install to copy into game dir and prepend archive.ini

# 7. Test the cross-platform MyGo GUI patcher and build distributable patch zip (dist/TC_SBX_EN_Patch_v0.1.zip)
go -C patcher test -v ./...
python tools/sbx/build_patch.py --version v0.1

# 8. Test and build the PC Networked PvP & Custom Rules Lobby GUI (pvp-lobby/SBX_PvP_Lobby.exe)
go -C pvp-lobby test -v ./...
$env:CGO_ENABLED="0"; go -C pvp-lobby build -ldflags="-H=windowsgui" -o SBX_PvP_Lobby.exe .
```

## Non-Destructive Deployment

1. Extract the release zip and run the native GUI patcher for your OS (`SBX_Patcher.exe` on Windows, `./SBX_Patcher-linux-amd64` on Linux/Steam Deck, or `./SBX_Patcher-macos-arm64` / `-macos-amd64` on macOS) — or use its headless CLI (`--install --game <path>` / `--uninstall --game <path>`).
2. Select or drag-and-drop your Twinkle Crusaders Starlit Brave Xtream v1.19 game folder and click **Install Patch**. It backs up `archive.ini` to `archive.ini.orig`, copies `extendSBX_EN.dat` and `winmm.dll`, and prepends `file=extendSBX_EN.dat` to `archive.ini` with Windows CRLF endings.
3. On **Linux / Steam Deck / macOS** (Wine, Proton, Lutris, CrossOver, Whisky), enable the patcher's Wine/Proton `winmm=native,builtin` `user.reg` override or launch with `WINEDLLOVERRIDES="winmm=n,b" %command%`.
4. Original `.dat` files and `SBXtream.exe` remain completely untouched; `tc_sbx_patch.log` is written on startup to confirm all hooks attached cleanly.
