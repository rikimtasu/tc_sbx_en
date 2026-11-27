"""Localize Tier 2 EX Attack name callouts (49 btl_exname_*.EPA) and Trophy titles (12 trophy_c*c.EPA)."""
from __future__ import annotations

import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "sbx" / "ui"))
from render_helpers import DEFAULT_FONT, clear_box, draw_text_in_box  # noqa: E402

ORIG_DIR = ROOT / "work" / "ui_orig"
EN_DIR = ROOT / "work" / "ui_en"

BOLD_ITALIC = Path(r"C:\Windows\Fonts\segoeuiz.ttf")
CONDENSED = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\BarlowSemiCondensed\BarlowSemiCondensed-Bold.ttf")
if not CONDENSED.is_file():
    CONDENSED = DEFAULT_FONT
ITALIC_FONT = BOLD_ITALIC if BOLD_ITALIC.is_file() else DEFAULT_FONT

# Exact 4-row EX Attack callout table (Row 0=Right, Row 1=Down, Row 2=Left, Row 3=Up)
# Verified directly row-by-row against work/ui_orig/btl_exname_*.EPA.png
EX_NAMES: dict[str, tuple[str, str, str, str]] = {
    "ch01A": ("Raging Nova", "Raging Nova", "Raging Nova", "Raging Nova"),
    "ch01B": ("Volcane Melt Swarm", "Volcane Melt Swarm", "Volcane Melt Swarm", "Volcane Melt Swarm"),
    "ch02":  ("Seraphic Whisper", "Seraphic Whisper", "Absolute Tears", "Absolute Tears"),
    "ch03A": ("Blastic Cyclone", "Blastic Cyclone", "Noblesse Laser", "Noblesse Laser"),
    "ch03B": ("Blastic Cyclone", "Blastic Cyclone", "Dimensional Wave", "Dimensional Wave"),
    "ch04A": ("Sprite Strain", "Sprite Strain", "Cardinal Brightia", "Cardinal Brightia"),
    "ch04B": ("Sprite Strain", "Sprite Strain", "Execute Divinity", "Execute Divinity"),
    "ch05A": ("Barrier of Light", "Barrier of Light", "Sanction of Light", "Sanction of Light"),
    "ch05B": ("Barrier of Light", "Barrier of Light", "Sanction of Light", "Sanction of Light"),
    "ch06":  ("Doki-Doki Demon Mail-Order", "Doki-Doki Demon Mail-Order", "Doki-Doki Demon Mail-Order", "Doki-Doki Demon Mail-Order"),
    "ch09":  ("Shadow Reactor", "Aqua Salvation", "Boost Frenzy", "Bolt Stinger"),
    "ch13":  ("Legionic Weaver", "Legionic Weaver", "Burn Comet Splash", "Burn Comet Splash"),
    "ch15":  ("Lost Technology: IF", "Lost Technology: IF", "Earthlight Limit Break", "Earthlight Limit Break"),
    "ch17":  ("Secret Stash of Snacks", "Secret Stash of Snacks", "Prism Frya Fire", "Prism Frya Fire"),
    "ch19":  ("Electrical Camouflage", "Chee-Kama Squall", "None", "Lovely Rabbit Dancing"),
    "ch21":  ("Shining Ruler", "Shining Ruler", "Divine Slash", "Divine Slash"),
    "ch24":  ("Photonic Cage", "Little Excalibur", "Cutting Seven Colors", "Scarlet Dracul Anchor"),
    "ch25":  ("Local Deity's Blessing", "Leyline Activation", "Divine Punishment Beam", "Ruri, Go!"),
    "ch26":  ("Don't Forget That Girl!?", "Don't Forget That Girl!?", "Clear and Serene Mind", "Clear and Serene Mind"),
    "ch27A": ("Recovery", "Darkness Parrish", "Fire Horner", "Stun Leon"),
    "ch27B": ("Recovery", "Darkness Parrish", "Fire Horner", "Stun Leon"),
    "ch28A": ("Fatality Force", "Fatality Force", "Demon's Rave", "Demon's Rave"),
    "ch28B": ("Fatality Force", "Fatality Force", "Demon's Rave", "Demon's Rave"),
    "ch29A": ("Arcane Meteor Stream", "Arcane Meteor Stream", "Demon's Rave", "Demon's Rave"),
    "ch29B": ("Arcane Meteor Stream", "Arcane Meteor Stream", "Demon's Rave", "Demon's Rave"),
    "ch30A": ("Salamandel Javelin", "Salamandel Spear", "Volcane Melt Swarm", "Volcane Melt Swarm"),
    "ch30B": ("Salamandel Javelin", "Salamandel Spear", "Volcane Melt Swarm", "Volcane Melt Swarm"),
    "ch31":  ("Aether Scavenger", "Aether Scavenger", "Aether Scavenger", "Aether Scavenger"),
    "ch32A": ("Chaotic Howler", "Chaotic Howler", "Grind Voice", "Grind Voice"),
    "ch32B": ("Chaotic Howler", "Chaotic Howler", "Grind Voice", "Grind Voice"),
    "ch33":  ("Accel Sonic Slash", "Accel Sonic Slash", "Accel Sonic Slash", "Accel Sonic Slash"),
    "ch34":  ("Heaven's Note", "Aqua Salvation", "Boost Frenzy", "Bolt Stinger"),
    "ch35":  ("Finality Vortex", "Finality Vortex", "Finality Vortex", "Finality Vortex"),
    "ch36A": ("Aether Banishment", "Aether Banishment", "Deadly Assault", "Deadly Assault"),
    "ch36B": ("Aether Banishment", "Aether Banishment", "Deadly Assault", "Deadly Assault"),
    "ch50A": ("Dawn Formation", "Dawn Formation", "Twin Dragon Fang Flash", "Twin Dragon Fang Flash"),
    "ch50B": ("Dawn Formation", "Dawn Formation", "Twin Dragon Fang Flash", "Twin Dragon Fang Flash"),
    "ch51A": ("Starlight Heal", "None", "Royal Execution", "Feline Stampede"),
    "ch51B": ("Starlight Heal", "None", "Royal Execution", "Feline Stampede"),
    "ch52":  ("Feline Stampede", "Feline Stampede", "Feline Stampede", "Feline Stampede"),
    "ch53":  ("Necro Synthesizer", "None", "Bloody Lick Touch", "Symphonic Haken"),
    "ch54":  ("Symphonic Haken", "Symphonic Haken", "Symphonic Haken", "Symphonic Haken"),
    "ch55A": ("Perfect Harmony", "Split Mirage", "Desiccation Menace", "Gravity Press"),
    "ch55B": ("Perfect Harmony", "Split Mirage", "Desiccation Menace", "Gravity Press"),
    "ch56":  ("Mystia Paradise Lost", "Pain Art Inferno", "Aurora Screamer", "Crossing Cosmos"),
    "ch57A": ("Doomsday", "World End Parade", "Supreme Devour", "Omega Desire"),
    "ch57B": ("Doomsday", "World End Parade", "Supreme Devour", "Omega Desire"),
    "ch60A": ("Nyan-Nyan Beam-kun", "Punishment Slime-kun", "demon's raVE", "Piyo-Piyo Stun-kun LV?"),
    "ch60B": ("Nyan-Nyan Beam-kun", "Punishment Slime-kun", "demon's raVE", "Piyo-Piyo Stun-kun LV?"),
}

TROPHIES: dict[str, str] = {
    "trophy_c19c": "Reformed Everyone Award",
    "trophy_c20c": "Sweets Club Honorary Award",
    "trophy_c21c": "Total Tontoro Annihilation Award",
    "trophy_c22c": "Misa's Complete Defeat Award",
    "trophy_c23c": "Too Many Japanese Sweets Award",
    "trophy_c24c": "Instant Energy Refill Award",
    "trophy_c25c": "Demon World Mail-Order Gold Member Award",
    "trophy_c26c": "Nothing Left to Teach Award",
    "trophy_c27c": "Crushed a Mighty Foe Award",
    "trophy_c28c": "G-Rank Award",
    "trophy_c29c": "Perfectly In Sync Award",
    "trophy_c30c": "True Demon Lord Award",
}


def _sample_row_color(arr: np.ndarray, ry: int, ix1: int, w: int) -> tuple[int, int, int, int]:
    """Sample dominant text fill/outline color for a single EX row (preserving green/orange/red/gray per row!)."""
    sub = arr[ry + 4 : ry + 30, ix1 + 3 : w]
    rgb = sub[:, :, :3].astype(int)
    sat = rgb.max(axis=2) - rgb.min(axis=2)
    op_colored = (sub[:, :, 3] > 180) & (sat > 45)
    op_gray = (sub[:, :, 3] > 180) & (rgb.max(axis=2) < 175)
    if op_colored.any():
        col = np.median(rgb[op_colored], axis=0).astype(int)
        return (int(col[0]), int(col[1]), int(col[2]), 255)
    if op_gray.any():
        col = np.median(rgb[op_gray], axis=0).astype(int)
        return (int(col[0]), int(col[1]), int(col[2]), 255)
    return (110, 110, 110, 255)


def loc_exnames() -> int:
    cnt = 0
    for code, row_titles in EX_NAMES.items():
        fn = f"btl_exname_{code}.EPA.png"
        im = Image.open(ORIG_DIR / fn).convert("RGBA")
        arr = np.array(im, dtype=np.uint8)
        h, w = arr.shape[:2]  # 136 x 324

        # Four stacked rows of 34px each. Icons sit near x=90, 61, 32, 3 (width ~27px).
        row_starts = [0, 34, 68, 102]
        icon_x_ends = [119, 90, 61, 32]

        for ry, ix1, title in zip(row_starts, icon_x_ends, row_titles):
            fill_c = _sample_row_color(arr, ry, ix1, w)
            clear_box(im, (ix1, ry, w, ry + 34))
            draw_text_in_box(
                im, (ix1 + 3, ry + 2, w - 4, ry + 32), title,
                start_size=22, min_size=11, fill=(255, 255, 255, 255),
                stroke_fill=fill_c, stroke_width=2.1,
                font_path=ITALIC_FONT, align="left", pad_x=2,
            )

        im.save(EN_DIR / fn)
        cnt += 1
    return cnt


def loc_trophies() -> int:
    MAGENTA = (235, 0, 130, 255)
    WHITE = (255, 255, 255, 255)
    cnt = 0
    for stem, title in TROPHIES.items():
        fn = f"{stem}.EPA.png"
        im = Image.open(ORIG_DIR / fn).convert("RGBA")
        w, h = im.size
        # Keep the crisp pink ★ stars on far left (x=0..44) and far right (x=w-44..w), replace middle text!
        clear_box(im, (44, 0, w - 44, h))
        draw_text_in_box(
            im, (46, 4, w - 46, h - 4), title,
            start_size=40, min_size=18, fill=MAGENTA,
            stroke_fill=WHITE, stroke_width=2.0,
            font_path=CONDENSED, pad_x=4,
        )
        im.save(EN_DIR / fn)
        cnt += 1
    return cnt


def main() -> int:
    EN_DIR.mkdir(parents=True, exist_ok=True)
    n1 = loc_exnames()
    n2 = loc_trophies()
    print(f"Localized {n1} EX name sheets and {n2} trophy title sheets.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
