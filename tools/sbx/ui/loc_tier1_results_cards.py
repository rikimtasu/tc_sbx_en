"""Localize Tier 1 SBX Results & KuruKuru Card UI sheets (20 sheets)."""
from __future__ import annotations

import json
import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "sbx" / "ui"))
from render_helpers import (  # noqa: E402
    DEFAULT_FONT,
    clear_box,
    draw_gradient_outlined_text,
    draw_outlined_text,
    draw_text_in_box,
    fit_font,
    load_font,
)

ORIG_DIR = ROOT / "work" / "ui_orig"
EN_DIR = ROOT / "work" / "ui_en"
RECTS_PATH = ROOT / "work" / "ui_rects.json"

BOLD_ITALIC = Path(r"C:\Windows\Fonts\segoeuiz.ttf")
CONDENSED = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\BarlowSemiCondensed\BarlowSemiCondensed-Bold.ttf")
if not CONDENSED.is_file():
    CONDENSED = DEFAULT_FONT
ITALIC_FONT = BOLD_ITALIC if BOLD_ITALIC.is_file() else DEFAULT_FONT


def loc_btr_main() -> int:
    im = Image.open(ORIG_DIR / "btr_main.EPA.png").convert("RGBA")
    BROWN_STROKE = (165, 65, 10, 255)
    GOLD_TOP = (255, 255, 215)
    GOLD_BOT = (255, 215, 75)

    # 1. "パーフェクト勝利" badge in yellow bar (opaque yellow interior starts at x=745, y=131..165, fading yellow->cream right!)
    arr = np.array(im, dtype=np.uint8)
    # Sample clean opaque left yellow (x=745..748) and clean right cream (x=942..948) at y=131..166
    left_c = np.median(arr[131:166, 745:749, :], axis=1).astype(np.float32)
    right_c = np.median(arr[131:166, 942:948, :], axis=1).astype(np.float32)
    for px in range(746, 942):
        t = (px - 746) / 196.0
        arr[131:166, px] = np.clip(left_c * (1.0 - t) + right_c * t, 0, 255).astype(np.uint8)
    im.paste(Image.fromarray(arr, "RGBA"), (0, 0))
    draw_text_in_box(
        im, (750, 131, 938, 165), "Perfect Victory",
        start_size=24, min_size=14, fill=(255, 252, 220, 255),
        stroke_fill=BROWN_STROKE, stroke_width=2.0, font_path=CONDENSED, align="left", pad_x=2,
    )

    # 2. Seven stat row labels (keep yellow ★ at x=398..422, replace text at x=422..680)
    rows = [
        ((422, 258, 680, 294), "Total Stage Frames", 26),
        ((422, 298, 680, 332), "Total Stage Time", 26),
        ((422, 336, 680, 372), "Max Combo", 26),
        ((422, 376, 680, 410), "Max Damage", 26),
        ((422, 414, 680, 450), "Total Stage Damage", 26),
        ((422, 452, 680, 488), "Characters Used", 26),
        ((422, 504, 690, 548), "Total Stage Score", 32),
    ]
    dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    for (x0, y0, x1, y1), txt, fsz in rows:
        clear_box(im, (x0, y0, x1, y1))
        fnt = fit_font(dummy, txt, (x1 - x0) - 8, fsz, min_size=14, font_path=CONDENSED)
        draw_gradient_outlined_text(
            im, (x0 + 4, (y0 + y1) // 2), txt, fnt,
            top_color=GOLD_TOP, bot_color=GOLD_BOT,
            stroke_fill=BROWN_STROKE, stroke_width=2.0, anchor="lm",
        )

    im.save(EN_DIR / "btr_main.EPA.png")
    return 1


def loc_btr_files01() -> int:
    im = Image.open(ORIG_DIR / "btr_files01.EPA.png").convert("RGBA")
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["btr_files01.epa"]
    by_def = {r["def"].lower(): r["rect"] for r in rects}

    stage_names = [
        ("01", "Feena"),
        ("02", "New Magical Girl Rin"),
        ("03", "Chelsea"),
        ("04", "Yui (Frya Donuts)"),
        ("05", "Temari (Temarin)"),
        ("06", "Sakuyahime"),
        ("07", "Kayoko"),
        ("08", "Azel"),
        ("09", "Macaron"),
        ("10", "Lilian"),
        ("11", "Magical Girl Committee"),
        ("12", "Illear & Lullshare"),
        ("13", "Ryuusei Crusaders"),
        ("14", "7 Demon Generals"),
        ("15", "Maker All-Stars"),
    ]
    dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    for code, name in stage_names:
        # 1. Slanted pink top labels (btr_stage_idNN.def)
        x, y, w, h = by_def[f"btr_stage_id{code}.def"]
        clear_box(im, (x, y, x + w, y + h))
        # Render tilted -18 deg white text with magenta outline
        tmp = Image.new("RGBA", (w * 2, h * 2), (0, 0, 0, 0))
        draw_text_in_box(
            tmp, (4, h // 2, w * 2 - 4, h + h // 2), name,
            start_size=26, min_size=12, fill=(255, 255, 255, 255),
            stroke_fill=(235, 0, 175, 255), stroke_width=2.6, font_path=CONDENSED, pad_x=4,
        )
        rot = tmp.rotate(18, resample=Image.Resampling.BICUBIC, expand=False)
        small = rot.resize((w, h), Image.Resampling.LANCZOS)
        im.alpha_composite(small, (x, y))

        # 2. Horizontal red "vs ..." labels (btr_stage_stNN.def)
        sx, sy, sw, sh = by_def[f"btr_stage_st{code}.def"]
        clear_box(im, (sx, sy, sx + sw, sy + sh))
        draw_text_in_box(
            im, (sx + 2, sy, sx + sw - 2, sy + sh), f"vs {name}",
            start_size=18, min_size=10, fill=(255, 255, 255, 255),
            stroke_fill=(235, 30, 55, 255), stroke_width=1.8, font_path=CONDENSED, align="left", pad_x=2,
        )

    im.save(EN_DIR / "btr_files01.EPA.png")
    return 1


CARD_COLORS = [
    ("b01", "Orange"),
    ("b02", "Blue"),
    ("b03", "Red"),
    ("b04", "Green"),
    ("b05", "Black"),
    ("b06", "Purple"),
    ("b07", "Brown"),
    ("b08", "Pink"),
    ("b09", "Sky"),
    ("b10", "Yellow"),
]

CARD_CHARS = [
    ("c01", "Synn"),
    ("c02", "Synn (Demon)"),
    ("c03", "Nanaka"),
    ("c04", "Nanaka (Demon)"),
    ("c05", "Lolotte"),
    ("c06", "Misa"),
    ("c07", "Ria"),
    ("c08", "Azel"),
    ("c09", "Macaron"),
    ("c10", "Illear"),
    ("c11", "Lullshare"),
    ("c12", "Kururu"),
    ("c13", "Chairman"),
    ("c14", "Masaki"),
    ("c15", "Asna"),
    ("c16", "Lilian"),
    ("c17", "Feena"),
    ("c18", "Yui"),
    ("c19", "Temari"),
    ("c20", "Chelsea"),
    ("c21", "Rin"),
    ("c22", "Sakuyahime"),
    ("c23", "Kayoko"),
    ("c24", "Seira"),
    ("c25", "Melilot"),
    ("c26", "Sally-chan"),
    ("c27", "Eauderourke"),
    ("c28", "Arden"),
    ("c29", "Pasta"),
    ("c30", "Soltia"),
    ("c31", "Bylous"),
    ("c32", "Bylous (Berserk)"),
    ("c33", "Demon Mob N"),
    ("c34", "Demon Mob S"),
    ("c35", "Demon Mob P"),
    ("c36", "Cat Demon N"),
    ("c37", "Cat Demon S"),
    ("c38", "Cat Demon P"),
    ("c39", "Paqy"),
    ("c40", "Paqy Demon"),
]


def _replace_solid_pill(
    im: Image.Image,
    rect: tuple[int, int, int, int],
    fill_bg: tuple[int, int, int, int],
    text: str,
    text_color: tuple[int, int, int, int],
    stroke_color: tuple[int, int, int, int] | None = None,
    start_size: int = 18,
    pad_lr: int = 12,
    pad_tb: int = 6,
) -> None:
    x, y, w, h = rect
    # Fill interior of rounded pill cleanly + erase any remaining orange/red JP glyph pixels inside pill bounds (preserving pink/orange outer border)
    patch = np.array(im.crop((x, y, x + w, y + h)), dtype=np.uint8)
    pr, pg, pb, pa = patch[:, :, 0].astype(int), patch[:, :, 1].astype(int), patch[:, :, 2].astype(int), patch[:, :, 3]
    # Red/orange JP text inside yellow pill has low blue (B < 110) and high red (R > 160), unlike the hot-pink border (B > 120)
    if fill_bg[1] > 200 and fill_bg[2] < 120:  # yellow pill
        is_red_jp = (pa > 128) & (pr > 150) & (pg < 210) & (pb < 115)
        patch[is_red_jp] = fill_bg
        im.paste(Image.fromarray(patch, "RGBA"), (x, y))
    mask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(mask).rounded_rectangle((3, 3, w - 4, h - 4), radius=max(6, (h - 6) // 2), fill=255)
    fill_im = Image.new("RGBA", (w, h), fill_bg)
    im.paste(fill_im, (x, y), mask)
    draw_text_in_box(
        im, (x + 6, y + 3, x + w - 6, y + h - 3), text,
        start_size=start_size, min_size=9, fill=text_color,
        stroke_fill=stroke_color, stroke_width=1.4 if stroke_color else 0.0,
        font_path=CONDENSED, pad_x=4,
    )


def loc_card_config_files01() -> int:
    im = Image.open(ORIG_DIR / "card_config_files01.EPA.png").convert("RGBA")
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["card_config_files01.epa"]
    by_def = {r["def"].lower(): r["rect"] for r in rects}

    ORANGE = (240, 125, 10, 255)
    PINK = (240, 25, 120, 255)
    RED_TXT = (235, 35, 15, 255)
    YELLOW_BG = (239, 255, 59, 255)

    # 1. Reset prompt & Yes/No
    x, y, w, h = by_def["card_config_str01.def"]
    clear_box(im, (x, y, x + w, y + h))
    draw_text_in_box(
        im, (x, y, x + w, y + h), "Reset your KuruKuru Card?",
        start_size=28, min_size=16, fill=(255, 255, 255, 255),
        stroke_fill=ORANGE, stroke_width=2.6, font_path=DEFAULT_FONT, pad_x=4,
    )

    # Normal Yes / No (orange outline) & Hover Yes / No (hot pink outline)
    for box, txt, sc in [
        ((1, 38, 78, 82),   "Yes", ORANGE),
        ((79, 38, 192, 82), "No",  ORANGE),
        ((254, 38, 336, 82), "Yes", PINK),
        ((336, 38, 450, 82), "No",  PINK),
    ]:
        clear_box(im, box)
        draw_text_in_box(
            im, box, txt, start_size=30, min_size=18,
            fill=(255, 255, 255, 255), stroke_fill=sc, stroke_width=2.8,
            font_path=CONDENSED, pad_x=2,
        )

    # 2. Pink circle "決定" -> "OK" / "Confirm"
    dx, dy, dw, dh = by_def["card_config_btn_d01.def"]
    cx, cy = dx + dw // 2, dy + dh // 2
    bg_pink = im.getpixel((cx, dy + 16))
    ImageDraw.Draw(im).ellipse((dx + 14, dy + 14, dx + dw - 16, dy + dh - 16), fill=bg_pink)
    draw_text_in_box(
        im, (dx + 8, dy + 10, dx + dw - 10, dy + dh - 10), "Confirm",
        start_size=24, min_size=14, fill=(255, 255, 255, 255),
        stroke_fill=(145, 10, 65, 255), stroke_width=2.0, font_path=CONDENSED, pad_x=2,
    )

    # 3. Edit greeting pill (card_config_btn_a01) — always use uniform YELLOW_BG (never sample per-pill over wide JP text!)
    ax, ay, aw, ah = by_def["card_config_btn_a01.def"]
    b01x, b01y, _, _ = by_def["card_config_btn_b01.def"]
    clean_ybg = im.getpixel((b01x + 12, b01y + 8))
    _replace_solid_pill(im, (ax, ay, aw, ah), clean_ybg, "Edit Greeting", RED_TXT, start_size=20)

    # 4. 10 Color pills
    for code, lbl in CARD_COLORS:
        rx, ry, rw, rh = by_def[f"card_config_btn_{code}.def"]
        _replace_solid_pill(im, (rx, ry, rw, rh), clean_ybg, lbl, RED_TXT, start_size=19)

    # 5. 40 Character pills
    for code, lbl in CARD_CHARS:
        rx, ry, rw, rh = by_def[f"card_config_btn_{code}.def"]
        _replace_solid_pill(im, (rx, ry, rw, rh), clean_ybg, lbl, RED_TXT, start_size=16, pad_lr=10, pad_tb=6)

    im.save(EN_DIR / "card_config_files01.EPA.png")
    return 1


def loc_card_config_bg01() -> int:
    """Localize static white/orange background of KuruKuru Card Config screen card_config_bg01.EPA (1024x614)."""
    im = Image.open(ORIG_DIR / "card_config_bg01.EPA.png").convert("RGBA")
    ORANGE = (240, 120, 15, 255)
    RED_TXT = (230, 55, 10, 255)
    WHITE = (255, 255, 255, 255)

    # 1. Three section headers ("あいさつ", "壁紙の色", "壁紙のキャラクター")
    headers = [
        ((370, 18, 654, 66), "Greeting"),
        ((370, 128, 654, 174), "Wallpaper Color"),
        ((330, 286, 694, 334), "Wallpaper Character"),
    ]
    for box, txt in headers:
        clear_box(im, box, (0, 0, 0, 0))
        draw_text_in_box(
            im, box, txt, start_size=30, min_size=18,
            fill=WHITE, stroke_fill=ORANGE, stroke_width=2.8, font_path=DEFAULT_FONT, pad_x=4,
        )

    # 2. Detect all orange-bordered white pills automatically or use exact measured positions!
    # Edit Greeting pill (centered at y=81..115, x=395..627)
    _replace_solid_pill(im, (395, 81, 232, 34), WHITE, "Edit Greeting", RED_TXT, start_size=20)

    # 10 Color pills: 2 rows x 5 cols (y=190, 238; x=171, 307, 443, 579, 715; w=122, h=34)
    color_order = [
        "Orange", "Blue", "Red", "Green", "Black",
        "Purple", "Brown", "Pink", "Sky", "Yellow",
    ]
    # Auto-detect exact pill bounding boxes in rows to guarantee zero misalignment!
    arr = np.array(im, dtype=np.uint8)
    def find_pills_in_band(y_start: int, y_end: int) -> list[tuple[int, int, int, int]]:
        band = arr[y_start:y_end]
        # Orange border or white fill has alpha > 200
        occ = band[:, :, 3] > 200
        xs = np.where(occ.any(axis=0))[0]
        segs = []
        for px in xs:
            if not segs or px > segs[-1][1] + 4:
                segs.append([int(px), int(px)])
            else:
                segs[-1][1] = int(px)
        out = []
        for x0, x1 in segs:
            if x1 - x0 < 60:
                continue
            ys = np.where(occ[:, x0:x1].any(axis=1))[0]
            out.append((x0, y_start + int(ys[0]), x1 - x0 + 1, int(ys[-1] - ys[0]) + 1))
        return out

    c_pills = find_pills_in_band(182, 228) + find_pills_in_band(230, 276)
    assert len(c_pills) == 10, f"card_config_bg01: expected 10 color pills, got {len(c_pills)}"
    for rect, lbl in zip(c_pills, color_order):
        _replace_solid_pill(im, rect, WHITE, lbl, RED_TXT, start_size=19)

    ch_pills = (
        find_pills_in_band(340, 384)
        + find_pills_in_band(382, 422)
        + find_pills_in_band(420, 458)
        + find_pills_in_band(456, 496)
    )
    assert len(ch_pills) == 40, f"card_config_bg01: expected 40 char pills, got {len(ch_pills)}"
    for rect, (_, lbl) in zip(ch_pills, CARD_CHARS):
        _replace_solid_pill(im, rect, WHITE, lbl, RED_TXT, start_size=16, pad_lr=10, pad_tb=6)

    # Bottom orange circle "決定" -> "Confirm"
    cx, cy = 510, 548
    bg_org = im.getpixel((cx, cy - 28))
    ImageDraw.Draw(im).ellipse((cx - 32, cy - 32, cx + 32, cy + 32), fill=bg_org)
    draw_text_in_box(
        im, (cx - 38, cy - 28, cx + 38, cy + 28), "Confirm",
        start_size=24, min_size=14, fill=WHITE,
        stroke_fill=(145, 45, 5, 255), stroke_width=2.0, font_path=CONDENSED, pad_x=2,
    )

    im.save(EN_DIR / "card_config_bg01.EPA.png")
    return 1


def loc_card_files01() -> int:
    im = Image.open(ORIG_DIR / "card_files01.EPA.png").convert("RGBA")
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["card_files01.epa"]
    by_def = {r["def"].lower(): r["rect"] for r in rects}

    ORANGE_GLOW = (255, 165, 90, 255)
    DARK_BRN = (90, 15, 35, 255)
    HOT_PINK = (245, 35, 115, 255)

    for df, txt, fill_c in [
        ("card_btn_str01.def", "Edit Card", DARK_BRN),
        ("card_btn_str02.def", "Reset Card", DARK_BRN),
        ("card_btn_str03.def", "Back", DARK_BRN),
        ("card_btn_str01_on.def", "Edit Card", HOT_PINK),
        ("card_btn_str02_on.def", "Reset Card", HOT_PINK),
        ("card_btn_str03_on.def", "Back", HOT_PINK),
    ]:
        x, y, w, h = by_def[df]
        clear_box(im, (x, y, x + w, y + h))
        draw_text_in_box(
            im, (x, y, x + w, y + h), txt,
            start_size=16, min_size=10, fill=fill_c,
            stroke_fill=ORANGE_GLOW, stroke_width=1.6, font_path=CONDENSED, pad_x=2,
        )

    im.save(EN_DIR / "card_files01.EPA.png")
    return 1


def loc_card_mes_txts() -> int:
    specs = [
        ("card_mes_txt01.EPA", ["Creating a new KuruKuru Card.", "Please enter your name."]),
        ("card_mes_txt02.EPA", ["Failed to create KuruKuru Card.", "Returning to the title screen."]),
        ("card_mes_txt03.EPA", ["KuruKuru Card created."]),
    ]
    BLUE_FILL = (0, 115, 245, 255)
    CYAN_STROKE = (115, 235, 255, 255)
    for fn, lines in specs:
        im = Image.open(ORIG_DIR / f"{fn}.png").convert("RGBA")
        w, h = im.size
        out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
        if len(lines) == 1:
            draw_text_in_box(
                out, (4, 6, w - 4, h - 6), lines[0],
                start_size=22, min_size=12, fill=BLUE_FILL,
                stroke_fill=CYAN_STROKE, stroke_width=1.6, font_path=CONDENSED, pad_x=4,
            )
        else:
            draw_text_in_box(
                out, (4, 2, w - 4, h // 2), lines[0],
                start_size=21, min_size=11, fill=BLUE_FILL,
                stroke_fill=CYAN_STROKE, stroke_width=1.5, font_path=CONDENSED, pad_x=4,
            )
            draw_text_in_box(
                out, (4, h // 2, w - 4, h - 2), lines[1],
                start_size=21, min_size=11, fill=BLUE_FILL,
                stroke_fill=CYAN_STROKE, stroke_width=1.5, font_path=CONDENSED, pad_x=4,
            )
        out.save(EN_DIR / f"{fn}.png")
    return len(specs)


def loc_card_rankups() -> int:
    """Localize card_rankup01..12.EPA: keep yellow polka-dot oval & center rank badge,
    replace left 'クルくるランク' -> 'KuruKuru Rank' and right 'になりました！' -> 'Achieved!'."""
    for idx in range(1, 13):
        fn = f"card_rankup{idx:02d}.EPA.png"
        im = Image.open(ORIG_DIR / fn).convert("RGBA")
        arr = np.array(im, dtype=np.uint8)
        # Inside the polka-dot oval, pure background is white + pale yellow dots (R>220, G>220, B>=80 or B>220),
        # while the cyan-blue/magenta text has strong blue/magenta saturation!
        # Even cleaner: copy a clean polka-dot strip from directly above (y=252..288) into the left/right text bands!
        # Check text boxes: left "クルくるランク" sits at x=258..452, y=296..342; right "になりました！" at x=562..742, y=296..342.
        # Note: for wide rank badges like GOD / SSS (idx 10..12), verify blue/magenta pixels only!
        # Detect exact left cyan JP max_x and right magenta JP min_x so wide badges like GOD (rankup12) / SSS (rankup10) are NEVER clipped!
        band = arr[290:350]
        br, bg_c, bb = band[:, :, 0].astype(int), band[:, :, 1].astype(int), band[:, :, 2].astype(int)
        left_cyan = (bb > br + 40) & (br < 180)
        right_mag = (br > 180) & (bb > 130) & (bg_c < 150)
        lx_hits = np.where(left_cyan[:, 240:475].any(axis=0))[0]
        rx_hits = np.where(right_mag[:, 550:780].any(axis=0))[0]
        left_x1 = min(456, 240 + int(lx_hits.max()) + 4) if len(lx_hits) else 450
        right_x0 = max(562, 550 + int(rx_hits.min()) - 4) if len(rx_hits) else 585

        for x0, x1 in [(252, left_x1), (right_x0, 774)]:
            sub = arr[292:348, x0:x1]
            r, g, b = sub[:, :, 0].astype(int), sub[:, :, 1].astype(int), sub[:, :, 2].astype(int)
            # Only erase cyan/blue/magenta text pixels (protecting yellow/white polka-dot bg and outer star wreath)
            is_jp = ((r < 228) & (b > 170)) | ((g < 220) & (b > 140)) | ((r < 220) & (g < 220))
            from PIL import ImageFilter as _IF
            m = Image.fromarray((is_jp.astype(np.uint8) * 255), "L").filter(_IF.MaxFilter(5))
            m_bool = np.array(m) > 128
            sub[m_bool] = [255, 255, 255, 255]
            arr[292:348, x0:x1] = sub

        out = Image.fromarray(arr, "RGBA")
        draw_text_in_box(
            out, (254, 296, left_x1, 342), "KuruKuru Rank",
            start_size=28, min_size=14, fill=(255, 255, 255, 255),
            stroke_fill=(0, 175, 245, 255), stroke_width=2.6, font_path=ITALIC_FONT, pad_x=2,
        )
        draw_text_in_box(
            out, (right_x0, 296, 768, 342), "Achieved!",
            start_size=28, min_size=14, fill=(255, 255, 255, 255),
            stroke_fill=(235, 35, 195, 255), stroke_width=2.6, font_path=ITALIC_FONT, pad_x=2,
        )
        out.save(EN_DIR / fn)
    return 12


def main() -> int:
    EN_DIR.mkdir(parents=True, exist_ok=True)
    n = 0
    n += loc_btr_main()
    n += loc_btr_files01()
    n += loc_card_config_files01()
    n += loc_card_config_bg01()
    n += loc_card_files01()
    n += loc_card_mes_txts()
    n += loc_card_rankups()
    print(f"Localized {n} Tier 1 results/card sheets.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
