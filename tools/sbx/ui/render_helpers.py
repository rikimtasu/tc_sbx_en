"""Shared high-DPI (4x supersampled) PIL rendering helpers for Remaster UI & CG localization."""
from __future__ import annotations

from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFont

_WIN_UI_FONT = Path(r"C:\Windows\Fonts\segoeuib.ttf")
_FALLBACK_FONT = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\BarlowSemiCondensed\BarlowSemiCondensed-Medium.ttf")
DEFAULT_FONT = _WIN_UI_FONT if _WIN_UI_FONT.is_file() else _FALLBACK_FONT


def load_font(size: int, font_path: Path = DEFAULT_FONT) -> ImageFont.FreeTypeFont:
    return ImageFont.truetype(str(font_path), max(1, int(size)))


def fit_font(
    draw: ImageDraw.ImageDraw,
    text: str,
    max_w: int,
    start_size: int,
    min_size: int = 8,
    font_path: Path = DEFAULT_FONT,
) -> ImageFont.FreeTypeFont:
    """Find the largest font size <= start_size that fits within max_w."""
    for sz in range(start_size, min_size - 1, -1):
        font = load_font(sz, font_path)
        bbox = draw.textbbox((0, 0), text, font=font)
        if (bbox[2] - bbox[0]) <= max_w:
            return font
    return load_font(min_size, font_path)


def clear_box(img: Image.Image, box: tuple[int, int, int, int], fill: tuple[int, int, int, int] = (0, 0, 0, 0)) -> None:
    """Clear a rectangular region (x0, y0, x1, y1) to transparent or solid fill."""
    x0, y0, x1, y1 = box
    patch = Image.new("RGBA", (max(0, x1 - x0), max(0, y1 - y0)), fill)
    if patch.width > 0 and patch.height > 0:
        img.paste(patch, (x0, y0))


def draw_outlined_text(
    img: Image.Image,
    xy: tuple[int, int],
    text: str,
    font: ImageFont.FreeTypeFont,
    fill: tuple[int, int, int, int] = (255, 255, 255, 255),
    stroke_fill: tuple[int, int, int, int] = (24, 120, 232, 255),
    stroke_width: float = 1.5,
    anchor: str = "lt",
    supersample: int = 4,
) -> None:
    """Draw crisp, uniform 4x-supersampled outlined text onto an RGBA image."""
    if not text:
        return
    font_path = getattr(font, "path", str(DEFAULT_FONT))
    base_size = getattr(font, "size", 12)
    ss = max(1, int(supersample))
    hi_font = ImageFont.truetype(str(font_path), max(1, int(round(base_size * ss))))
    hi_sw = max(0, int(round(stroke_width * ss)))

    dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    bx0, by0, bx1, by1 = dummy.textbbox((0, 0), text, font=hi_font, stroke_width=hi_sw, anchor=anchor)
    pad = hi_sw + ss * 2
    ox = (int(bx0 - pad) // ss) * ss
    oy = (int(by0 - pad) // ss) * ss
    w_hi = max(ss, ((int(bx1 + pad - ox) + ss - 1) // ss) * ss)
    h_hi = max(ss, ((int(by1 + pad - oy) + ss - 1) // ss) * ss)

    hi_canvas = Image.new("RGBA", (w_hi, h_hi), (0, 0, 0, 0))
    hi_draw = ImageDraw.Draw(hi_canvas)
    hi_draw.text(
        (-ox, -oy),
        text,
        font=hi_font,
        fill=fill,
        stroke_width=hi_sw,
        stroke_fill=stroke_fill if hi_sw > 0 else None,
        anchor=anchor,
    )
    lo_patch = hi_canvas.resize((w_hi // ss, h_hi // ss), Image.Resampling.LANCZOS) if ss > 1 else hi_canvas
    dst_x = xy[0] + (ox // ss)
    dst_y = xy[1] + (oy // ss)
    img.alpha_composite(lo_patch, (dst_x, dst_y))


def draw_gradient_outlined_text(
    img: Image.Image,
    xy: tuple[int, int],
    text: str,
    font: ImageFont.FreeTypeFont,
    top_color: tuple[int, int, int],
    bot_color: tuple[int, int, int],
    stroke_fill: tuple[int, int, int, int] = (24, 120, 232, 255),
    stroke_width: float = 1.75,
    anchor: str = "lm",
    supersample: int = 4,
) -> None:
    """Draw 4x-supersampled text with a smooth vertical RGB gradient fill and solid outline."""
    if not text:
        return
    font_path = getattr(font, "path", str(DEFAULT_FONT))
    base_size = getattr(font, "size", 12)
    ss = max(1, int(supersample))
    hi_font = ImageFont.truetype(str(font_path), max(1, int(round(base_size * ss))))
    hi_sw = max(0, int(round(stroke_width * ss)))

    dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    bx0, by0, bx1, by1 = dummy.textbbox((0, 0), text, font=hi_font, stroke_width=hi_sw, anchor=anchor)
    pad = hi_sw + ss * 2
    ox = (int(bx0 - pad) // ss) * ss
    oy = (int(by0 - pad) // ss) * ss
    w_hi = max(ss, ((int(bx1 + pad - ox) + ss - 1) // ss) * ss)
    h_hi = max(ss, ((int(by1 + pad - oy) + ss - 1) // ss) * ss)

    hi_canvas = Image.new("RGBA", (w_hi, h_hi), (0, 0, 0, 0))
    hi_draw = ImageDraw.Draw(hi_canvas)
    if hi_sw > 0:
        hi_draw.text(
            (-ox, -oy),
            text,
            font=hi_font,
            fill=stroke_fill,
            stroke_width=hi_sw,
            stroke_fill=stroke_fill,
            anchor=anchor,
        )

    fill_mask = Image.new("RGBA", (w_hi, h_hi), (0, 0, 0, 0))
    ImageDraw.Draw(fill_mask).text((-ox, -oy), text, font=hi_font, fill=(255, 255, 255, 255), anchor=anchor)
    arr = np.array(fill_mask)
    alpha = arr[:, :, 3]
    ys = np.where(alpha > 0)[0]
    if ys.size > 0:
        y0, y1 = int(ys.min()), int(ys.max())
        span = max(1, y1 - y0)
        grad = np.zeros_like(arr)
        for y in range(y0, y1 + 1):
            t = (y - y0) / span
            grad[y, :, 0] = int(top_color[0] * (1 - t) + bot_color[0] * t)
            grad[y, :, 1] = int(top_color[1] * (1 - t) + bot_color[1] * t)
            grad[y, :, 2] = int(top_color[2] * (1 - t) + bot_color[2] * t)
        grad[:, :, 3] = alpha
        hi_canvas.alpha_composite(Image.fromarray(grad, mode="RGBA"))

    lo_patch = hi_canvas.resize((w_hi // ss, h_hi // ss), Image.Resampling.LANCZOS) if ss > 1 else hi_canvas
    dst_x = xy[0] + (ox // ss)
    dst_y = xy[1] + (oy // ss)
    img.alpha_composite(lo_patch, (dst_x, dst_y))


def draw_text_in_box(
    img: Image.Image,
    box: tuple[int, int, int, int],
    text: str,
    start_size: int = 22,
    min_size: int = 9,
    fill: tuple[int, int, int, int] = (255, 255, 255, 255),
    stroke_fill: tuple[int, int, int, int] | None = (24, 120, 232, 255),
    stroke_width: float = 1.5,
    font_path: Path = DEFAULT_FONT,
    align: str = "center",
    pad_x: int = 4,
    supersample: int = 4,
) -> None:
    """Clear nothing, just fit and draw 4x-supersampled text inside (x0, y0, x1, y1)."""
    x0, y0, x1, y1 = box
    max_w = max(4, (x1 - x0) - pad_x * 2 - int(round(stroke_width * 2)))
    max_h = max(4, (y1 - y0) - 2)
    dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
    font = fit_font(dummy, text, max_w, min(start_size, max_h), min_size=min_size, font_path=font_path)
    cy = (y0 + y1) // 2
    if align == "left":
        xy = (x0 + pad_x, cy)
        anchor = "lm"
    elif align == "right":
        xy = (x1 - pad_x, cy)
        anchor = "rm"
    else:
        xy = ((x0 + x1) // 2, cy)
        anchor = "mm"
    draw_outlined_text(
        img,
        xy,
        text,
        font=font,
        fill=fill,
        stroke_fill=stroke_fill if stroke_fill is not None else (0, 0, 0, 0),
        stroke_width=stroke_width if stroke_fill is not None else 0.0,
        anchor=anchor,
        supersample=supersample,
    )
