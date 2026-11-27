"""Pre-populate SBX translation files by porting safe English matches from TC_PSS, TC_Remaster & GoGo.

Priority order:
  1. TC_PSS (PC v1.19, primary)
  2. TC_Remaster (PC adult, secondary fallback)
  3. Twinkle_Crusaders_GoGo (PSP, tertiary fallback)
"""
from __future__ import annotations

import json
import re
from collections import Counter, defaultdict
from pathlib import Path

PSS_IN = Path(r"D:\Documents\TC_PSS\work\pss_extract\gt_input")
PSS_OUT = Path(r"D:\Documents\TC_PSS\work\pss_trans\gt_output")
REM_IN = Path(r"D:\Documents\TC_Remaster\work\remaster_extract\gt_input")
REM_OUT = Path(r"D:\Documents\TC_Remaster\work\remaster_trans\gt_output")
GOGO_IN = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\gt_input")
GOGO_OUT = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\gt_output")

SBX_IN = Path("work/sbx_extract/gt_input")
SBX_META = Path("work/sbx_extract/metadata/scenario_slots.json")
TRANS_DIR = Path("work/sbx_trans")
OUT_DIR = TRANS_DIR / "gt_output"
SPEAKERS_PATH = Path("glossary/speakers.json")

CTRL = re.compile(r"\\(?:n|[sS][0-9]{2})")
CJK = re.compile(r"[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uff66-\uff9f]")


def _ctrl_sig(s: str) -> list[str]:
    return [c.lower() for c in CTRL.findall(s)]


def _valid_cp932(s: str) -> bool:
    try:
        s.encode("cp932")
        return True
    except UnicodeEncodeError:
        return False


def load_corpus(in_dir: Path, out_dir: Path):
    by_spk_msg: dict[tuple[str | None, str], Counter] = defaultdict(Counter)
    by_msg: dict[str, Counter] = defaultdict(Counter)
    if not in_dir.exists() or not out_dir.exists():
        return by_spk_msg, by_msg
    for jp_path in sorted(in_dir.glob("*.json")):
        en_path = out_dir / jp_path.name
        if not en_path.exists():
            continue
        jp_rows = json.loads(jp_path.read_text(encoding="utf-8"))
        en_rows = json.loads(en_path.read_text(encoding="utf-8"))
        if len(jp_rows) != len(en_rows):
            continue
        for j, e in zip(jp_rows, en_rows):
            jm = j.get("message", "")
            em = e.get("message", "")
            if not jm or not em or jm == em:
                continue
            if _ctrl_sig(jm) != _ctrl_sig(em) or not _valid_cp932(em):
                continue
            by_spk_msg[(j.get("name"), jm)][em] += 1
            by_msg[jm][em] += 1
    return by_spk_msg, by_msg


def pick_best(counter: Counter) -> str | None:
    if not counter:
        return None
    return counter.most_common(1)[0][0]


def main() -> int:
    speakers = json.loads(SPEAKERS_PATH.read_text(encoding="utf-8"))
    meta = {m["file"]: m["slots"] for m in json.loads(SBX_META.read_text(encoding="utf-8"))}

    corpora = [
        ("pss", *load_corpus(PSS_IN, PSS_OUT)),
        ("remaster", *load_corpus(REM_IN, REM_OUT)),
        ("gogo", *load_corpus(GOGO_IN, GOGO_OUT)),
    ]

    OUT_DIR.mkdir(parents=True, exist_ok=True)
    stats: Counter = Counter()
    per_scene = []
    unmapped_speakers: Counter = Counter()

    for jp_path in sorted(SBX_IN.glob("*.json")):
        jp_rows = json.loads(jp_path.read_text(encoding="utf-8"))
        slots = meta[jp_path.name]
        out_rows = []
        s_reused = s_todo = 0

        for row, sl in zip(jp_rows, slots):
            new_row: dict[str, str] = {}
            if "name" in row:
                jp_spk = row["name"]
                if jp_spk in speakers:
                    new_row["name"] = speakers[jp_spk]
                    stats["speakers_mapped"] += 1
                else:
                    new_row["name"] = jp_spk
                    unmapped_speakers[jp_spk] += 1

            jm = row["message"]
            kind = sl["kind"]

            if kind == "label":
                new_row["message"] = jm
                stats["labels_kept"] += 1
            else:
                core_len = len(jm.strip("「」（）『』…・!?！？　 "))
                spk = row.get("name")
                en = None
                source = None

                # 1. Exact (speaker, message) across corpora in priority order
                for cname, by_spk, _ in corpora:
                    cand = pick_best(by_spk.get((spk, jm), Counter()))
                    if cand:
                        en, source = cand, f"{cname}_spk_exact"
                        break

                # 2. Message-only exact match for distinctive lines (>= 5 core chars)
                if en is None and core_len >= 5:
                    for cname, _, by_msg in corpora:
                        cand = pick_best(by_msg.get(jm, Counter()))
                        if cand:
                            en, source = cand, f"{cname}_msg_exact"
                            break

                if en is not None:
                    new_row["message"] = en
                    stats[source] += 1
                    stats["reused_total"] += 1
                    s_reused += 1
                elif not CJK.search(jm):
                    new_row["message"] = jm
                    stats["non_cjk_kept"] += 1
                    s_reused += 1
                else:
                    new_row["message"] = jm
                    stats["todo"] += 1
                    s_todo += 1

            out_rows.append(new_row)

        (OUT_DIR / jp_path.name).write_text(
            json.dumps(out_rows, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
        )
        per_scene.append({"scene": jp_path.name, "rows": len(out_rows), "done": s_reused, "todo": s_todo})

    report = {
        "stats": dict(stats),
        "unmapped_speakers": dict(unmapped_speakers),
        "scenes": per_scene,
    }
    (TRANS_DIR / "port_report.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    print(json.dumps({"stats": dict(stats), "unmapped_speakers": dict(unmapped_speakers)}, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
