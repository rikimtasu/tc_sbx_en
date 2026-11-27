"""Encode all localized UI/Battle/Select/Card PNGs in work/ui_en/ to .EPA and pack extendSBX_EN.dat."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
import sys
import time
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT))
from tools.sbx.epa import EpaHeader, decode_epa, encode_epa  # noqa: E402
from tools.sbx.pac2 import Pac2Archive  # noqa: E402
from tools.sbx import pack as sbx_pack  # noqa: E402

ORIG_DIR = ROOT / "work" / "ui_orig"
EN_DIR = ROOT / "work" / "ui_en"
CACHE_DIR = ROOT / "work" / "ui_cache"
EPA_OUT_DIR = ROOT / "work" / "ui_epa_out"
BUILD_DIR = ROOT / "work" / "sbx_build"
WORK_SCRIPT_DIR = ROOT / "work" / "sbx_extract"
TRANS_DIR = ROOT / "work" / "sbx_trans" / "gt_output"


def _encode_one(job: tuple[str, str, int, int, int, int, int, int, str]) -> tuple[str, bytes, bool]:
    epa_name, png_path, w, h, mode, color_type, ox, oy, extra_hex = job
    raw_png = Path(png_path).read_bytes()
    hkey = hashlib.sha256(
        raw_png + f"|{mode}|{color_type}|{w}|{h}|{ox}|{oy}|{extra_hex}".encode()
    ).hexdigest()[:24]
    cache_file = CACHE_DIR / f"{hkey}.epa"
    if cache_file.is_file():
        return epa_name, cache_file.read_bytes(), True

    hdr = EpaHeader(mode, color_type, w, h, ox, oy, bytes.fromhex(extra_hex))
    img = Image.open(png_path).convert("RGBA")
    if img.size != (w, h):
        raise ValueError(f"{epa_name}: size {img.size} != expected {(w, h)}")
    enc = encode_epa(img, hdr)
    chk_img, chk_hdr = decode_epa(enc)
    if chk_img.size != (w, h):
        raise ValueError(f"{epa_name}: round-trip size mismatch {chk_img.size} != {(w, h)}")
    if (chk_hdr.mode, chk_hdr.color_type, chk_hdr.offset_x, chk_hdr.offset_y) != (mode, color_type, ox, oy):
        raise ValueError(f"{epa_name}: round-trip header mismatch")
    cache_file.write_bytes(enc)
    return epa_name, enc, False


def encode_all_ui() -> dict[str, bytes]:
    CACHE_DIR.mkdir(parents=True, exist_ok=True)
    if EPA_OUT_DIR.exists():
        shutil.rmtree(EPA_OUT_DIR)
    EPA_OUT_DIR.mkdir(parents=True, exist_ok=True)

    pngs = sorted(EN_DIR.glob("*.png"))
    jobs = []
    for png in pngs:
        if not png.name.lower().endswith(".epa.png"):
            continue
        epa_name = png.name[:-4]
        meta_path = ORIG_DIR / f"{epa_name}.meta.json"
        if not meta_path.is_file():
            raise FileNotFoundError(f"Missing original EPA metadata: {meta_path}")
        meta = json.loads(meta_path.read_text(encoding="utf-8"))
        hdr = meta.get("header", meta)
        member_name = meta.get("name", epa_name)
        jobs.append((
            member_name,
            str(png),
            int(hdr["width"]),
            int(hdr["height"]),
            int(hdr["mode"]),
            int(hdr["color_type"]),
            int(hdr["offset_x"]),
            int(hdr["offset_y"]),
            str(hdr["extra_bytes_hex"]),
        ))

    workers = max(1, min(os.cpu_count() or 4, 8))
    print(f"Encoding {len(jobs)} localized UI EPAs ({workers} workers)...", flush=True)
    t0 = time.perf_counter()
    encoded: dict[str, bytes] = {}
    cached_cnt = 0
    with ProcessPoolExecutor(max_workers=workers) as pool:
        for member_name, data, from_cache in pool.map(_encode_one, jobs):
            encoded[member_name] = data
            if from_cache:
                cached_cnt += 1
            (EPA_OUT_DIR / member_name).write_bytes(data)

    total_bytes = sum(len(v) for v in encoded.values())
    print(
        f"Encoded {len(encoded)} EPAs ({total_bytes:,} bytes, {cached_cnt} cached) "
        f"into {EPA_OUT_DIR} in {time.perf_counter() - t0:.1f}s",
        flush=True,
    )
    return encoded


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--encode-only", action="store_true")
    ap.add_argument("--no-verify", action="store_true")
    ap.add_argument("--install", action="store_true")
    ap.add_argument("--game", default=str(sbx_pack.DEFAULT_GAME))
    args = ap.parse_args()

    encoded = encode_all_ui()
    if args.encode_only:
        return 0

    t0 = time.perf_counter()
    report = sbx_pack.pack(
        TRANS_DIR,
        WORK_SCRIPT_DIR,
        BUILD_DIR,
        extra_dir=EPA_OUT_DIR,
    )
    print(json.dumps(report["stats"], indent=2), flush=True)
    if report["warnings"]:
        print("warnings:", report["warnings"][:10], flush=True)

    out_dat = BUILD_DIR / sbx_pack.PATCH_ARCHIVE_NAME
    if not args.no_verify:
        checked, mismatched = sbx_pack.verify(BUILD_DIR, TRANS_DIR)
        print(f"script verify: {checked} rows checked, {mismatched} mismatched", flush=True)
        if mismatched:
            return 1
        chk_arc = Pac2Archive(str(out_dat))
        epa_checked = 0
        for name, expected in encoded.items():
            actual = chk_arc.get(name)
            if actual != expected:
                raise ValueError(f"EPA readback mismatch in {out_dat.name}: {name}")
            epa_checked += 1
        print(
            f"epa verify: {epa_checked}/{len(encoded)} EPA members verified byte-for-byte "
            f"(total members in {out_dat.name}: {len(chk_arc.members)}, {out_dat.stat().st_size:,} bytes, "
            f"{time.perf_counter() - t0:.1f}s)",
            flush=True,
        )

    if args.install:
        sbx_pack.install_override(out_dat, Path(args.game))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
