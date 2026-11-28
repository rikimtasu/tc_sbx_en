"""Localize Tier 1 SBX menus, caution, save/load, retry choices, status/tutorial lists, and phase banners (14 sheets)."""
from __future__ import annotations

import json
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


def loc_sys_caution() -> int:
    im = Image.open(ORIG_DIR / "sys_caution.EPA.png").convert("RGBA")
    w, h = im.size
    arr = np.array(im, dtype=np.uint8)
    # SBX sys_caution has a crisp gray triangle-exclamation outline on pure white.
    # Erase dark text (<150) & its drop shadow (150..215 near text) while preserving the light-gray triangle!
    # Even cleaner: reconstruct the exact crisp gray warning triangle + white background cleanly!
    canvas = Image.new("RGBA", (w, h), (255, 255, 255, 255))
    # Preserve original triangle pixels outside the central text band y=215..410, and restore clean triangle stroke
    # Actually the triangle outline is uniform gray (~175) in non-text areas. Let's draw a crisp supersampled warning triangle!
    hi = Image.new("RGBA", (w * 2, h * 2), (255, 255, 255, 255))
    hd = ImageDraw.Draw(hi)
    tri_col = (182, 182, 182, 255)
    cx = w  # 1024 in 2x
    # Triangle vertices matching original proportions (top ~230, bottom ~866, left ~660, right ~1388 in 2x)
    pts = [(cx, 232), (664, 868), (1384, 868)]
    hd.line([pts[0], pts[1], pts[2], pts[0]], fill=tri_col, width=7, joint="curve")
    # Inner '!' outline matching original
    hd.rounded_rectangle((cx - 42, 392, cx + 42, 680), radius=40, outline=tri_col, width=6)
    hd.ellipse((cx - 46, 712, cx + 46, 804), outline=tri_col, width=6)
    canvas = hi.resize((w, h), Image.Resampling.LANCZOS)

    draw = ImageDraw.Draw(canvas)
    serif_b = Path(r"C:\Windows\Fonts\georgiab.ttf")
    serif_r = Path(r"C:\Windows\Fonts\georgia.ttf")
    f_title = load_font(26, serif_b if serif_b.is_file() else DEFAULT_FONT)
    f_body = load_font(21, serif_b if serif_b.is_file() else DEFAULT_FONT)

    # Subtle soft drop shadow + crisp dark text matching original SBX caution layout
    lines = [
        (232, "This work is a work of fiction.", f_title),
        (270, "All characters, groups, and events are entirely fictitious.", f_body),
        (304, "This software is intended solely for adults aged 18 and older with sound judgment.", f_body),
        (338, "Anyone under 18, those uncomfortable with sexual content,", f_body),
        (372, "or those unable to distinguish fiction from reality are prohibited from playing.", f_body),
    ]
    for y, txt, fnt in lines:
        draw.text((w // 2 + 2, y + 2), txt, font=fnt, fill=(195, 195, 195, 255), anchor="mm")
        draw.text((w // 2, y), txt, font=fnt, fill=(15, 15, 15, 255), anchor="mm")
    draw.line((320, 250, w - 320, 250), fill=(40, 40, 40, 255), width=2)

    canvas.save(EN_DIR / "sys_caution.EPA.png")
    return 1


def _render_main_btn_hover_bar(im: Image.Image, x: int, y: int, w: int, h: int, text: str) -> None:
    """Keep the yellow star on left (~x..x+28), rebuild smooth cyan horizontal streak, and draw gold-outlined italic EN text."""
    # Clear text area to the right of the yellow star (x+24..x+w) while preserving the star at x..x+26
    arr = np.array(im, dtype=np.uint8)
    # Sample cyan streak vertical profile from the clean right tail of the first button (x=310..335, y=42..68)
    # Or construct the exact smooth cyan fade bar (RGB=(120,248,255), alpha fades from 195 -> 0 horizontally)
    star_keep = 24
    bx0 = x + star_keep
    bx1 = min(im.width, x + w)
    by0 = y
    by1 = min(im.height, y + h)
    # Clear old text+streak region right of star (strictly inside rect x..x+w so adjacent buttons like EASY are never touched!)
    arr[by0:by1, bx0:bx1] = [0, 0, 0, 0]
    # Reconstruct translucent cyan streak band behind text (middle ~55% of height, fading smoothly right)
    band_y0 = by0 + int(h * 0.28)
    band_y1 = by0 + int(h * 0.78)
    span_x = max(1, bx1 - bx0)
    for px in range(bx0, bx1):
        t = (px - bx0) / span_x
        a = int(round(175 * max(0.0, 1.0 - t * 1.05)))
        if a > 0:
            arr[band_y0:band_y1, px] = [110, 245, 255, a]
    im.paste(Image.fromarray(arr, "RGBA"), (0, 0))
    draw_text_in_box(
        im,
        (x + star_keep, y, x + w, y + h),
        text,
        start_size=24,
        min_size=14,
        fill=(255, 255, 255, 255),
        stroke_fill=(242, 185, 0, 255),
        stroke_width=2.2,
        font_path=ITALIC_FONT,
        align="left",
        pad_x=2,
    )


def loc_sb_main_files01() -> int:
    im = Image.open(ORIG_DIR / "sb_main_files01.EPA.png").convert("RGBA")
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["sb_main_files01.epa"]
    by_def = {r["def"].lower(): r["rect"] for r in rects}

    # Map def filename -> English label (None = already English)
    labels = {
        "sb_title_btn_0104.def": "KuruKuru Card",
        "sb_title_btn_0105.def": "Tutorial",
        "sb_title_btn_0106.def": "Status",
        "sb_title_btn_0107.def": "Options",
        "sb_title_btn_0202.def": "Continue",
        "sb_title_btn_0108.def": "Exit Game",
        "sb_title_btn_0203.def": "Back",
        "sb_title_btn_0201.def": "New Game",
        "sb_title_btn_0502.def": "Edit Card",
        "sb_title_btn_0103.def": "Versus Mode",
        "sb_title_btn_0501.def": "View Card",
    }

    for df, txt in labels.items():
        x, y, w, h = by_def[df]
        # Normal state: clear (x..x+w, y..y+h) and draw white italic with hot-pink outline + subtle blue drop
        clear_box(im, (x, y, x + w, y + h))
        draw_text_in_box(
            im,
            (x + 18, y, x + w, y + h),
            txt,
            start_size=24,
            min_size=14,
            fill=(255, 255, 255, 255),
            stroke_fill=(245, 30, 145, 255),
            stroke_width=2.2,
            font_path=ITALIC_FONT,
            align="left",
            pad_x=2,
        )
        # Hover state sits directly below (+38 px) with the yellow star + cyan streak!
        _render_main_btn_hover_bar(im, x, y + 38, w, h, txt)

    im.save(EN_DIR / "sb_main_files01.EPA.png")
    return 1


def loc_sbx_sl_files01() -> int:
    im = Image.open(ORIG_DIR / "sbx_sl_files01.EPA.png").convert("RGBA")
    PURPLE = (78, 32, 138, 255)
    BLUE = (18, 128, 245, 255)

    # 1. Time unit kanji "時間 分 秒" at x=594..714, y=334..366 (to the right of "/:pts f")
    clear_box(im, (598, 333, 718, 368))
    # Keep exact 3-slot spacing for h / m / s
    for ux, ch in [(604, "h"), (652, "m"), (688, "s")]:
        draw_text_in_box(im, (ux, 333, ux + 30, 368), ch, start_size=22, min_size=14, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=2.0, font_path=CONDENSED, pad_x=1)

    # 2. "はい" (x=508..576, y=368..406) & "いいえ" (x=576..668, y=368..406)
    clear_box(im, (506, 367, 668, 408))
    draw_text_in_box(im, (508, 368, 574, 406), "Yes", start_size=26, min_size=16, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=2.2, font_path=CONDENSED, pad_x=2)
    draw_text_in_box(im, (578, 368, 662, 406), "No", start_size=26, min_size=16, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=2.2, font_path=CONDENSED, pad_x=2)

    # 3. Confirmation prompts (middle right: ORIG y=430..454 and y=457..481, x=509..753)
    clear_box(im, (506, 428, 760, 486))
    draw_text_in_box(im, (508, 430, 754, 454), "Save this data?", start_size=19, min_size=12, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=1.8, align="left", pad_x=2)
    draw_text_in_box(im, (508, 457, 754, 481), "Load this data?", start_size=19, min_size=12, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=1.8, align="left", pad_x=2)

    # 4. Bottom right: "データ削除" (x=508..604, y=758..786) & "戻る" (x=608..650, y=758..786); ★ is at x=654..700
    clear_box(im, (506, 754, 652, 790))
    draw_text_in_box(im, (506, 757, 598, 786), "Delete Data", start_size=17, min_size=11, fill=(255, 255, 255, 255), stroke_fill=BLUE, stroke_width=1.9, font_path=CONDENSED, pad_x=2)
    draw_text_in_box(im, (606, 757, 650, 786), "Back", start_size=17, min_size=11, fill=(255, 255, 255, 255), stroke_fill=BLUE, stroke_width=1.9, font_path=CONDENSED, pad_x=1)

    # 5. Bottom right 3 confirmation lines (ORIG y=816..840, 843..867, 870..894, x=509..794!)
    clear_box(im, (506, 812, 804, 898))
    draw_text_in_box(im, (508, 816, 798, 840), "Save to this slot?", start_size=19, min_size=12, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=1.8, align="left", pad_x=2)
    draw_text_in_box(im, (508, 843, 798, 867), "Delete this save data?", start_size=19, min_size=12, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=1.8, align="left", pad_x=2)
    draw_text_in_box(im, (508, 870, 798, 894), "Overwrite this save slot?", start_size=19, min_size=12, fill=(255, 255, 255, 255), stroke_fill=PURPLE, stroke_width=1.8, align="left", pad_x=2)

    im.save(EN_DIR / "sbx_sl_files01.EPA.png")
    return 1


def loc_sys_sbxsw_001() -> int:
    im = Image.open(ORIG_DIR / "sys_sbxsw_001.EPA.png").convert("RGBA")
    rows = [
        (1,   "Fight Again (Same Party)!!", (245, 105, 165, 255), (255, 215, 70, 255)),
        (98,  "Fight Again (Same Party)!!", (225, 25, 20, 255),   (255, 210, 40, 255)),
        (195, "Fight Again (Change Party)!!", (245, 105, 165, 255), (255, 215, 70, 255)),
        (292, "Fight Again (Change Party)!!", (225, 25, 20, 255),   (255, 210, 40, 255)),
        (389, "Change Opponent",              (245, 105, 165, 255), (255, 215, 70, 255)),
        (486, "Change Opponent",              (225, 25, 20, 255),   (255, 210, 40, 255)),
    ]
    for y0, txt, fill_col, stroke_col in rows:
        # Interior of white pill bar between left & right flower art is cleanly pure white at x=150..590, y0+18..y0+74
        clear_box(im, (150, y0 + 18, 590, y0 + 74), (255, 255, 255, 255))
        draw_text_in_box(
            im,
            (150, y0 + 18, 590, y0 + 74),
            txt,
            start_size=34,
            min_size=18,
            fill=fill_col,
            stroke_fill=stroke_col,
            stroke_width=2.0,
            font_path=ITALIC_FONT,
            pad_x=8,
        )
    im.save(EN_DIR / "sys_sbxsw_001.EPA.png")
    return 1


STATUS_NAMES: dict[str, str] = {
    "sb_status_btn_28.def": "Synn",
    "sb_status_btn_29.def": "Synn (Demon)",
    "sb_status_btn_01.def": "Nanaka",
    "sb_status_btn_30.def": "Nanaka (Demon)",
    "sb_status_btn_02.def": "Lolotte",
    "sb_status_btn_03.def": "Misa",
    "sb_status_btn_04.def": "Ria",
    "sb_status_btn_05.def": "Azel",
    "sb_status_btn_13.def": "Macaron",
    "sb_status_btn_57.def": "Illear",
    "sb_status_btn_56.def": "Lullshare",
    "sb_status_btn_51.def": "Kururu",
    "sb_status_btn_53.def": "Chairman",
    "sb_status_btn_50.def": "Masaki",
    "sb_status_btn_55.def": "Lilian",
    "sb_status_btn_15.def": "Feena",
    "sb_status_btn_17.def": "Yui",
    "sb_status_btn_19.def": "Temari",
    "sb_status_btn_21.def": "Chelsea",
    "sb_status_btn_24.def": "Rin",
    "sb_status_btn_25.def": "Sakuyahime",
    "sb_status_btn_26.def": "Kayoko",
    "sb_status_btn_09.def": "Melilot",
    "sb_status_btn_06.def": "Sally-chan",
    "sb_status_btn_31.def": "Eauderourke",
    "sb_status_btn_32.def": "Arden",
    "sb_status_btn_33.def": "Pasta",
    "sb_status_btn_34.def": "Soltia",
    "sb_status_btn_35.def": "Bylous",
    "sb_status_btn_36.def": "Bylous (Berserk)",
    "sb_status_btn_38.def": "Demon Mob N",
    "sb_status_btn_39.def": "Demon Mob S",
    "sb_status_btn_40.def": "Demon Mob P",
    "sb_status_btn_41.def": "Cat Demon N",
    "sb_status_btn_42.def": "Cat Demon S",
    "sb_status_btn_43.def": "Cat Demon P",
    "sb_status_btn_37.def": "Paqy Demon",
    "sb_status_btn_60.def": "Shel",
    "sb_status_btn_27.def": "Tsubame",
}

# Solid-fill clear width (px from button left) before 8px fade into portrait,
# sized per button to erase 100% of original JP text + outline without over-covering portraits.
STATUS_SOLID_CLEAR: dict[str, int] = {
    "sb_status_btn_27.def": 68,   # 燕
    "sb_status_btn_04.def": 68,   # リア
    "sb_status_btn_24.def": 68,   # りん
    "sb_status_btn_28.def": 72,   # シン
    "sb_status_btn_50.def": 74,   # 真樹
    "sb_status_btn_03.def": 74,   # 聖沙
    "sb_status_btn_57.def": 74,   # イレア
    "sb_status_btn_33.def": 74,   # パスタ
    "sb_status_btn_05.def": 76,   # アゼル
    "sb_status_btn_17.def": 76,   # 結衣
    "sb_status_btn_19.def": 76,   # 手鞠
    "sb_status_btn_51.def": 76,   # クルル
    "sb_status_btn_01.def": 78,   # ナナカ
    "sb_status_btn_53.def": 80,   # 委員長
    "sb_status_btn_60.def": 80,   # シエル
    "sb_status_btn_15.def": 82,   # フィーナ
    "sb_status_btn_26.def": 84,   # 佳代子
    "sb_status_btn_55.def": 88,   # リリアン
    "sb_status_btn_09.def": 90,   # メリロット
    "sb_status_btn_32.def": 90,   # アーディン
    "sb_status_btn_02.def": 90,   # ロロット
    "sb_status_btn_31.def": 92,   # オデローク
    "sb_status_btn_35.def": 90,   # バイラス
    "sb_status_btn_56.def": 92,   # ルルシェ
    "sb_status_btn_13.def": 92,   # マカロン
    "sb_status_btn_34.def": 93,   # ソルティア
    "sb_status_btn_21.def": 94,   # チェルシー
    "sb_status_btn_29.def": 98,   # シン(魔王)
    "sb_status_btn_30.def": 102,  # ナナカ(魔族)
    "sb_status_btn_38.def": 104,  # ザコ魔族N
    "sb_status_btn_39.def": 100,  # ザコ魔族S
    "sb_status_btn_40.def": 100,  # ザコ魔族P
    "sb_status_btn_41.def": 102,  # ネコ魔族N
    "sb_status_btn_42.def": 100,  # ネコ魔族S
    "sb_status_btn_43.def": 100,  # ネコ魔族P
    "sb_status_btn_06.def": 106,  # サリーちゃん
    "sb_status_btn_25.def": 108,  # 卯花之佐久夜姫
    "sb_status_btn_37.def": 110,  # パッキー魔族
    "sb_status_btn_36.def": 120,  # バイラス(暴走)
}

TUTO_TITLES: dict[str, str] = {
    "sb_tuto_btn_01.def": "Basic Combat",
    "sb_tuto_btn_02.def": "Unison Attack",
    "sb_tuto_btn_03.def": "Rumble Attack",
    "sb_tuto_btn_04.def": "Assist",
    "sb_tuto_btn_05.def": "Watch Out for EX Attacks",
    "sb_tuto_btn_06.def": "Evolved EX Attacks",
    "sb_tuto_btn_07.def": "Break Through Barriers",
    "sb_tuto_btn_21.def": "Shel",
    "sb_tuto_btn_08.def": "Feena Fam Earthlight",
    "sb_tuto_btn_09.def": "Yui Inaba",
    "sb_tuto_btn_10.def": "Temari Tokura",
    "sb_tuto_btn_11.def": "Chelsea Arcot",
    "sb_tuto_btn_12.def": "Rin Tohsaka",
    "sb_tuto_btn_13.def": "Unohana no Sakuya Hime",
    "sb_tuto_btn_14.def": "Kayoko Kanou",
    "sb_tuto_btn_22.def": "Tsubame Matsunaga",
    "sb_tuto_btn_15.def": "Azel",
    "sb_tuto_btn_16.def": "Macaron",
    "sb_tuto_btn_17.def": "Illear",
    "sb_tuto_btn_18.def": "Lullshare",
    "sb_tuto_btn_19.def": "Lilian",
    "sb_tuto_btn_20.def": "Magical Girl Committee",
}


def _find_pill_inner_y(arr: np.ndarray) -> tuple[int, int]:
    """Detect exact inner vertical bounds (y0, y1) inside the mint-green pill border."""
    h, w = arr.shape[:2]
    cx = min(w - 1, max(0, w // 2))
    col = arr[:, cx]
    is_green = (col[:, 0] < 35) & (col[:, 1] > 225) & (col[:, 2] > 120) & (col[:, 3] > 200)
    top_candidates = np.where(is_green[: min(6, h)])[0]
    bot_candidates = np.where(is_green[max(0, h - 6) :])[0] + max(0, h - 6)
    if len(top_candidates) and len(bot_candidates):
        top_g = int(top_candidates[0])
        bot_g = int(bot_candidates[-1])
        # Skip 3px (green border, inner rim, bevel) on top and 2px (bevel/rim, green) on bottom
        return top_g + 3, bot_g - 2
    return 4, h - 4


def _draw_pill_label(
    im: Image.Image,
    rect: list[int],
    text: str,
    keep_right_portrait: bool,
    clean_grad: np.ndarray | None = None,
    solid_clear_x: int = 92,
    stroke_fill: tuple[int, int, int, int] = (0, 145, 215, 255),
) -> None:
    x, y, w, h = rect
    arr = np.array(im.crop((x, y, x + w, y + h)), dtype=np.uint8)
    iy0, iy1 = _find_pill_inner_y(arr)
    inner_h = iy1 - iy0
    if clean_grad is not None and len(clean_grad) >= inner_h:
        grad = clean_grad[:inner_h]
    else:
        grad = np.median(arr[iy0:iy1, 6:10, :], axis=1).astype(np.uint8)

    if keep_right_portrait:
        solid_end = min(w - 12, max(20, solid_clear_x))
        fade_w = 8
        fade_end = min(w - 6, solid_end + fade_w)
        for k_y, py in enumerate(range(iy0, iy1)):
            g = grad[k_y]
            arr[py, 5:solid_end] = g
            for k, px in enumerate(range(solid_end, fade_end)):
                t = (k + 1) / float(max(1, fade_end - solid_end + 1))
                arr[py, px, :3] = (g[:3] * (1.0 - t) + arr[py, px, :3] * t).astype(np.uint8)
        im.paste(Image.fromarray(arr, "RGBA"), (x, y))
        draw_text_in_box(
            im,
            (x + 7, y + iy0, x + min(w - 8, max(solid_end + 10, 114)), y + iy1),
            text,
            start_size=20,
            min_size=10,
            fill=(255, 255, 255, 255),
            stroke_fill=stroke_fill,
            stroke_width=1.8,
            font_path=CONDENSED,
            align="left",
            pad_x=2,
        )
    else:
        for k_y, py in enumerate(range(iy0, iy1)):
            arr[py, 6 : w - 6] = grad[k_y]
        im.paste(Image.fromarray(arr, "RGBA"), (x, y))
        draw_text_in_box(
            im,
            (x + 9, y + iy0, x + w - 8, y + iy1),
            text,
            start_size=21,
            min_size=11,
            fill=(255, 255, 255, 255),
            stroke_fill=stroke_fill,
            stroke_width=1.8,
            font_path=CONDENSED,
            align="left",
            pad_x=4,
        )


def _sample_pill_inner_grad(im: Image.Image, rect: list[int], col_x0: int, col_x1: int) -> np.ndarray:
    x, y, w, h = rect
    arr = np.array(im.crop((x, y, x + w, y + h)), dtype=np.uint8)
    iy0, iy1 = _find_pill_inner_y(arr)
    return np.median(arr[iy0:iy1, col_x0:col_x1, :], axis=1).astype(np.uint8)


def _replace_header_subtitle(
    im: Image.Image,
    erase_box: tuple[int, int, int, int],
    text_box: tuple[int, int, int, int],
    text: str,
) -> None:
    """Erase Japanese subtitle on red-orange header banner while preserving stars, then draw EN subtitle."""
    arr = np.array(im, dtype=np.uint8)
    x0, y0, x1, y1 = erase_box
    # Horizontal gradient is uniform across x on the left margin (x=4..12)
    ref = np.median(arr[y0:y1, 4:12, :], axis=1).astype(np.uint8)
    for dy, py in enumerate(range(y0, y1)):
        # Only overwrite pixels inside erase_box; on the far right (last 5 px) skip bright non-blue star pixels
        for px in range(x0, x1):
            r, g, b, a = int(arr[py, px, 0]), int(arr[py, px, 1]), int(arr[py, px, 2]), int(arr[py, px, 3])
            if px >= x1 - 5 and r > 235 and g > 220 and b > 220:
                # Preserve white/yellow star pixel touching right edge
                continue
            arr[py, px] = ref[dy]
    im.paste(Image.fromarray(arr, "RGBA"), (0, 0))
    draw_text_in_box(
        im,
        text_box,
        text,
        start_size=16,
        min_size=11,
        fill=(255, 255, 255, 255),
        stroke_fill=(0, 152, 248, 255),
        stroke_width=2.0,
        font_path=ITALIC_FONT,
        align="center",
        pad_x=4,
    )


def loc_sb_status_files01() -> int:
    im = Image.open(ORIG_DIR / "sb_status_files01.EPA.png").convert("RGBA")
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["sb_status_files01.epa"]
    by_def = {r["def"].lower(): r["rect"] for r in rects}
    # Sample clean dark-teal pill gradient ONCE from Synn's card (sb_status_btn_28) at x=54..62
    clean_teal_grad = _sample_pill_inner_grad(im, by_def["sb_status_btn_28.def"], 54, 62)

    for r in rects:
        df = r["def"].lower()
        nm = STATUS_NAMES.get(df)
        if nm:
            _draw_pill_label(
                im,
                r["rect"],
                nm,
                keep_right_portrait=True,
                clean_grad=clean_teal_grad,
                solid_clear_x=STATUS_SOLID_CLEAR.get(df, 92),
                stroke_fill=(0, 145, 215, 255),
            )
    im.save(EN_DIR / "sb_status_files01.EPA.png")
    return 1


def loc_sb_status_bg03() -> int:
    im = Image.open(ORIG_DIR / "sb_status_bg03.EPA.png").convert("RGBA")
    _replace_header_subtitle(
        im,
        erase_box=(44, 59, 293, 77),
        text_box=(36, 56, 296, 78),
        text="Select a character.",
    )
    im.save(EN_DIR / "sb_status_bg03.EPA.png")
    return 1


def loc_sb_status_bg04() -> int:
    im = Image.open(ORIG_DIR / "sb_status_bg04.EPA.png").convert("RGBA")
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["sb_status_files01.epa"]
    by_def = {r["def"].lower(): r for r in rects}
    # sb_status_bg04.def has xpos=0, ypos=100; sample clean yellow gradient from Synn's card at x=54..62
    synn = by_def["sb_status_btn_28.def"]
    sx, sy = synn["pos"][0], synn["pos"][1] - 100
    sw, sh = synn["rect"][2], synn["rect"][3]
    clean_yellow_grad = _sample_pill_inner_grad(im, [sx, sy, sw, sh], 54, 62)

    for r in rects:
        df = r["def"].lower()
        nm = STATUS_NAMES.get(df)
        if nm and "pos" in r:
            bx, by = r["pos"][0], r["pos"][1] - 100
            bw, bh = r["rect"][2], r["rect"][3]
            _draw_pill_label(
                im,
                [bx, by, bw, bh],
                nm,
                keep_right_portrait=True,
                clean_grad=clean_yellow_grad,
                solid_clear_x=STATUS_SOLID_CLEAR.get(df, 92),
                stroke_fill=(242, 138, 0, 255),
            )
    im.save(EN_DIR / "sb_status_bg04.EPA.png")
    return 1


def loc_sb_tuto_files01() -> int:
    im = Image.open(ORIG_DIR / "sb_tuto_files01.EPA.png").convert("RGBA")
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["sb_tuto_files01.epa"]
    by_def = {r["def"].lower(): r["rect"] for r in rects}
    clean_teal_grad = _sample_pill_inner_grad(im, by_def["sb_tuto_btn_01.def"], 250, 300)
    for r in rects:
        nm = TUTO_TITLES.get(r["def"].lower())
        if nm:
            _draw_pill_label(
                im,
                r["rect"],
                nm,
                keep_right_portrait=False,
                clean_grad=clean_teal_grad,
                stroke_fill=(0, 130, 200, 255),
            )
    im.save(EN_DIR / "sb_tuto_files01.EPA.png")
    return 1


def loc_sb_tuto_bg03() -> int:
    im = Image.open(ORIG_DIR / "sb_tuto_bg03.EPA.png").convert("RGBA")
    _replace_header_subtitle(
        im,
        erase_box=(28, 54, 286, 72),
        text_box=(20, 52, 290, 74),
        text="Select a tutorial.",
    )
    rects = json.loads(RECTS_PATH.read_text(encoding="utf-8"))["sb_tuto_files01.epa"]
    by_def = {r["def"].lower(): r for r in rects}
    b1 = by_def["sb_tuto_btn_01.def"]
    clean_yellow_grad = _sample_pill_inner_grad(
        im, [b1["pos"][0], b1["pos"][1], b1["rect"][2], b1["rect"][3]], 250, 300
    )
    for r in rects:
        nm = TUTO_TITLES.get(r["def"].lower())
        if nm and "pos" in r:
            bx, by = r["pos"][0], r["pos"][1]
            bw, bh = r["rect"][2], r["rect"][3]
            _draw_pill_label(
                im,
                [bx, by, bw, bh],
                nm,
                keep_right_portrait=False,
                clean_grad=clean_yellow_grad,
                stroke_fill=(242, 138, 0, 255),
            )
    im.save(EN_DIR / "sb_tuto_bg03.EPA.png")
    return 1


def loc_phase_banners() -> int:
    specs = [
        ("sbx_phase01.EPA", "sbx_phase01ef.EPA", (90, 315, 934, 435), "GUEST CHARACTERS", 74),
        ("sbx_phase02.EPA", "sbx_phase02ef.EPA", (120, 315, 904, 435), "ELITE FOUR", 82),
        ("sbx_phase03.EPA", "sbx_phase03ef.EPA", (120, 315, 904, 435), "LAST BOSS", 82),
        ("sbb_phase.EPA",   "sbb_phaseef.EPA",   (160, 355, 864, 420), "Choose your opponent!", 42),
    ]
    cnt = 0
    for main_name, ef_name, box, txt, fsz in specs:
        im = Image.open(ORIG_DIR / f"{main_name}.png").convert("RGBA")
        clear_box(im, box)
        # Render gold-yellow gradient with deep magenta outline + soft drop shadow matching original PHASE text
        x0, y0, x1, y1 = box
        cx, cy = (x0 + x1) // 2, (y0 + y1) // 2
        dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
        fnt = fit_font(dummy, txt, (x1 - x0) - 20, fsz, min_size=24, font_path=DEFAULT_FONT)
        # Drop shadow
        sh = Image.new("RGBA", im.size, (0, 0, 0, 0))
        draw_outlined_text(sh, (cx + 4, cy + 5), txt, fnt, fill=(90, 10, 50, 130), stroke_fill=(90, 10, 50, 130), stroke_width=4.5, anchor="mm")
        sh = sh.filter(ImageFilter.GaussianBlur(4.0))
        im.alpha_composite(sh)
        draw_gradient_outlined_text(
            im, (cx, cy), txt, fnt,
            top_color=(255, 255, 235), bot_color=(255, 215, 30),
            stroke_fill=(205, 10, 100, 255), stroke_width=4.2, anchor="mm",
        )
        im.save(EN_DIR / f"{main_name}.png")
        cnt += 1

        # Build matching 512x307 purple/magenta glow *ef.EPA on black (additive glow)
        ef_orig = Image.open(ORIG_DIR / f"{ef_name}.png").convert("RGBA")
        ew, eh = ef_orig.size
        # Downscale localized main image and tint into violet-magenta glow on black
        small = im.resize((ew, eh), Image.Resampling.LANCZOS)
        sa = np.array(small, dtype=np.float32)
        alpha_norm = sa[:, :, 3] / 255.0
        # Match original purple-pink glow palette
        glow_rgba = np.zeros((eh, ew, 4), dtype=np.uint8)
        glow_rgba[:, :, 0] = np.clip(alpha_norm * 245, 0, 255).astype(np.uint8)
        glow_rgba[:, :, 1] = np.clip(alpha_norm * 95, 0, 255).astype(np.uint8)
        glow_rgba[:, :, 2] = np.clip(alpha_norm * 255, 0, 255).astype(np.uint8)
        glow_rgba[:, :, 3] = 255
        glow_im = Image.fromarray(glow_rgba, "RGBA").filter(ImageFilter.GaussianBlur(4.5))
        glow_im.save(EN_DIR / f"{ef_name}.png")
        cnt += 1
    return cnt


def main() -> int:
    EN_DIR.mkdir(parents=True, exist_ok=True)
    n = 0
    n += loc_sys_caution()
    n += loc_sb_main_files01()
    n += loc_sbx_sl_files01()
    n += loc_sys_sbxsw_001()
    n += loc_sb_status_files01()
    n += loc_sb_status_bg03()
    n += loc_sb_status_bg04()
    n += loc_sb_tuto_files01()
    n += loc_sb_tuto_bg03()
    n += loc_phase_banners()
    print(f"Localized {n} Tier 1 menu/phase sheets.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
