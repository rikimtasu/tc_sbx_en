"""Export untranslated SBX scenes/rows as translator worklists."""
from __future__ import annotations

import json
import re
from pathlib import Path

SBX_IN = Path("work/sbx_extract/gt_input")
TRANS_OUT = Path("work/sbx_trans/gt_output")
META = Path("work/sbx_extract/metadata/scenario_slots.json")
OUT_SUMMARY = Path("work/sbx_trans/worklist_summary.json")

CJK = re.compile(r"[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uff66-\uff9f]")


def main() -> int:
    meta = {m["file"]: m["slots"] for m in json.loads(META.read_text(encoding="utf-8"))}
    per_scene = []
    total_rows = total_done = total_todo = 0

    for jp_path in sorted(SBX_IN.glob("*.json")):
        jp = json.loads(jp_path.read_text(encoding="utf-8"))
        en_path = TRANS_OUT / jp_path.name
        en = json.loads(en_path.read_text(encoding="utf-8")) if en_path.exists() else jp
        slots = meta[jp_path.name]

        done = todo = 0
        for a, b, sl in zip(jp, en, slots):
            if sl["kind"] == "label":
                continue
            if b["message"] == a["message"] and CJK.search(a["message"]):
                todo += 1
            else:
                done += 1

        total_rows += done + todo
        total_done += done
        total_todo += todo
        per_scene.append({
            "scene": jp_path.name,
            "total": done + todo,
            "done": done,
            "todo": todo,
            "pct": round((done / (done + todo) * 100) if (done + todo) else 100.0, 1),
        })

    report = {
        "total_rows": total_rows,
        "done_rows": total_done,
        "todo_rows": total_todo,
        "done_pct": round((total_done / total_rows * 100) if total_rows else 100.0, 2),
        "scenes": per_scene,
    }
    OUT_SUMMARY.parent.mkdir(parents=True, exist_ok=True)
    OUT_SUMMARY.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"Total: {total_rows:,d} | Done: {total_done:,d} ({report['done_pct']}%) | Todo: {total_todo:,d}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
