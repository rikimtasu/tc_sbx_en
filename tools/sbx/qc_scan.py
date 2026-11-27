"""Comprehensive QC scanner for the completed SBX English translation (28,338 rows)."""
from __future__ import annotations

import json
import re
import unicodedata
from collections import Counter, defaultdict
from pathlib import Path

IN_DIR = Path("work/sbx_extract/gt_input")
OUT_DIR = Path("work/sbx_trans/gt_output")
META_PATH = Path("work/sbx_extract/metadata/scenario_slots.json")
BARLOW_H = Path("patch-src/barlow_font_data.h")
REPORT_PATH = Path("reports/qc_report.json")

# Name / term drift regexes (JP trigger -> bad EN regex -> expected EN)
DRIFT_RULES = [
    ("シン", r"\bShin\b", "Synn"),
    ("聖沙", r"\bSeisa\b", "Misa"),
    ("ロロット", r"\b(?:Lorotte|Rorotto|Lolote)\b", "Lolotte"),
    ("エミリナ", r"\b(?:Emilina|Emirina|Emerina)\b", "Amyrina"),
    ("メリロット", r"\b(?:Merilot|Merirotto|Melirot)\b", "Melilot"),
    ("パッキー", r"\b(?:Packy|Pakkii|Paki)\b", "Paqy"),
    ("バイラス", r"\b(?:Virus|Bairasu|Vyrus)\b", "Bylous"),
    ("オデローク", r"\b(?:Oderoque|Odeloque|Oderoke|Odeloke)\b", "Eauderourke"),
    ("ソルティア", r"\bZoltia\b", "Soltia"),
    ("ルルシェ", r"\b(?:Rulushe|Lulushe|Rulushie|Lulushie|Rurshe|Lurshe)\b", "Lullshare"),
    ("イレア", r"\b(?:Irea|Illia|Ilea|Ilia)\b", "Illear"),
    ("シエル", r"\b(?:Ciel|Shiel|Siel)\b", "Shel"),
    ("エグザエル", r"\b(?:Egzael|Exzael|Eguzael|Exaell)\b", "Exael"),
    ("ルネア", r"\b(?:Lunea|Runia|Lunia)\b", "Runea"),
    ("ハーヴィス", r"\b(?:Hervis|Havis|Harvey|Harveis)\b", "Harvis"),
    ("リリアン", r"\b(?:Lillian|Ririan|Rilian)\b", "Lilian"),
    ("委員長", r"\b(?:Class Rep|Iinchou|Committee Chair|Chairperson)\b", "Chairman"),
    ("クルル", r"\b(?:Clulu|Kululu|Cruru)\b", "Kururu"),
    ("アスナ", r"\bAsuna\b", "Asna"),
    ("メイヴィス", r"\b(?:Meivis|Mavys)\b", "Mavis"),
    ("ベルナルド", r"\bBernard\b(?!o)", "Bernardo"),
    ("ハムチュウ", r"\b(?:Hamchu|Hamuchuu-?chu)\b", "Hamuchuu"),
    ("リ・クリエ", r"\b(?:Li-Crea|ReCrea|Re-Creation|Recrea|Ri-Crea)\b", "Re-Crea"),
    ("流星", r"\b(?:Ryusei|Meteor Academy|Shooting Star Academy|Meteor Town)\b", "Ryuusei"),
    ("夕霧", r"\bYugiri\b", "Yuugiri"),
    ("九浄", r"\bKujo\b", "Kujou"),
    ("御堂", r"\bMido\b", "Midou"),
    ("霊術", r"\bReijutsu\b", "Spirit Arts"),
]

LLM_ARTIFACT_RE = re.compile(
    r"(?:<br\s*/?>|\*\*[^*]+\*\*|\[(?:TL|Note|Editor|Translation)|^Translation:|```|###)",
    re.IGNORECASE,
)
REPEAT_WORD_RE = re.compile(r"\b(\w{3,})(?:\s+\1){3,}\b", re.IGNORECASE)
RUBY_RE = re.compile(r"\\\{([^{}|]*)\|([^{}]*)\}")
CTRL_STRIP_RE = re.compile(r"\\(?:n|[sS]\d{2})")


def load_barlow_adv_26() -> list[int]:
    """Parse advance widths for height 26 (main dialogue font) from barlow_font_data.h."""
    txt = BARLOW_H.read_text(encoding="utf-8", errors="ignore")
    # Find struct entry with height 26 or closest
    m = re.search(r"/\*[^*]*h=26[^*]*\*/.*?\{([0-9,\s]+)\}", txt, re.S)
    if not m:
        # fallback: grab first adv array of 95 ints
        m = re.search(r"\{\s*(\d+(?:\s*,\s*\d+){94})\s*\}", txt)
    if m:
        vals = [int(x.strip()) for x in m.group(1).split(",") if x.strip()]
        if len(vals) == 95:
            return vals
    return [11] * 95


def estimate_lines(msg: str, adv: list[int], box_w: int = 670, fsz: int = 26) -> int:
    """Estimate wrapped line count in the main dialogue box (~670px wide at 26px)."""
    clean = RUBY_RE.sub(r"\1", msg)
    lines = 0
    for para in clean.split("\\n"):
        para = CTRL_STRIP_RE.sub("", para)
        cur_x = 0
        lines += 1
        i = 0
        n = len(para)
        while i < n:
            ch = para[i]
            cp = ord(ch)
            if cp >= 0x80:
                if cur_x > 0 and cur_x + fsz > box_w:
                    lines += 1
                    cur_x = 0
                cur_x += fsz
                i += 1
            elif ch == " ":
                w = adv[0]
                if cur_x + w > box_w:
                    lines += 1
                    cur_x = 0
                else:
                    cur_x += w
                i += 1
            else:
                # word
                ww = 0
                while i < n and ord(para[i]) < 0x80 and para[i] != " ":
                    c2 = ord(para[i])
                    ww += adv[c2 - 32] if 32 <= c2 <= 126 else 13
                    i += 1
                if cur_x > 0 and cur_x + ww > box_w:
                    lines += 1
                    cur_x = ww
                else:
                    cur_x += ww
    return lines


def main() -> int:
    meta = {m["file"]: m["slots"] for m in json.loads(META_PATH.read_text(encoding="utf-8"))}
    adv26 = load_barlow_adv_26()

    issues: dict[str, list] = defaultdict(list)
    non_ascii_chars: Counter = Counter()
    ruby_rows = []
    alt_rows = []
    drift_counts: Counter = Counter()
    line_hist: Counter = Counter()

    for jp_path in sorted(IN_DIR.glob("*.json")):
        en_path = OUT_DIR / jp_path.name
        jp = json.loads(jp_path.read_text(encoding="utf-8"))
        en = json.loads(en_path.read_text(encoding="utf-8"))
        slots = meta[jp_path.name]

        for i, (a, b, sl) in enumerate(zip(jp, en, slots)):
            jm = a["message"]
            em = b["message"]
            kind = sl["kind"]

            # Track OP_MSG_ALT (0x80000406) mid-line continuations
            if sl.get("w0") == 0x80000406:
                alt_rows.append({"scene": jp_path.name, "row": i, "spk": b.get("name"), "jp": jm, "en": em})

            # Track all ruby blocks
            if "\\{" in jm or "\\{" in em:
                ruby_rows.append({"scene": jp_path.name, "row": i, "jp": jm, "en": em})

            # 1. Non-ASCII char inventory
            for ch in em:
                if ord(ch) >= 0x80:
                    non_ascii_chars[ch] += 1

            # 2. Quote parity & bracket mismatches vs JP
            if kind == "dialogue":
                jp_has_l = jm.startswith("「")
                jp_has_r = jm.endswith("」")
                en_has_l = em.startswith("「")
                en_has_r = em.endswith("」")
                if jp_has_l != en_has_l or jp_has_r != en_has_r:
                    issues["quote_boundary_diff"].append(
                        {"scene": jp_path.name, "row": i, "jp": jm[:70], "en": em[:70]}
                    )
                if em.count("「") != em.count("」"):
                    issues["unbalanced_kagikakko"].append(
                        {"scene": jp_path.name, "row": i, "jp": jm[:70], "en": em[:70]}
                    )
                if em.count("『") != em.count("』"):
                    issues["unbalanced_double_kagi"].append(
                        {"scene": jp_path.name, "row": i, "jp": jm[:70], "en": em[:70]}
                    )
                if em.count("(") != em.count(")"):
                    issues["unbalanced_parens"].append(
                        {"scene": jp_path.name, "row": i, "en": em[:80]}
                    )
                if em.count('"') % 2 != 0:
                    issues["unbalanced_dquote"].append(
                        {"scene": jp_path.name, "row": i, "en": em[:80]}
                    )

            # 3. Whitespace & punctuation glitches
            if "「 " in em or " 」" in em or "『 " in em or " 』" in em:
                issues["space_inside_kagi"].append({"scene": jp_path.name, "row": i, "en": em[:80]})
            if "  " in em:
                issues["double_space"].append({"scene": jp_path.name, "row": i, "en": em[:80]})
            if em != em.strip(" "):
                issues["leading_or_trailing_space"].append({"scene": jp_path.name, "row": i, "en": repr(em[:80])})
            if re.search(r"(?<![.!?\-]) [!?]", em):
                issues["space_before_exclam_q"].append({"scene": jp_path.name, "row": i, "en": em[:80]})
            if re.search(r" ,", em):
                issues["space_before_comma"].append({"scene": jp_path.name, "row": i, "en": em[:80]})
            if re.search(r"[。、]", em):
                issues["jp_comma_period"].append({"scene": jp_path.name, "row": i, "en": em[:80]})

            # 4. LLM / markup artifacts & stuttering loops
            if LLM_ARTIFACT_RE.search(em) or "\t" in em or "\r" in em or "\n" in em:
                issues["llm_or_ctrl_artifact"].append({"scene": jp_path.name, "row": i, "en": repr(em[:90])})
            if REPEAT_WORD_RE.search(em):
                issues["repeated_word_loop"].append({"scene": jp_path.name, "row": i, "en": em[:90]})

            # 5. Glossary drift check (only flag when JP actually contains the trigger!)
            for jp_trig, bad_rx, expected in DRIFT_RULES:
                if jp_trig in jm and re.search(bad_rx, em):
                    drift_counts[(jp_trig, expected)] += 1
                    issues[f"drift_{expected}"].append(
                        {"scene": jp_path.name, "row": i, "jp": jm[:70], "en": em[:90]}
                    )

            # 6. Extreme length ratios & 4+ wrapped line overflow check
            if kind == "dialogue":
                j_core = len(CTRL_STRIP_RE.sub("", jm).strip("「」（）『』 "))
                e_core = len(CTRL_STRIP_RE.sub("", em).strip("「」（）『』 "))
                if j_core >= 12 and e_core < j_core * 0.45:
                    issues["suspiciously_short"].append(
                        {"scene": jp_path.name, "row": i, "jlen": j_core, "elen": e_core, "jp": jm[:70], "en": em[:70]}
                    )
                if j_core >= 5 and e_core > max(120, j_core * 7.5):
                    issues["suspiciously_long"].append(
                        {"scene": jp_path.name, "row": i, "jlen": j_core, "elen": e_core, "jp": jm[:70], "en": em[:100]}
                    )
                est = estimate_lines(em, adv26)
                line_hist[est] += 1
                if est >= 4:
                    issues["box_overflow_4plus_lines"].append(
                        {"scene": jp_path.name, "row": i, "est_lines": est, "len": len(em), "en": em}
                    )

    summary = {
        "issue_counts": {k: len(v) for k, v in sorted(issues.items())},
        "drift_counts": {f"{k[0]}->{k[1]}": v for k, v in drift_counts.most_common()},
        "non_ascii_chars": {
            f"U+{ord(ch):04X} {ch} ({unicodedata.name(ch, '?')})": cnt
            for ch, cnt in non_ascii_chars.most_common()
        },
        "estimated_line_histogram": dict(sorted(line_hist.items())),
        "ruby_row_count": len(ruby_rows),
        "op_msg_alt_count": len(alt_rows),
    }

    REPORT_PATH.parent.mkdir(parents=True, exist_ok=True)
    REPORT_PATH.write_text(
        json.dumps({"summary": summary, "ruby_rows": ruby_rows, "alt_rows": alt_rows, "issues": issues}, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
