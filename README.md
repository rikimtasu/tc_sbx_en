# Twinkle☆Crusaders -Starlit Brave!! Xtream- (SBXtream) — English Translation Project

Non-destructive English translation patch for **Twinkle☆Crusaders -Starlit Brave!! Xtream-** (PC v1.19, `SBXtream.exe` / `extendSBX119.dat`), built by reusing engine hooks, tools, glossaries, script translations, and pixel-identical UI assets from `TC_PSS` (with `TC_Remaster` and `Twinkle_Crusaders_GoGo` as secondary fallbacks).

## Workspace Layout

- `glossary/` — Unified character & term glossaries (`speakers.json`, `gpt_dict_characters.txt`, `gpt_dict_terms.txt`, `scene_titles.json`, `characters.md`, `terms.md`) combining `TC_PSS` with all 11 SBXtream crossover guest speakers (`Sakuyahime`, `Kayoko`, `Feena`, `Yui`, `Suzuno`, `Temari`, `Chelsea`, `Rin`, `Saber`, `Macaron`, `Tsubame`).
- `patch-src/` — Native 32-bit `winmm.dll` proxy targeting `SBXtream.exe` (`TimeDateStamp=0x51caac26`, `SizeOfImage=0x450000`), embedding Barlow Semi Condensed proportional glyph rendering, pixel-accurate English word-wrap, 2x line-slot expansion, backlog ASCII/word-wrap fixes, and save/load thumbnail ASCII fix (`tc_sbx_patch.log`).
- `tools/sbx/` — `GAMEDAT PAC2` archive tools, `EPA` image codec, `PJADV` script extractor/packer, multi-source reuse porter, validator, QC scanner, release zip builder, and Tier 1 + Tier 2 UI localization scripts (`tools/sbx/ui/`).
- `work/sbx_extract/` — Pristine extracted v1.19 Japanese script (`gt_input/`, `metadata/`, `original/` — `1,201` rows across 2 scenes).
- `work/sbx_trans/` — Active English translation JSONs (`gt_output/` — `1,201 / 1,201` translated: `886` ported from `TC_PSS`/`TC_Remaster`/`GoGo` + `315` newly translated SBX lines), `port_report.json`, `validation.json`, `worklist_summary.json`.
- `work/ui_orig/`, `work/ui_en/`, `work/ui_epa_out/` — Extracted original SBX UI `.EPA`s + metadata (`562` sheets), `313` localized PNGs (`92` pixel-identical reused from `TC_PSS` + `64` Tier 1 + `157` Tier 2), and round-trip verified `.EPA` outputs.
- `work/sbx_build/` — Built non-destructive override archive (`extendSBX_EN.dat`: `scenario.dat`, `textdata.bin`, `GAME.ini` with English window title, and `313` localized `.EPA`s) and `build_report.json`.
- `dist/` — Distributable release folder and zip (`TC_SBX_EN_Patch_v0.1.zip`) with `extendSBX_EN.dat`, `winmm.dll`, `apply_patch.bat`, `uninstall_patch.bat`, and `README.txt` with SHA-256 checksums.
- `tests/` — Automated verification tests (`test_engine_sigs.py`).

## Common Commands

```powershell
# 1. Build 32-bit winmm.dll engine patch and verify SBXtream.exe hook signatures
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

# 7. Build distributable patch zip (dist/TC_SBX_EN_Patch_v0.1.zip)
python tools/sbx/build_patch.py --version v0.1
```

## Non-Destructive Deployment

1. Copy `extendSBX_EN.dat` and `winmm.dll` into your Twinkle Crusaders Starlit Brave Xtream v1.19 game folder (next to `SBXtream.exe`).
2. Back up `archive.ini` to `archive.ini.orig` and prepend `file=extendSBX_EN.dat` as line 1 of `archive.ini` (or run `apply_patch.bat` from the release zip / `python tools/sbx/ui/pack_ui.py --install`).
3. Original `.dat` files and `SBXtream.exe` remain completely untouched; `tc_sbx_patch.log` is written on startup to confirm all hooks attached cleanly.
