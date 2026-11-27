"""PJADV PC (Twinkle Crusaders -Starlit Brave!! Xtream-) scenario extractor.

SBXtream stores its active v1.19 script inside ``extendSBX119.dat`` (GAMEDAT PAC2)
using PJADV_SF0001 bytecode and rolling-XOR obfuscated PJADV_TF0001 string pool.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import struct
import sys
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from tools.sbx.pac2 import Pac2Archive  # noqa: E402

DEFAULT_SCRIPT_DAT = r"D:\Video_Game\Visual Novel\Lillian\PSS\SBXtream\extendSBX119.dat"

CTRL_RE = re.compile(r"\\(?:n|[sS]\d{2})")
SAFE_NAME_RE = re.compile(r'[\\/:*?"<>|\x00-\x1f\u3000\s]+')

OP_MSG = 0x80000307
OP_MSG_ALT = 0x80000406
OP_OVERLAY = 0x03000303
OP_LABEL = 0xF0010005
OP_SCENE = 0x01000D02


def parse_textdata(td: bytes):
    if td[:12] != b"PJADV_TF0001":
        raise ValueError(f"Unexpected textdata magic: {td[:12]!r}")
    declared = struct.unpack_from("<I", td, 12)[0]
    entries: list[tuple[int, str]] = []
    off_to_idx: dict[int, int] = {}
    pos = 16
    while pos < len(td):
        end = td.find(b"\x00\x00", pos)
        if end < 0:
            raise ValueError(f"Missing 0x0000 terminator at {pos:#x}")
        off_to_idx[pos] = len(entries)
        entries.append((pos, td[pos:end].decode("cp932")))
        pos = end + 2
    if len(entries) != declared:
        raise ValueError(f"Parsed {len(entries)} strings, header declares {declared}")
    return entries, off_to_idx


def walk_scenario(sc: bytes):
    if sc[:12] != b"PJADV_SF0001":
        raise ValueError(f"Unexpected scenario magic: {sc[:12]!r}")
    insns = []
    p = 32
    while p < len(sc):
        w0 = struct.unpack_from("<I", sc, p)[0]
        wlen = w0 & 0xFF
        if wlen == 0 or p + wlen * 4 > len(sc):
            raise ValueError(f"Invalid instruction wordlen={wlen} at {p:#x}")
        insns.append((p, w0, struct.unpack_from(f"<{wlen}I", sc, p)))
        p += wlen * 4
    if p != len(sc):
        raise ValueError(f"Scenario walk ended at {p:#x} != {len(sc):#x}")
    return insns


def _sanitize_slug(text: str) -> str:
    s = text.split("###", 1)[0].strip()
    s = SAFE_NAME_RE.sub("_", s).strip("_")
    return s[:40] or "scene"


def _ctrl(text: str) -> list[str]:
    return CTRL_RE.findall(text)


def load_scenario_members(dat_path: str) -> tuple[bytes, bytes]:
    arc = Pac2Archive(dat_path)
    return arc.get_plain("textdata.bin"), arc.get_plain("scenario.dat")


def extract(dat_path: str, out_dir: str) -> dict[str, Any]:
    td_raw, sc_raw = load_scenario_members(dat_path)
    entries, off_to_idx = parse_textdata(td_raw)
    insns = walk_scenario(sc_raw)

    def get_str(off: int) -> str:
        return entries[off_to_idx[off]][1]

    blocks: list[dict[str, Any]] = []
    cur: dict[str, Any] = {
        "scene_op_off": None,
        "scene_td_off": None,
        "scene_raw": "preamble",
        "items": [],
    }

    for sc_off, w0, words in insns:
        if w0 == OP_SCENE:
            if cur["items"] or cur["scene_op_off"] is not None:
                blocks.append(cur)
            td_off = words[1]
            cur = {
                "scene_op_off": sc_off,
                "scene_td_off": td_off,
                "scene_raw": get_str(td_off),
                "items": [],
            }
        elif w0 in (OP_MSG, OP_MSG_ALT):
            spk_off, msg_off = words[2], words[3]
            if msg_off == 0:
                continue
            msg = get_str(msg_off)
            if msg.startswith("###"):
                continue
            spk = get_str(spk_off) if spk_off else None
            cur["items"].append({
                "kind": "dialogue",
                "sc_off": sc_off,
                "w0": w0,
                "spk_off": spk_off,
                "spk": spk,
                "msg_off": msg_off,
                "msg": msg,
            })
        elif w0 == OP_OVERLAY:
            msg_off = words[2]
            if msg_off == 0:
                continue
            msg = get_str(msg_off)
            if msg.startswith("###"):
                continue
            cur["items"].append({
                "kind": "overlay",
                "sc_off": sc_off,
                "w0": w0,
                "msg_off": msg_off,
                "msg": msg,
            })
        elif w0 == OP_LABEL:
            lbl_off = words[1]
            if lbl_off == 0:
                continue
            msg = get_str(lbl_off)
            if msg.startswith("###"):
                continue
            cur["items"].append({
                "kind": "label",
                "sc_off": sc_off,
                "w0": w0,
                "msg_off": lbl_off,
                "msg": msg,
            })

    if cur["items"] or cur["scene_op_off"] is not None:
        blocks.append(cur)

    out = Path(out_dir)
    gt_dir = out / "gt_input"
    meta_dir = out / "metadata"
    orig_dir = out / "original"
    for d in (gt_dir, meta_dir, orig_dir):
        d.mkdir(parents=True, exist_ok=True)
    (orig_dir / "textdata.bin").write_bytes(td_raw)
    (orig_dir / "scenario.dat").write_bytes(sc_raw)

    files_meta = []
    total_rows = total_chars = 0
    num = 0
    for blk in blocks:
        rows: list[dict[str, str]] = []
        slots: list[dict[str, Any]] = []
        s_raw = blk["scene_raw"]
        if blk["scene_op_off"] is not None and not s_raw.startswith("###") and s_raw.strip("\u3000 \t"):
            vis, suffix = (s_raw.split("###", 1) + [""])[:2] if "###" in s_raw else (s_raw, "")
            if "###" in s_raw:
                suffix = "###" + suffix
            if vis.strip("\u3000 \t"):
                rows.append({"message": vis})
                slots.append({
                    "kind": "scene_title",
                    "sc_off": blk["scene_op_off"],
                    "w0": OP_SCENE,
                    "msg_slot": 1,
                    "orig_msg_off": blk["scene_td_off"],
                    "orig_msg": vis,
                    "suffix": suffix,
                })
        for it in blk["items"]:
            if it["kind"] == "dialogue":
                obj = {}
                if it["spk"] is not None:
                    obj["name"] = it["spk"]
                obj["message"] = it["msg"]
                rows.append(obj)
                slots.append({
                    "kind": "dialogue",
                    "sc_off": it["sc_off"],
                    "w0": it["w0"],
                    "spk_slot": 2 if it["spk"] is not None else None,
                    "orig_spk_off": it["spk_off"],
                    "orig_spk": it["spk"],
                    "msg_slot": 3,
                    "orig_msg_off": it["msg_off"],
                    "orig_msg": it["msg"],
                    "ctrl": _ctrl(it["msg"]),
                })
            elif it["kind"] == "overlay":
                rows.append({"message": it["msg"]})
                slots.append({
                    "kind": "overlay",
                    "sc_off": it["sc_off"],
                    "w0": it["w0"],
                    "msg_slot": 2,
                    "orig_msg_off": it["msg_off"],
                    "orig_msg": it["msg"],
                    "ctrl": _ctrl(it["msg"]),
                })
            elif it["kind"] == "label":
                rows.append({"message": it["msg"]})
                slots.append({
                    "kind": "label",
                    "sc_off": it["sc_off"],
                    "w0": it["w0"],
                    "msg_slot": 1,
                    "orig_msg_off": it["msg_off"],
                    "orig_msg": it["msg"],
                    "ctrl": _ctrl(it["msg"]),
                })
        if not rows:
            continue
        num += 1
        fname = f"{num:04d}_{_sanitize_slug(s_raw)}.json"
        (gt_dir / fname).write_text(
            json.dumps(rows, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
        )
        total_rows += len(rows)
        total_chars += sum(len(r["message"]) for r in rows)
        files_meta.append({"file": fname, "scene_raw": s_raw, "count": len(rows), "slots": slots})

    manifest = {
        "engine": "PJADV_PC_SBX",
        "source": {"script_dat": str(dat_path)},
        "hashes": {
            "textdata.bin": hashlib.sha256(td_raw).hexdigest(),
            "scenario.dat": hashlib.sha256(sc_raw).hexdigest(),
        },
        "summary": {
            "json_files": len(files_meta),
            "entries": total_rows,
            "jp_chars": total_chars,
            "pool_strings": len(entries),
            "scenario_insns": len(insns),
        },
    }
    (meta_dir / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    (meta_dir / "scenario_slots.json").write_text(
        json.dumps(files_meta, ensure_ascii=False) + "\n", encoding="utf-8"
    )
    return manifest


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("extract", nargs="?")
    ap.add_argument("--script-dat", default=DEFAULT_SCRIPT_DAT)
    ap.add_argument("--out", default="work/sbx_extract")
    args = ap.parse_args()
    m = extract(args.script_dat, args.out)
    print(json.dumps(m["summary"], indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
