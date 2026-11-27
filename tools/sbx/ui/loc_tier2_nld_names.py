"""Localize all 54 Tier 2 Battle Loading Name & EX Move sheets (btl_nld_*_name.EPA)."""
from __future__ import annotations

import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "sbx" / "ui"))
from render_helpers import DEFAULT_FONT, clear_box, draw_outlined_text, fit_font  # noqa: E402

ORIG_DIR = ROOT / "work" / "ui_orig"
EN_DIR = ROOT / "work" / "ui_en"

CONDENSED = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\BarlowSemiCondensed\BarlowSemiCondensed-Bold.ttf")
if not CONDENSED.is_file():
    CONDENSED = DEFAULT_FONT

# stem (without btl_nld_ and _name) -> (Display Name, list of (category_str, ex_name) or None for "None")
NLD_DATA: dict[str, tuple[str, list[tuple[str, str]] | None]] = {
    "ard":  ("Arden", [
        ("Power AoE  *EX 200%+", "Chaotic Howler"),
        ("Attack", "Grind Voice"),
    ]),
    "aze":  ("Azel", [
        ("Barrier Support  *EX 200%+", "Miraculous Protection: Barrier of Light"),
        ("Support Attack", "Hour of Final Judgment: Sanction of Light"),
    ]),
    "byl1": ("Bylous", [
        ("Stun Attack", "Finality Vortex"),
    ]),
    "byl2": ("Bylous", [
        ("Finishing Move  *EX 300% Only", "Aether Banishment"),
        ("Attack", "Deadly Assault"),
    ]),
    "che":  ("Chelsea Arcot", [
        ("Guard & Heal", "Shining Ruler"),
        ("Attack", "Divine Slash"),
    ]),
    "fen":  ("Feena Fam Earthlight", [
        ("EX Support", "Lost Technology: IF"),
        ("Multi-Hit", "Earthlight Limit Break"),
    ]),
    "hii":  ("Hamu Chairman", [
        ("Combo Attack", "Symphonic Haken"),
    ]),
    "iin":  ("Chairman", [
        ("Random EX", "Necro Synthesizer"),
        ("Drain Attack", "Bloody Lick Touch"),
        ("Combo Attack", "Symphonic Haken"),
    ]),
    "ill":  ("Illear", [
        ("Power Attack  *EX 300%", "Doomsday"),
        ("Force Random", "World End Parade"),
        ("Multi-Drain", "Supreme Devour"),
        ("AoE Attack", "Omega Desire"),
    ]),
    "kay":  ("Kayoko Kanou", [
        ("Combo Attack", "Don't Forget That Girl!?"),
        ("All-Foe Attack", "Special Move!! Clear and Serene Mind"),
    ]),
    "kur":  ("Kururu", [
        ("Heal", "Starlight Heal"),
        ("Power Attack  *EX 200%+", "Royal Execution"),
        ("Combo Attack", "Feline Stampede"),
    ]),
    "lil":  ("Lilian", [
        ("Icon Shuffle", "Perfect Harmony"),
        ("Icon Add  *EX 200%+", "Split Mirage"),
        ("Drain Attack", "Desiccation Menace"),
        ("Speed Down", "Gravity Press"),
    ]),
    "llt":  ("Lolotte Rosenkreuz", [
        ("Heal", "Seraphic Whisper"),
        ("Barrier Support", "Absolute Tears"),
    ]),
    "lul":  ("Lullshare", [
        ("Stat Debuff", "Mystia Paradise Lost"),
        ("Damage Over Time", "Pain Art Inferno"),
        ("Attack", "Aurora Screamer"),
        ("Counter Attack", "Crossing Cosmos"),
    ]),
    "mac":  ("Macaron", [
        ("Attack Support", "Legionic Weaver"),
        ("Attack", "Burn Comet Splash"),
    ]),
    "mas":  ("Masaki & Asna", [
        ("Time Control  *EX 200%", "Dawn Formation"),
        ("Support Attack", "Twin Dragon Fang Flash"),
    ]),
    "mel":  ("Melilot", [
        ("Wait Speed Support", "Shadow Reactor"),
        ("Heal", "Aqua Salvation"),
        ("Attack", "Boost Frenzy"),
        ("Multi-Hit", "Bolt Stinger"),
    ]),
    "mis":  ("Misa B. Cristelis", [
        ("AoE Attack", "Blastic Cyclone"),
        ("Multi-Hit", "Noblesse Laser"),
        ("Power Multi-Hit  *Cast Only", "Dimensional Wave"),
    ]),
    "mkr":  ("Mike Kururu", [
        ("Combo Attack", "Feline Stampede"),
    ]),
    "nan1": ("Nanaka Yuugiri", [
        ("Attack", "Raging Nova"),
        ("Power Attack  *Cast Only", "Volcane Melt Swarm"),
    ]),
    "nan2": ("Nanaka Yuugiri", [
        ("Power Attack  *EX 200%+", "Salamandel Javelin"),
        ("Power Attack", "Salamandel Spear"),
        ("Power Attack", "Volcane Melt Swarm"),
    ]),
    "ode":  ("Eauderourke", [
        ("Drain Attack", "Aether Scavenger"),
    ]),
    "paq":  ("Paqy Demon", None),
    "pas":  ("Pasta", [
        ("Multi-Hit", "Accel Sonic Slash"),
    ]),
    "pst":  ("Pasta", [
        ("Multi-Hit", "Accel Sonic Slash"),
    ]),
    "ria":  ("Ria Kujou", [
        ("Support Effect", "Sprite Strain"),
        ("Support Attack", "Cardinal Brightia"),
        ("Power Support  *Cast Only", "Execute Divinity"),
    ]),
    "rin":  ("New Magical Girl Rin", [
        ("Seal Attack", "Photonic Cage"),
        ("Support Attack", "Little Excalibur"),
        ("Multi-Hit", "Cutting Seven Colors"),
        ("AoE Attack", "Scarlet Dracul Anchor"),
    ]),
    "sak":  ("Unohana no Sakuya Hime", [
        ("Heal", "Local Deity's Blessing"),
        ("Stat Buff", "Leyline Activation"),
        ("Support Attack", "Divine Punishment Beam"),
        ("Stun Attack", "Ruri, Go!"),
    ]),
    "sar":  ("Sally-chan", [
        ("Random  *Attack / Heal / Self-Destruct", "Doki-Doki Demon Mail-Order"),
    ]),
    "she":  ("Shel", [
        ("Cat Demonify", "Nyan-Nyan Beam-kun"),
        ("Speed Down", "Punishment Slime-kun"),
        ("Attack", "demon's raVE"),
        ("Stun Attack", "Piyo-Piyo Stun-kun LV?"),
    ]),
    "sin1": ("Synn Sakura", [
        ("Summon Ally", "Fatality Force"),
        ("Attack", "Demon's Rave"),
    ]),
    "sin2": ("Synn Sakura", [
        ("Power Summon  *EX 200%+", "Arcane Meteor Stream"),
        ("Attack", "Demon's Rave"),
    ]),
    "sol":  ("Soltia", [
        ("Support Attack", "Heaven's Note"),
        ("Heal", "Aqua Salvation"),
        ("Attack", "Boost Frenzy"),
        ("Multi-Hit", "Bolt Stinger"),
    ]),
    "tem":  ("Temari Tokura (Temarin)", [
        ("Optical Camo", "Electrical Camouflage"),
        ("Regen Heal", "Chee-Kama Squall"),
        ("Attack", "Lovely Rabbit Dancing"),
    ]),
    "tsu":  ("Tsubame Matsunaga", [
        ("Heal", "Recovery"),
        ("Attack", "Darkness Parrish"),
        ("Power Attack", "Fire Horner"),
        ("Support Attack", "Stun Leon"),
    ]),
    "yui":  ("Yui Inaba (Frya Donuts)", [
        ("Heal & Buff", "Secret Stash of Snacks"),
        ("Attack", "Prism Frya Fire"),
    ]),
}

for code in ("nekNF", "nekNT", "nekNW", "nekPF", "nekPT", "nekPW", "nekSF", "nekST", "nekSW"):
    NLD_DATA[code] = ("Cat Demon", None)
for code in ("zakNF", "zakNT", "zakNW", "zakPF", "zakPT", "zakPW", "zakSF", "zakST", "zakSW"):
    NLD_DATA[code] = ("Demon Mob", None)


def _sample_glow_color(arr: np.ndarray, y0: int, y1: int) -> tuple[int, int, int]:
    sub = arr[y0:y1, 10:arr.shape[1] - 10]
    a = sub[:, :, 3]
    # Halo pixels have medium alpha (40..210) and strong color saturation
    rgb = sub[:, :, :3].astype(int)
    sat = rgb.max(axis=2) - rgb.min(axis=2)
    mask = (a >= 35) & (a <= 220) & (sat > 45)
    if mask.any():
        c = np.median(rgb[mask], axis=0).astype(int)
        return (int(c[0]), int(c[1]), int(c[2]))
    return (210, 40, 230)


def _draw_glow_text(
    im: Image.Image,
    box: tuple[int, int, int, int],
    text: str,
    glow_rgb: tuple[int, int, int],
    start_size: int,
    min_size: int,
    blur_r: float = 4.0,
) -> None:
    x0, y0, x1, y1 = box
    dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    fnt = fit_font(dummy, text, max(20, (x1 - x0) - 10), start_size, min_size=min_size, font_path=CONDENSED)
    cy = (y0 + y1) // 2

    # Soft outer neon glow layer
    glow_layer = Image.new("RGBA", im.size, (0, 0, 0, 0))
    draw_outlined_text(
        glow_layer, (x0 + 4, cy), text, fnt,
        fill=glow_rgb + (240,), stroke_fill=glow_rgb + (240,),
        stroke_width=3.2, anchor="lm", supersample=2,
    )
    glow_layer = glow_layer.filter(ImageFilter.GaussianBlur(blur_r))
    im.alpha_composite(glow_layer)
    # Crisp white core with thin colored outline
    draw_outlined_text(
        im, (x0 + 4, cy), text, fnt,
        fill=(255, 255, 255, 255), stroke_fill=glow_rgb + (255,),
        stroke_width=1.6, anchor="lm", supersample=4,
    )


def main() -> int:
    EN_DIR.mkdir(parents=True, exist_ok=True)
    cnt = 0
    for code, (disp_name, moves) in sorted(NLD_DATA.items()):
        fn = f"btl_nld_{code}_name.EPA.png"
        src = ORIG_DIR / fn
        if not src.is_file():
            continue
        im = Image.open(src).convert("RGBA")
        arr = np.array(im, dtype=np.uint8)
        w, h = im.size

        glow_rgb = _sample_glow_color(arr, 46, 128)

        # 1. Detect top English subtitle bottom edge so we never clip it!
        # English subtitle is always inside y=10..44; big JP name is y=48..126.
        # Find the lowest row in y=36..56 with minimal opaque pixels (gap between subtitle & JP name).
        row_cov = (arr[:, 15:min(w, 340), 3] > 180).sum(axis=1)
        gap_y = 46
        best_cov = 10**9
        for y in range(38, 54):
            if row_cov[y] < best_cov:
                best_cov = int(row_cov[y])
                gap_y = y

        # Find exact gap between big JP name (bottom ~y=115..134) and first D-pad (top ~y=130..148)
        # Look for the darkest/most-transparent row in y=115..148 across x=15..100
        dpad_cov = (arr[:, 15:100, 3] > 180).sum(axis=1)
        dpad_top = 132
        best_gap = 10**9
        for y in range(118, min(h - 20, 152)):
            if dpad_cov[y] <= best_gap:
                best_gap = int(dpad_cov[y])
                dpad_top = y
        # Advance to just above the first dark D-pad border pixel below dpad_top
        for y in range(dpad_top, min(h - 10, dpad_top + 25)):
            # D-pad has dark charcoal/black border pixels (RGB < 90, alpha > 200)
            row_px = arr[y, 20:95]
            if ((row_px[:, 3] > 200) & (row_px[:, :3].max(axis=1) < 90)).sum() >= 6:
                dpad_top = max(gap_y + 30, y - 5)
                break

        # Clear big JP name band (x=0..w, y=gap_y..dpad_top)
        clear_box(im, (0, gap_y, w, dpad_top))
        _draw_glow_text(im, (14, gap_y + 2, w - 12, dpad_top - 2), disp_name, glow_rgb, start_size=64, min_size=26, blur_r=4.5)

        # 2. Detect D-pad icon right edge (always <= 106px) and vertical centers of each D-pad icon
        # Re-read original arr for exact D-pad band locations
        dpad_rows = np.where((arr[dpad_top:, 25:95, 3] > 200).any(axis=1))[0] + dpad_top
        bands: list[list[int]] = []
        for y in dpad_rows:
            if not bands or y > bands[-1][1] + 8:
                bands.append([int(y), int(y)])
            else:
                bands[-1][1] = int(y)
        bands = [b for b in bands if b[1] - b[0] >= 45]

        # Find exact x where D-pad ends (always around x=98..108)
        tx0 = 108
        if bands:
            # Check gap column between D-pad and text in x=92..118
            b0, b1 = bands[0]
            col_cov = (arr[b0:b1, 92:120, 3] > 180).sum(axis=0)
            tx0 = 92 + int(np.argmin(col_cov)) + 2

        # Clear everything to the right of D-pads from dpad_top to bottom
        clear_box(im, (tx0, dpad_top, w, h))

        if moves is None:
            # "無し" -> "None"
            by0, by1 = bands[0] if bands else (dpad_top + 10, h - 10)
            _draw_glow_text(im, (tx0 + 2, by0 + 10, w - 12, by1 - 10), "None", glow_rgb, start_size=40, min_size=20, blur_r=3.5)
        else:
            # Match each detected D-pad band to the move list
            for idx, (cat_txt, mv_name) in enumerate(moves):
                if idx < len(bands):
                    by0, by1 = bands[idx]
                else:
                    step = (h - dpad_top) // max(1, len(moves))
                    by0 = dpad_top + idx * step
                    by1 = by0 + step
                bh = by1 - by0
                # Category line (top ~35%) + EX Attack name (bottom ~65%)
                _draw_glow_text(
                    im, (tx0 + 2, by0 + 2, w - 10, by0 + int(bh * 0.38)),
                    cat_txt, glow_rgb, start_size=20, min_size=11, blur_r=2.4,
                )
                _draw_glow_text(
                    im, (tx0 + 2, by0 + int(bh * 0.34), w - 10, by1 - 2),
                    mv_name, glow_rgb, start_size=34, min_size=16, blur_r=3.4,
                )

        im.save(EN_DIR / fn)
        cnt += 1

    print(f"Localized {cnt} battle loading nameplate sheets.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
