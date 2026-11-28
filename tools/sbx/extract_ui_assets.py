"""Extract SBXtream UI/Battle/Select/Card/EX/Trophy .EPA assets to work/ui_orig/
and directly reuse pixel-identical localized PNGs from TC_PSS (primary) and TC_Remaster (fallback).
"""
from __future__ import annotations

import json
import re
import shutil
import struct
import sys
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path
from PIL import Image

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
from tools.sbx.epa import decode_epa  # noqa: E402

SBX_DIR = Path(r"D:\Video_Game\Visual Novel\Lillian\PSS\SBXtream")
PSS_ORIG = Path(r"D:\Documents\TC_PSS\work\ui_orig")
PSS_EN = Path(r"D:\Documents\TC_PSS\work\ui_en")
REM_ORIG = Path(r"D:\Documents\TC_Remaster\work\ui_orig")
REM_EN = Path(r"D:\Documents\TC_Remaster\work\ui_en")

OUT_ORIG = ROOT / "work" / "ui_orig"
OUT_EN = ROOT / "work" / "ui_en"
MANIFEST_PATH = ROOT / "work" / "ui_manifest.json"


def _norm(p: Path) -> str:
    s = p.stem.lower()
    return s[:-4] if s.endswith(".epa") else s


def classify_target_ui(kl: str, pss_en_stems: set[str], rem_en_stems: set[str]) -> str | None:
    if not kl.endswith(".epa"):
        return None
    stem = kl[:-4]
    if stem in pss_en_stems:
        return "shared_pss"
    if stem in rem_en_stems:
        return "shared_remaster"
    # Tier 1: Core menus, title, save/load, mode select, char/stage/team select, results, cards
    if kl.startswith((
        "sb_main_", "sb_title_", "sbx_", "sbb_", "sys_sbx",
        "sb_status_files", "sb_status_bg", "sb_tuto_",
    )):
        return "tier1_menu_mode"
    if kl.startswith("btx_") and not re.match(r"^btx_cs_char\d", kl):
        return "tier1_select"
    if kl.startswith(("btl_res_", "btl_bonus_")) or kl in (
        "btr_files01.epa", "btr_main.epa", "btr_conganime.epa",
    ) or kl.startswith("btr_mvp_name"):
        return "tier1_results"
    if kl.startswith((
        "card_config_", "card_files", "card_mes_", "card_num_", "card_rank",
    )):
        return "tier1_cards"
    # Tier 2: Battle status/skill cards, EX names, loading nameplates, trophies, status char buttons
    if kl.startswith("btl_status_"):
        return "tier2_btl_status"
    if kl.startswith("btl_exname_"):
        return "tier2_exname"
    if kl.startswith("btl_nld_") and kl.endswith("_name.epa"):
        return "tier2_nld_name"
    if kl.startswith("trophy_"):
        return "tier2_trophy"
    if kl.startswith("sb_status_btn_ch") and kl.endswith(("a.epa", "c.epa")):
        return "tier2_sb_status_btn"
    return None


def main() -> int:
    OUT_ORIG.mkdir(parents=True, exist_ok=True)
    OUT_EN.mkdir(parents=True, exist_ok=True)

    pss_orig_map = {_norm(p): p for p in PSS_ORIG.glob("*.png")}
    pss_en_map = {_norm(p): p for p in PSS_EN.glob("*.png")}
    rem_orig_map = {_norm(p): p for p in REM_ORIG.rglob("*.png")} if REM_ORIG.exists() else {}
    rem_en_map = {_norm(p): p for p in REM_EN.rglob("*.png")} if REM_EN.exists() else {}

    pss_stems = set(pss_en_map.keys())
    rem_stems = set(rem_en_map.keys())

    ini_lines = (SBX_DIR / "archive.ini").read_text(encoding="cp932").splitlines()
    archives = [
        SBX_DIR / ln.split("=", 1)[1].strip()
        for ln in ini_lines
        if ln.strip().lower().startswith("file=") and "extendsbx_en" not in ln.lower()
    ]

    active: dict[str, tuple[Path, str, int, int, str]] = {}
    for ap in archives:
        if not ap.exists():
            continue
        with open(ap, "rb") as f:
            if f.read(12) != b"GAMEDAT PAC2":
                continue
            cnt = struct.unpack("<I", f.read(4))[0]
            names_raw = f.read(cnt * 32)
            tbl_raw = f.read(cnt * 8)
            base = 0x10 + cnt * 32 + cnt * 8
            for i in range(cnt):
                nm = names_raw[i * 32 : (i + 1) * 32].split(b"\0", 1)[0].decode("cp932", errors="replace")
                kl = nm.lower()
                if kl in active:
                    continue
                cat = classify_target_ui(kl, pss_stems, rem_stems)
                if cat is not None:
                    off, sz = struct.unpack_from("<II", tbl_raw, i * 8)
                    active[kl] = (ap, nm, base + off, sz, cat)

    manifest: dict[str, list] = {
        "reused_pss_identical": [],
        "reused_remaster_identical": [],
        "needs_localization": [],
    }
    by_cat: dict[str, int] = {}

    for kl, (ap, nm, off, sz, cat) in sorted(active.items()):
        with open(ap, "rb") as f:
            f.seek(off)
            raw = f.read(sz)
        img, header = decode_epa(raw)
        orig_png = OUT_ORIG / f"{nm}.png"
        img.save(orig_png)

        meta = {
            "name": nm,
            "archive": ap.name,
            "category": cat,
            "size": list(img.size),
            "mode": img.mode,
            "header": {
                "mode": header.mode,
                "color_type": header.color_type,
                "width": header.width,
                "height": header.height,
                "offset_x": header.offset_x,
                "offset_y": header.offset_y,
                "extra_bytes_hex": header.extra_bytes.hex(),
            },
        }
        (OUT_ORIG / f"{nm}.meta.json").write_text(json.dumps(meta, indent=2) + "\n", encoding="utf-8")

        stem = kl[:-4]
        p_rgba = img.convert("RGBA")
        reused = False
        if stem in pss_en_map and stem in pss_orig_map:
            r_orig = Image.open(pss_orig_map[stem]).convert("RGBA")
            if p_rgba.size == r_orig.size and p_rgba.tobytes() == r_orig.tobytes():
                shutil.copy2(pss_en_map[stem], OUT_EN / f"{nm}.png")
                manifest["reused_pss_identical"].append(meta)
                reused = True
        if not reused and stem in rem_en_map and stem in rem_orig_map:
            r_orig = Image.open(rem_orig_map[stem]).convert("RGBA")
            if p_rgba.size == r_orig.size and p_rgba.tobytes() == r_orig.tobytes():
                shutil.copy2(rem_en_map[stem], OUT_EN / f"{nm}.png")
                manifest["reused_remaster_identical"].append(meta)
                reused = True
        if not reused:
            manifest["needs_localization"].append(meta)
            by_cat[cat] = by_cat.get(cat, 0) + 1

    MANIFEST_PATH.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({
        "total_extracted": len(active),
        "reused_pss_identical": len(manifest["reused_pss_identical"]),
        "reused_remaster_identical": len(manifest["reused_remaster_identical"]),
        "needs_localization_total": len(manifest["needs_localization"]),
        "needs_localization_by_cat": by_cat,
    }, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
