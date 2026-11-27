"""Validate SBX translation JSONs before packing into extendSBX_EN.dat."""
from __future__ import annotations

import json
import re
import sys
from collections import Counter
from pathlib import Path

SBX_IN = Path("work/sbx_extract/gt_input")
META = Path("work/sbx_extract/metadata/scenario_slots.json")
TRANS = Path("work/sbx_trans")
OUT = TRANS / "validation.json"

CJK = re.compile(r"[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uff66-\uff9f]")
CTRL = re.compile(r"\\(?:n|[sS][0-9]{2})")
BLOCK = re.compile(r"\\\{[^{}]*\}")
STRAY_BACKSLASH = re.compile(r"\\(?![nNsS])")


def main() -> int:
    trans = Path(sys.argv[1]) if len(sys.argv) > 1 else TRANS / "gt_output"
    meta = {m["file"]: m["slots"] for m in json.loads(META.read_text(encoding="utf-8"))}
    problems: dict[str, list] = {
        "rowcount": [],
        "empty": [],
        "control": [],
        "encoding": [],
        "japanese_speaker": [],
        "markup": [],
    }
    untranslated: list[dict] = []
    stats: Counter = Counter()

    for path in sorted(SBX_IN.glob("*.json")):
        jp = json.loads(path.read_text(encoding="utf-8"))
        out_path = trans / path.name
        if not out_path.exists():
            problems["rowcount"].append({"scene": path.name, "jp": len(jp), "en": 0})
            continue
        en = json.loads(out_path.read_text(encoding="utf-8"))
        if len(jp) != len(en):
            problems["rowcount"].append({"scene": path.name, "jp": len(jp), "en": len(en)})
            continue
        slots = meta[path.name]
        for i, (a, b) in enumerate(zip(jp, en)):
            kind = slots[i]["kind"]
            stats["rows"] += 1
            msg = b.get("message")
            if not isinstance(msg, str) or not msg:
                problems["empty"].append({"scene": path.name, "row": i, "kind": kind})
                continue
            if [c.lower() for c in CTRL.findall(a["message"])] != [c.lower() for c in CTRL.findall(msg)]:
                problems["control"].append({
                    "scene": path.name, "row": i, "kind": kind,
                    "jp": a["message"][:60], "en": msg[:60],
                    "jp_ctrl": CTRL.findall(a["message"]), "en_ctrl": CTRL.findall(msg),
                })
            rest = BLOCK.sub("", msg)
            if r"\{" in rest or "}" in rest or STRAY_BACKSLASH.search(rest):
                problems["markup"].append({
                    "scene": path.name, "row": i, "text": msg[:60], "leftover": rest[:40]
                })
            try:
                msg.encode("cp932")
            except UnicodeEncodeError as exc:
                problems["encoding"].append({
                    "scene": path.name, "row": i, "text": msg[:40],
                    "char": msg[exc.start:exc.end],
                })
            name = b.get("name")
            if name and CJK.search(name):
                problems["japanese_speaker"].append({"scene": path.name, "row": i, "name": name})
            if kind != "label" and msg == a["message"] and CJK.search(msg):
                untranslated.append({"scene": path.name, "row": i, "kind": kind, "jp": msg})

    summary = {
        "scenes": len(list(trans.glob("*.json"))),
        "rows": stats["rows"],
        "translated_rows": stats["rows"] - len(untranslated),
        "untranslated_non_label_rows": len(untranslated),
        "problems": {k: len(v) for k, v in problems.items()},
    }
    OUT.parent.mkdir(parents=True, exist_ok=True)
    report = {"summary": summary, "untranslated": untranslated, **problems}
    OUT.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(summary, indent=2))
    for key, rows in problems.items():
        for row in rows[:5]:
            print(f"  {key}: {row}")
    return 0 if not any(problems.values()) else 1


if __name__ == "__main__":
    raise SystemExit(main())
