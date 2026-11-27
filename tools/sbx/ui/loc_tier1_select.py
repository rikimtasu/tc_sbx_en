"""Localize Tier 1 SBX Mode, Character, Stage, Free Battle & Team Select UI sheets (30 sheets)."""
from __future__ import annotations

import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "sbx" / "ui"))
from render_helpers import (  # noqa: E402
    DEFAULT_FONT,
    clear_box,
    draw_gradient_outlined_text,
    draw_outlined_text,
    draw_text_in_box,
    fit_font,
)

ORIG_DIR = ROOT / "work" / "ui_orig"
EN_DIR = ROOT / "work" / "ui_en"

BOLD_ITALIC = Path(r"C:\Windows\Fonts\segoeuiz.ttf")
CONDENSED = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\BarlowSemiCondensed\BarlowSemiCondensed-Bold.ttf")
if not CONDENSED.is_file():
    CONDENSED = DEFAULT_FONT
ITALIC_FONT = BOLD_ITALIC if BOLD_ITALIC.is_file() else DEFAULT_FONT


def _sample_bar_gradient(arr: np.ndarray, x_sample: int) -> np.ndarray:
    return np.median(arr[:, x_sample : x_sample + 4, :], axis=1).astype(np.uint8)


def _replace_pill_bar_text(
    im: Image.Image,
    box: tuple[int, int, int, int],
    line1: str,
    line2: str | None = None,
    right_keep: int = 38,
    fill_color: tuple[int, int, int, int] = (255, 255, 255, 255),
    stroke_color: tuple[int, int, int, int] | None = None,
    clean_patch: np.ndarray | None = None,
) -> None:
    """Erase ALL text inside a glossy horizontal pill bar with zero remnants, preserving borders & clean right stars."""
    x0, y0, x1, y1 = box
    patch = np.array(im.crop(box), dtype=np.uint8)
    h, w = patch.shape[:2]
    if clean_patch is not None and clean_patch.shape[0] == h and clean_patch.shape[1] == w:
        # Copy the entire pristine pill interior (smooth gradient + clean text-free decorative stars on right!)
        patch[4 : h - 4, 8 : w - 8] = clean_patch[4 : h - 4, 8 : w - 8]
    elif clean_patch is not None:
        # Resize clean template vertically/horizontally to match pill interior cleanly
        ref = np.array(Image.fromarray(clean_patch, "RGBA").resize((w, h), Image.Resampling.LANCZOS), dtype=np.uint8)
        patch[4 : h - 4, 8 : w - 8] = ref[4 : h - 4, 8 : w - 8]
    else:
        grad = _sample_bar_gradient(patch, 10)
        patch[4 : h - 4, 14 : max(15, w - right_keep)] = grad[4 : h - 4, None, :]
    im.paste(Image.fromarray(patch, "RGBA"), (x0, y0))

    tx0 = x0 + 10
    tx1 = x1 - max(14, right_keep - 6)
    if line2:
        draw_text_in_box(
            im, (tx0, y0 + 5, tx1, y0 + int(h * 0.58)), line1,
            start_size=22, min_size=11, fill=fill_color, stroke_fill=stroke_color,
            stroke_width=1.4 if stroke_color else 0.0, font_path=ITALIC_FONT, pad_x=4,
        )
        draw_text_in_box(
            im, (tx0, y0 + int(h * 0.55), tx1, y1 - 5), line2,
            start_size=14, min_size=9, fill=fill_color, stroke_fill=stroke_color,
            stroke_width=1.0 if stroke_color else 0.0, font_path=ITALIC_FONT, pad_x=4,
        )
    else:
        draw_text_in_box(
            im, (tx0, y0 + 4, tx1, y1 - 4), line1,
            start_size=18, min_size=10, fill=fill_color, stroke_fill=stroke_color,
            stroke_width=1.2 if stroke_color else 0.0, font_path=ITALIC_FONT, pad_x=4,
        )


def _build_clean_pill_template(im: Image.Image, ref_box: tuple[int, int, int, int], text_x0: int, text_x1: int) -> np.ndarray:
    """Build a 100% text-free pill template from a short reference pill by replacing only its center text with clean gradient."""
    ref = np.array(im.crop(ref_box), dtype=np.uint8)
    h, w = ref.shape[:2]
    # Sample clean vertical gradient from x=12..20 (guaranteed text-free on short reference pills)
    grad = np.median(ref[:, 12:20, :], axis=1).astype(np.uint8)
    ref[4 : h - 4, text_x0:text_x1] = grad[4 : h - 4, None, :]
    return ref


def loc_sbb_ss_files01() -> int:
    im = Image.open(ORIG_DIR / "sbb_ss_files01.EPA.png").convert("RGBA")

    # 1. Top star-prefixed gold labels (strictly inside each label's ORIG crop width so ZERO clipping or bleed!)
    star_labels = [
        # (clear_box, text, min_size, stroke_w, pad_x)
        ((29, 0, 128, 34),    "Feena",                  10, 1.8, 2),
        ((162, 0, 238, 34),   "Kayoko",                 10, 1.8, 2),
        ((283, 0, 358, 34),   "Azel",                   10, 1.8, 2),
        ((393, 0, 490, 34),   "Macaron",                10, 1.8, 2),
        ((29, 36, 182, 70),   "New Magical Girl Rin",   10, 1.7, 1),
        ((283, 36, 382, 70),  "Lilian",                 10, 1.8, 2),
        ((29, 74, 150, 108),  "Chelsea",                10, 1.8, 2),
        ((283, 74, 435, 108), "Magical Girl Committee", 10, 1.7, 1),
        ((29, 112, 182, 146), "Yui (Frya Donuts)",      10, 1.7, 1),
        ((283, 112, 435, 146), "Illear & Lullshare",    10, 1.8, 1),
        ((29, 149, 182, 183), "Temari (Temarin)",       10, 1.7, 1),
        ((283, 149, 435, 183), "Ryuusei Crusaders",     10, 1.8, 1),
        ((29, 186, 182, 220), "Sakuyahime",             10, 1.8, 2),
        # Tsubame's orig ★燕 spans x=191..243 (star ends x=214, next crop ★7大魔将 starts ~x=250)
        ((214, 186, 247, 220), "Tsubame",                8, 1.1, 0),
        ((283, 186, 382, 220), "7 Demon Generals",      10, 1.6, 1),
        ((415, 186, 492, 220), "Shel",                  10, 1.8, 2),
        ((29, 252, 183, 286), "Maker All-Stars",        10, 1.8, 1),
    ]
    for box, txt, min_sz, sw, px in star_labels:
        clear_box(im, box)
        draw_text_in_box(
            im, box, txt, start_size=21, min_size=min_sz,
            fill=(255, 240, 30, 255), stroke_fill=(105, 75, 10, 255),
            stroke_width=sw, font_path=CONDENSED, align="left", pad_x=px,
        )

    # 2. Magenta game-title pills: build clean text-free template from "Fate/stay night" pill (6, 325, 189, 353)
    # On "Fate/stay night" (w=183), text sits cleanly in x=34..148; left x=8..30 & right stars x=150..175 are pristine!
    clean_sbb_pill = _build_clean_pill_template(im, (6, 325, 189, 353), 26, 152)

    left_pills = [
        (292, "Yoake Mae yori Ruriiro na"),
        (325, None),  # Fate/stay night
        (359, "Shukufuku no Campanella"),
        (393, None),  # Flyable Heart
        (427, "Tetote Try On!"),
        (461, "Tenshin Ranman"),
    ]
    for y0, txt in left_pills:
        if txt:
            _replace_pill_bar_text(im, (6, y0, 189, y0 + 28), txt, right_keep=24, clean_patch=clean_sbb_pill)

    right_pills = [
        (254, "Koiiro Soramoyou"),
        (288, "Twinkle Crusaders"),
        (322, "Twinkle Crusaders GoGo!"),
        (356, "Twinkle Crusaders PSS"),
        (390, "Princess Witches"),
        (424, "Guest Characters"),
        (658, "Majikoi! S"),
    ]
    for y0, txt in right_pills:
        _replace_pill_bar_text(im, (260, y0, 443, y0 + 28), txt, right_keep=24, clean_patch=clean_sbb_pill)

    # 3. Bottom huge cyan button "バトル開始！" (x=0..464, y=756..842)
    arr = np.array(im.crop((0, 756, 464, 842)), dtype=np.uint8)
    grad = _sample_bar_gradient(arr, 16)
    arr[8:78, 30:434] = grad[8:78, None, :]
    im.paste(Image.fromarray(arr, "RGBA"), (0, 756))
    draw_text_in_box(
        im, (30, 764, 434, 834), "START BATTLE!",
        start_size=44, min_size=24, fill=(255, 255, 255, 255),
        stroke_fill=(0, 165, 215, 255), stroke_width=2.6, font_path=ITALIC_FONT, pad_x=8,
    )

    im.save(EN_DIR / "sbb_ss_files01.EPA.png")
    return 1


def loc_sbb_ss_resbase() -> int:
    # (idx, title, subtitle, safe_clear_x0)
    # safe_clear_x0 protects portrait hair/wing/cape overlap on far left (04, 10, 11, 12, 14)
    # while clearing all wide JP headers completely (07 Kayoko, 13 Ryuusei, 15 Maker All-Stars)
    cards = [
        (1,  "VS Feena", "Yoake Mae yori Ruriiro na", 382),
        (2,  "VS New Magical Girl Rin", "Fate/stay night", 382),
        (3,  "VS Chelsea", "Shukufuku no Campanella", 382),
        (4,  "VS Yui (Frya Donuts)", "Flyable Heart", 404),
        (5,  "VS Temari (Rabical Temarin)", "Tetote Try On!", 382),
        (6,  "VS Unohana no Sakuya Hime", "Tenshin Ranman -LUCKY or UNLUCKY!?-", 382),
        (7,  "VS Kayoko", "Koiiro Soramoyou -after happiness and extra hearts-", 382),
        (8,  "VS Azel", "Twinkle Crusaders", 382),
        (9,  "VS Macaron", "Twinkle Crusaders GoGo!!", 382),
        (10, "VS Lilian", "Twinkle Crusaders PSS", 422),
        (11, "VS Magical Girl Committee", "Princess Witches", 408),
        (12, "VS Illear & Lullshare", "Twinkle Crusaders PSS", 404),
        (13, "VS Ryuusei Crusaders", "Twinkle Crusaders", 382),
        (14, "VS 7 Demon Generals", "Twinkle Crusaders", 430),
        (15, "VS Maker All-Stars", "Guest Characters", 382),
        (16, "VS Shel", "Twinkle Crusaders PSS", 382),
        (17, "VS Tsubame", "Majikoi! S", 382),
    ]
    for idx, title, sub, clear_x0 in cards:
        fn = f"sbb_ss_resbase{idx:02d}.EPA.png"
        im = Image.open(ORIG_DIR / fn).convert("RGBA")
        # Exact translucent panel black verified at (845, 165) across all 17 sheets: (0, 0, 0, 191)
        bg = tuple(int(v) for v in im.getpixel((845, 165)))

        # 1. Header title + subtitle (y=80..160) — clear cleanly to translucent black bg, NEVER opaque gray/white!
        clear_box(im, (clear_x0, 80, 864, 160), bg)
        draw_text_in_box(
            im, (410, 86, 858, 134), title,
            start_size=36, min_size=18, fill=(255, 250, 130, 255),
            stroke_fill=(35, 35, 35, 255), stroke_width=1.5, font_path=CONDENSED, pad_x=4,
        )
        draw_text_in_box(
            im, (410, 132, 858, 156), sub,
            start_size=17, min_size=11, fill=(255, 255, 255, 255),
            stroke_fill=None, stroke_width=0.0, font_path=ITALIC_FONT, pad_x=4,
        )

        # 2. Section labels (keep ★ at x=392..412; keep HIGH SCORE strictly inside x=412..506 so EASY/NORMAL/HARD at x=518 never collides!)
        sec_labels = [
            (170, 198, 514, 506, "HIGH SCORE",   17),
            (315, 342, 620, 616, "MAX COMBO",    19),
            (384, 412, 620, 616, "MAX DAMAGE",   19),
            (455, 480, 620, 616, "START BATTLE", 19),
        ]
        for y0, y1, cx1, tx1, lbl, sz in sec_labels:
            clear_box(im, (412, y0, cx1, y1), bg)
            draw_text_in_box(
                im, (414, y0, tx1, y1), lbl,
                start_size=sz, min_size=12, fill=(255, 255, 255, 255),
                stroke_fill=None, stroke_width=0.0, font_path=CONDENSED, align="left", pad_x=2,
            )

        # 3. Bottom green glossy button "バトル開始！" (x=400..850, y=492..558)
        btn = np.array(im.crop((400, 492, 850, 558)), dtype=np.uint8)
        bgrad = _sample_bar_gradient(btn, 18)
        btn[8:58, 30:420] = bgrad[8:58, None, :]
        im.paste(Image.fromarray(btn, "RGBA"), (400, 492))
        draw_text_in_box(
            im, (425, 498, 825, 552), "START BATTLE!",
            start_size=36, min_size=20, fill=(255, 255, 255, 255),
            stroke_fill=(20, 145, 20, 255), stroke_width=2.2, font_path=ITALIC_FONT, pad_x=6,
        )

        im.save(EN_DIR / fn)
    return len(cards)


def _sample_tile_stroke(arr: np.ndarray, box: tuple[int, int, int, int]) -> tuple[int, int, int, int]:
    x0, y0, x1, y1 = box
    patch = arr[y0:y1, x0:x1]
    opaque = patch[:, :, 3] > 200
    rgb = patch[:, :, :3][opaque].astype(int)
    if rgb.size == 0:
        return (220, 40, 140, 255)
    sat = rgb.max(axis=1) - rgb.min(axis=1)
    non_w = (rgb.min(axis=1) < 175) & (sat > 35)
    if non_w.any():
        c = np.median(rgb[non_w], axis=0).astype(int)
        return (int(c[0]), int(c[1]), int(c[2]), 255)
    # Gray/neutral stroke (e.g. mob demons)
    dark = rgb.max(axis=1) < 180
    if dark.any():
        c = np.median(rgb[dark], axis=0).astype(int)
        return (int(c[0]), int(c[1]), int(c[2]), 255)
    return (110, 110, 110, 255)


def loc_btx_cs_files02() -> int:
    """Localize all 39 character select nameplates in btx_cs_files02.EPA (508x1778)."""
    im = Image.open(ORIG_DIR / "btx_cs_files02.EPA.png").convert("RGBA")
    arr = np.array(im, dtype=np.uint8)

    # 7 groups of 2 rows x 3 cols (last group has 1 row of 3) = 39 entries
    # Each group starts at gy = g * 254; row0 name band at gy+4..gy+44, row1 name band at gy+108..gy+148
    grid_names = [
        # Group 0 (y=0..254)
        [("Nanaka", "Lolotte", "Ria"), ("Nanaka (Demon)", "Misa", "Synn")],
        # Group 1 (y=254..508)
        [("Synn (Demon Lord)", "Macaron", "Yui (Frya Donuts)"), ("Azel", "Feena", "Temari (Temarin)")],
        # Group 2 (y=508..762)
        [("Chelsea", "Eauderourke", "Arden"), ("New Magical Girl Rin", "Pasta", "Soltia")],
        # Group 3 (y=762..1016)
        [("Bylous", "Melilot", "Kururu"), ("Bylous (Berserk)", "Masaki & Asna", "Chairman")],
        # Group 4 (y=1016..1270)
        [("Lilian", "Kayoko", "Illear"), ("Sally-chan", "Sakuyahime", "Lullshare")],
        # Group 5 (y=1270..1524)
        [("Paqy Demon", "Demon Mob (Spd)", "Cat Demon (Norm)"), ("Demon Mob (Norm)", "Demon Mob (Pwr)", "Cat Demon (Spd)")],
        # Group 6 (y=1524..1778)
        [("Cat Demon (Pwr)", "Shel", "Tsubame")],
    ]
    col_xs = [(2, 166), (170, 336), (338, 504)]

    for g, rows in enumerate(grid_names):
        gy = g * 254
        for r_idx, row_names in enumerate(rows):
            ny0 = gy + (2 if r_idx == 0 else 106)
            ny1 = ny0 + 38
            for c_idx, nm in enumerate(row_names):
                x0, x1 = col_xs[c_idx]
                stroke = _sample_tile_stroke(arr, (x0, ny0, x1, ny1))
                clear_box(im, (x0, ny0, x1, ny1))
                draw_text_in_box(
                    im, (x0 + 2, ny0 + 2, x1 - 2, ny1 - 2), nm,
                    start_size=26, min_size=12, fill=(255, 255, 255, 255),
                    stroke_fill=stroke, stroke_width=2.2, font_path=CONDENSED, align="left", pad_x=2,
                )

    im.save(EN_DIR / "btx_cs_files02.EPA.png")
    return 1


def loc_btx_st_status() -> int:
    """Localize opponent status nameplates in btx_st_status01/02/03.EPA (508x762)."""
    grid_names = [
        # Group 0 (y=0..254)
        [("Feena", "New Magical Girl Rin", "Chelsea"), ("Yui (Frya Donuts)", "Temari (Temarin)", "Sakuyahime")],
        # Group 1 (y=254..508)
        [("Kayoko", "Azel", "Macaron"), ("Lilian", "Magical Girl Committee", "Illear & Lullshare")],
        # Group 2 (y=508..762)
        [("Ryuusei Crusaders", "7 Demon Generals", "Maker All-Stars"), ("Shel", "Tsubame", None)],
    ]
    col_xs = [(2, 166), (170, 336), (338, 504)]

    for idx in (1, 2, 3):
        fn = f"btx_st_status0{idx}.EPA.png"
        im = Image.open(ORIG_DIR / fn).convert("RGBA")
        arr = np.array(im, dtype=np.uint8)
        for g, rows in enumerate(grid_names):
            gy = g * 254
            for r_idx, row_names in enumerate(rows):
                ny0 = gy + (2 if r_idx == 0 else 106)
                ny1 = ny0 + 38
                for c_idx, nm in enumerate(row_names):
                    if nm is None:
                        continue
                    x0, x1 = col_xs[c_idx]
                    stroke = _sample_tile_stroke(arr, (x0, ny0, x1, ny1))
                    clear_box(im, (x0, ny0, x1, ny1))
                    draw_text_in_box(
                        im, (x0 + 2, ny0 + 2, x1 - 2, ny1 - 2), nm,
                        start_size=26, min_size=12, fill=(255, 255, 255, 255),
                        stroke_fill=stroke, stroke_width=2.2, font_path=CONDENSED, align="left", pad_x=2,
                    )
        im.save(EN_DIR / fn)
    return 3


def loc_btx_sf_files01() -> int:
    """Localize Free Battle BGM & Time pill sheet btx_sf_files01.EPA (508x3302)."""
    im = Image.open(ORIG_DIR / "btx_sf_files01.EPA.png").convert("RGBA")
    arr = np.array(im, dtype=np.uint8)
    # Auto-detect blue pill bar y-ranges in x=8..410
    mask = (arr[:, 50:350, 3] > 200) & (arr[:, 50:350, 2] > 140) & (arr[:, 50:350, 0] < 60)
    rows = np.where(mask.any(axis=1))[0]
    bands: list[list[int]] = []
    for y in rows:
        if not bands or y > bands[-1][1] + 5:
            bands.append([int(y), int(y)])
        else:
            bands[-1][1] = int(y)
    # Keep only tall pill bars (h >= 55)
    bars = [b for b in bands if b[1] - b[0] >= 55]

    bar_texts: list[tuple[str, str | None] | None] = [
        ("Starry Crusaders", "Twinkle Crusaders"),
        ("Meteor Stream", "Twinkle Crusaders"),
        ("Blazing Strike", "Twinkle Crusaders"),
        ("Dance With Peeress!!", "Twinkle Crusaders"),
        ("Fatal Beat Clash", "Twinkle Crusaders"),
        ("One for all, all for one!!", "Twinkle Crusaders"),
        ("Chant Of Seraph", "Twinkle Crusaders"),
        ("Splendid Twister", "Twinkle Crusaders GoGo!"),
        ("Turbulence of Majesty", "Twinkle Crusaders PSS"),
        ("Aerial Rave - PSS Mix -", "Princess Witches"),
        ("Air Raid - PSS Mix -", "Princess Witches"),
        ("Assault Fight - PSS Mix -", "Princess Witches"),
        ("A Grudge Of The Darkness - PSS Mix -", "Princess Witches"),
        ("Shukufuku no Campanella - SB Mix -", "Shukufuku no Campanella"),
        ("Lapis Lazuli - SB Mix -", "Yoake Mae yori Ruriiro na"),
        ("Emiya - SB Mix -", "Fate/stay night"),
        ("Try on! - SB Mix -", "Tetote Try On!"),
        ("Flyable Heart - SB Mix -", "Flyable Heart"),
        ("Mecha Koi Ranman - SBX Mix -", "Tenshin Ranman -LUCKY or UNLUCKY!?-"),
        ("Futarishoku - SBX Mix -", "Koiiro Soramoyou -after happiness and extra hearts-"),
        ("I'll try my best!! - PSS Mix -", "Twinkle Crusaders"),
        ("Yumemiboshi boom!boom! - PSS Mix -", "Twinkle Crusaders"),
        ("Random", None),
        None,  # 300
        None,  # 500
        None,  # 999
        None,  # infinity
        ("STAR CARNIVAL - inst ver -", "Twinkle Crusaders"),
        ("Hoshi no Yuuki", "Twinkle Crusaders"),
        ("Hoshi no Yuuki - Iyashikei Mix -", "Twinkle Crusaders"),
        ("Last Fortune", "Twinkle Crusaders PSS"),
        ("Miracle Milky Way", "Twinkle Crusaders PSS"),
        ("Mecha Maji SSS! - SBX Mix -", "Majikoi! S"),
    ]
    assert len(bars) == len(bar_texts), f"btx_sf_files01: detected {len(bars)} bars, expected {len(bar_texts)}"

    # Build pristine blue pill template from the short "300" bar (index 23) — zero JP text near left/right stars!
    ref_y0, ref_y1 = bars[23]
    clean_blue_pill = _build_clean_pill_template(im, (4, ref_y0, 416, ref_y1 + 1), 60, 345)

    for (y0, y1), spec in zip(bars, bar_texts):
        if spec is None:
            continue
        l1, l2 = spec
        _replace_pill_bar_text(im, (4, y0, 416, y1 + 1), l1, l2, right_keep=56, clean_patch=clean_blue_pill)

    im.save(EN_DIR / "btx_sf_files01.EPA.png")
    return 1


def loc_btx_sf_stages() -> int:
    stages = [
        (1, "Normal Stage", "A standard battle stage"),
        (2, "Barrier", "No ring-outs; a damaging barrier encloses the stage"),
        (3, "Barrier x2", "Barrier stage with 2x barrier damage multiplier"),
        (4, "Re-Crea", "2x EX Gauge gain from standard actions"),
        (5, "Random", "Randomly selects from the 4 stage types"),
    ]
    for idx, title, desc in stages:
        fn = f"btx_sf_stage{idx}.EPA.png"
        im = Image.open(ORIG_DIR / fn).convert("RGBA")
        arr = np.array(im, dtype=np.uint8)
        # First COMPLETELY erase the original JP title & description (y=170..226, x=46..372)
        # by reconstructing the background from clean rows directly above (y=162..170) blended with deep blue!
        # That guarantees ZERO original Japanese characters peeking behind the new English text!
        clean_strip = np.mean(arr[160:170, 46:372, :3].astype(np.float32), axis=0)
        for py in range(170, 227):
            t = (py - 170) / 56.0
            # Smoothly darken from clean backdrop at y=170 into rich deep-blue readability strip at bottom
            tint = np.array([10.0, 32.0, 88.0], dtype=np.float32)
            mix = 0.25 + 0.65 * (t ** 0.75)
            row_rgb = np.clip(clean_strip * (1.0 - mix) + tint * mix, 0, 255).astype(np.uint8)
            arr[py, 46:372, :3] = row_rgb
            arr[py, 46:372, 3] = 255
        im = Image.fromarray(arr, "RGBA")
        draw_text_in_box(
            im, (52, 174, 368, 208), title,
            start_size=28, min_size=16, fill=(255, 255, 255, 255),
            stroke_fill=(0, 145, 235, 255), stroke_width=2.2, font_path=ITALIC_FONT, align="right", pad_x=4,
        )
        draw_text_in_box(
            im, (50, 207, 368, 226), desc,
            start_size=13, min_size=9, fill=(245, 250, 255, 255),
            stroke_fill=(10, 25, 65, 255), stroke_width=1.2, font_path=CONDENSED, align="right", pad_x=4,
        )
        im.save(EN_DIR / fn)
    return len(stages)


def loc_btx_ss_files01() -> int:
    """Localize Stage Select magenta opponent bars in btx_ss_files01.EPA (508x1270)."""
    im = Image.open(ORIG_DIR / "btx_ss_files01.EPA.png").convert("RGBA")
    arr = np.array(im, dtype=np.uint8)
    mask = (arr[:, 50:350, 3] > 200) & (arr[:, 50:350, 0] > 180) & (arr[:, 50:350, 2] > 100)
    rows = np.where(mask.any(axis=1))[0]
    bands: list[list[int]] = []
    for y in rows:
        if not bands or y > bands[-1][1] + 5:
            bands.append([int(y), int(y)])
        else:
            bands[-1][1] = int(y)
    bars = [b for b in bands if b[1] - b[0] >= 55]

    entries = [
        ("Feena Fam Earthlight", "Yoake Mae yori Ruriiro na"),
        ("Rin & Saber", "Fate/stay night"),
        ("Chelsea Arcot", "Shukufuku no Campanella"),
        ("Yui Inaba & Suzuno", "Flyable Heart"),
        ("Temari Tokura", "Tetote Try On!"),
        ("Unohana no Sakuya Hime", "Tenshin Ranman -LUCKY or UNLUCKY!?-"),
        ("Kayoko Kanou", "Koiiro Soramoyou -after happiness and extra hearts-"),
        ("Azel", "Twinkle Crusaders"),
        ("Macaron", "Twinkle Crusaders GoGo!"),
        ("Lilian", "Twinkle Crusaders PSS"),
        ("Kururu, Chairman, Masaki & Asna", "Princess Witches"),
        ("Illear & Lullshare", "Twinkle Crusaders PSS"),
        ("Nanaka, Lolotte, Misa, Ria, Synn", "Twinkle Crusaders"),
        ("Eauderourke, Soltia, Pasta, Bylous, Arden, Melilot", "Twinkle Crusaders"),
        ("Feena, Rin, Chelsea, Yui, Temari, Sakuyahime, Kayoko", "Guest Characters"),
    ]
    assert len(bars) == len(entries), f"btx_ss_files01: detected {len(bars)} bars, expected {len(entries)}"
    # Build pristine magenta pill template from short "Azel" bar (index 7) — zero JP text near left/right stars!
    ref_y0, ref_y1 = bars[7]
    clean_mag_pill = _build_clean_pill_template(im, (4, ref_y0, 416, ref_y1 + 1), 60, 345)

    for (y0, y1), (l1, l2) in zip(bars, entries):
        _replace_pill_bar_text(im, (4, y0, 416, y1 + 1), l1, l2, right_keep=56, clean_patch=clean_mag_pill)

    im.save(EN_DIR / "btx_ss_files01.EPA.png")
    return 1


def loc_btx_ss_files02() -> int:
    """Localize gold opponent titles in btx_ss_files02.EPA (508x1270)."""
    im = Image.open(ORIG_DIR / "btx_ss_files02.EPA.png").convert("RGBA")
    GOLD_TOP = (255, 250, 145)
    GOLD_BOT = (255, 210, 15)
    GOLD_STROKE = (130, 88, 5, 255)

    items = [
        ((2, 2, 235, 52),     "Macaron"),
        ((255, 2, 502, 52),   "Chelsea"),
        ((2, 56, 344, 108),   "New Magical Girl Rin"),
        ((348, 56, 504, 108), "Azel"),
        ((2, 112, 300, 166),  "Yui (Frya Donuts)"),
        ((304, 112, 504, 166), "Feena"),
        ((2, 168, 300, 222),  "Temari (Temarin)"),
        ((304, 168, 504, 222), "Kayoko"),
        ((2, 256, 358, 308),  "Unohana no Sakuya Hime"),
        ((2, 310, 198, 362),  "Lilian"),
        ((254, 310, 456, 362), "7 Demon Generals"),
        ((2, 366, 360, 418),  "Magical Girl Committee"),
        ((2, 422, 390, 474),  "Illear & Lullshare"),
        ((2, 510, 384, 562),  "Ryuusei Crusaders"),
        ((2, 564, 384, 616),  "Maker All-Stars"),
    ]
    dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    for box, txt in items:
        x0, y0, x1, y1 = box
        clear_box(im, box)
        fnt = fit_font(dummy, txt, (x1 - x0) - 8, 38, min_size=18, font_path=CONDENSED)
        draw_gradient_outlined_text(
            im, (x0 + 4, (y0 + y1) // 2), txt, fnt,
            top_color=GOLD_TOP, bot_color=GOLD_BOT,
            stroke_fill=GOLD_STROKE, stroke_width=2.4, anchor="lm",
        )

    im.save(EN_DIR / "btx_ss_files02.EPA.png")
    return 1


def main() -> int:
    EN_DIR.mkdir(parents=True, exist_ok=True)
    n = 0
    n += loc_sbb_ss_files01()
    n += loc_sbb_ss_resbase()
    n += loc_btx_cs_files02()
    n += loc_btx_st_status()
    n += loc_btx_sf_files01()
    n += loc_btx_sf_stages()
    n += loc_btx_ss_files01()
    n += loc_btx_ss_files02()
    print(f"Localized {n} Tier 1 select/mode sheets.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
