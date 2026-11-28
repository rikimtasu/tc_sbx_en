"""Dump exact filepos=(x, y, w, h) UV rectangles from all SBXtream .def files into work/ui_rects.json."""
from __future__ import annotations

import json
import re
import struct
from collections import defaultdict
from pathlib import Path

SBX_DIR = Path(r"D:\Video_Game\Visual Novel\Lillian\PSS\SBXtream")
OUT_PATH = Path("work/ui_rects.json")

SRC_RE = re.compile(r"^src\s*=\s*(.+)$", re.I | re.M)
FP_RE = re.compile(r"^filepos\s*=\s*(-?\d+)\s*,\s*(-?\d+)\s*,\s*(-?\d+)\s*,\s*(-?\d+)", re.I | re.M)
XPOS_RE = re.compile(r"^xpos\s*=\s*(-?\d+)", re.I | re.M)
YPOS_RE = re.compile(r"^ypos\s*=\s*(-?\d+)", re.I | re.M)


def main() -> int:
    ini_lines = (SBX_DIR / "archive.ini").read_text(encoding="cp932").splitlines()
    archives = [
        SBX_DIR / ln.split("=", 1)[1].strip()
        for ln in ini_lines
        if ln.strip().lower().startswith("file=") and "extendsbx_en" not in ln.lower()
    ]

    seen_defs: set[str] = set()
    by_epa: dict[str, list[dict]] = defaultdict(list)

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
                if not kl.endswith(".def") or kl in seen_defs:
                    continue
                seen_defs.add(kl)
                off, sz = struct.unpack_from("<II", tbl_raw, i * 8)
                f.seek(base + off)
                txt = f.read(sz).decode("cp932", errors="replace")
                ms = SRC_RE.search(txt)
                mf = FP_RE.search(txt)
                if ms and mf:
                    src = ms.group(1).strip().lower()
                    x, y, w, h = (int(mf.group(k)) for k in range(1, 5))
                    entry: dict = {"def": nm, "rect": [x, y, w, h], "arc": ap.name}
                    mx = XPOS_RE.search(txt)
                    my = YPOS_RE.search(txt)
                    if mx and my:
                        entry["pos"] = [int(mx.group(1)), int(my.group(1))]
                    by_epa[src].append(entry)

    for k in by_epa:
        by_epa[k].sort(key=lambda r: (r["rect"][1], r["rect"][0], r["def"]))

    OUT_PATH.parent.mkdir(parents=True, exist_ok=True)
    OUT_PATH.write_text(json.dumps(by_epa, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"Indexed {sum(len(v) for v in by_epa.values())} .def rects across {len(by_epa)} .EPA sheets")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
