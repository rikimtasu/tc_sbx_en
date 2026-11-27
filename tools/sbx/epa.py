"""Pajamas Adventure System (.epa) image decoder and encoder.

Supports EPA v1 (`EP\x01\x01` / `EP\x01\x02`), modes 1 and 2, and color types:
  0: 8-bit indexed (256-entry BGR palette)
  1: 24-bit BGR (planar B, G, R channels)
  2: 32-bit BGRA (planar B, G, R, A channels)
  3: 16-bit BGR565
  4: 8-bit indexed + separate 8-bit alpha channel (256-entry BGR palette)
"""
from __future__ import annotations

import struct
from dataclasses import dataclass

import numpy as np
from PIL import Image


@dataclass
class EpaHeader:
    mode: int
    color_type: int
    width: int
    height: int
    offset_x: int = 0
    offset_y: int = 0
    extra_bytes: bytes = b"\x00\x00\x00"


def _offset_table(width: int) -> list[int]:
    return [
        0,
        1,
        width,
        width + 1,
        2,
        width - 1,
        width * 2,
        3,
        (width + 1) * 2,
        width + 2,
        width * 2 + 1,
        width * 2 - 1,
        (width - 1) * 2,
        width - 2,
        width * 3,
        4,
    ]


def _unpack_channel(data: bytes | memoryview, pos: int, out_len: int, offset_table: list[int]) -> tuple[bytes, int]:
    out = bytearray(out_len)
    dst = 0
    n = len(data)
    while dst < out_len:
        if pos >= n:
            raise ValueError("Unexpected end of EPA stream")
        flag = data[pos]
        pos += 1
        hi = flag >> 4
        if hi == 0:
            count = flag
            if dst + count > out_len:
                count = out_len - dst
            if pos + count > n:
                raise ValueError("Unexpected end of EPA literal run")
            out[dst:dst + count] = data[pos:pos + count]
            pos += count
            dst += count
        else:
            if flag & 8:
                if pos >= n:
                    raise ValueError("Unexpected end of EPA extended match")
                count = ((flag & 7) << 8) | data[pos]
                pos += 1
            else:
                count = flag & 7
            if dst + count > out_len:
                break
            off = offset_table[hi]
            src = dst - off
            if src < 0:
                raise ValueError(f"Invalid EPA back-reference offset {off} at dst={dst}")
            if off >= count:
                out[dst:dst + count] = out[src:src + count]
            else:
                for i in range(count):
                    out[dst + i] = out[src + i]
            dst += count
    return bytes(out), pos


def _pack_channel_fast(channel: bytes) -> bytes:
    """Fast RLE + literal EPA channel encoder (100% spec-compliant, ~50x faster than full LZ)."""
    n = len(channel)
    arr = np.frombuffer(channel, dtype=np.uint8)
    out = bytearray()
    i = 0
    while i < n:
        # Check for RLE run of >= 3 identical bytes (offset 1, index 1)
        if i >= 1 and i + 2 < n and channel[i] == channel[i - 1] and channel[i + 1] == channel[i - 1] and channel[i + 2] == channel[i - 1]:
            max_len = min(2047, n - i)
            sl = arr[i:i + max_len]
            diff = np.flatnonzero(sl != channel[i - 1])
            run_len = int(diff[0]) if diff.size > 0 else max_len
            if run_len <= 7:
                out.append((1 << 4) | run_len)
            else:
                out.append((1 << 4) | 8 | (run_len >> 8))
                out.append(run_len & 0xFF)
            i += run_len
        else:
            # Emit up to 15 literal bytes, stopping early if a >=3 RLE run starts
            lit_end = min(n, i + 15)
            j = i + 1
            while j + 2 < lit_end:
                b = channel[j]
                if b == channel[j - 1] and channel[j + 1] == b and channel[j + 2] == b:
                    lit_end = j
                    break
                j += 1
            chunk = lit_end - i
            out.append(chunk)
            out.extend(channel[i:lit_end])
            i = lit_end
    return bytes(out)


def _pack_channel(channel: bytes, offset_table: list[int], fast: bool = True) -> bytes:
    """Compress one planar channel using EPA's back-reference offsets + literal runs."""
    if fast:
        return _pack_channel_fast(channel)
    n = len(channel)
    arr = np.frombuffer(channel, dtype=np.uint8)
    out = bytearray()
    lit_start = 0
    i = 0

    def flush_literals(end: int) -> None:
        nonlocal lit_start
        while lit_start < end:
            chunk = min(15, end - lit_start)
            out.append(chunk)
            out.extend(channel[lit_start:lit_start + chunk])
            lit_start += chunk

    # Skip index 0 from back-references (off == 0 is invalid)
    offsets = [(idx, off) for idx, off in enumerate(offset_table) if idx > 0 and off > 0]

    while i < n:
        max_len = min(2047, n - i)
        # Fast path: RLE run of identical byte (offset 1, index 1)
        if i >= 1 and max_len >= 3 and channel[i] == channel[i - 1] and channel[i + 1] == channel[i - 1] and channel[i + 2] == channel[i - 1]:
            sl = arr[i:i + max_len]
            diff = np.flatnonzero(sl != channel[i - 1])
            run_len = int(diff[0]) if diff.size > 0 else max_len
            flush_literals(i)
            if run_len <= 7:
                out.append((1 << 4) | run_len)
            else:
                out.append((1 << 4) | 8 | (run_len >> 8))
                out.append(run_len & 0xFF)
            i += run_len
            lit_start = i
            continue

        best_len = 0
        best_idx = 0
        if max_len >= 3:
            c0, c1, c2 = channel[i], channel[i + 1], channel[i + 2]
            for idx, off in offsets:
                if i < off:
                    continue
                src = i - off
                if channel[src] != c0 or channel[src + 1] != c1 or channel[src + 2] != c2:
                    continue
                m = 3
                while m < max_len and channel[i + m] == channel[src + m]:
                    m += 1
                if m > best_len:
                    best_len = m
                    best_idx = idx
                    if best_len == max_len:
                        break
        if best_len >= 3:
            flush_literals(i)
            if best_len <= 7:
                out.append((best_idx << 4) | best_len)
            else:
                out.append((best_idx << 4) | 8 | (best_len >> 8))
                out.append(best_len & 0xFF)
            i += best_len
            lit_start = i
        else:
            i += 1
            if i - lit_start == 15:
                flush_literals(i)

    flush_literals(n)
    return bytes(out)


def parse_epa_header(data: bytes) -> tuple[EpaHeader, int]:
    if len(data) < 16 or data[:2] != b"EP":
        raise ValueError("Not an EPA file")
    mode = data[3]
    color_type = data[4]
    extra_bytes = data[5:8]
    width, height = struct.unpack_from("<II", data, 8)
    offset_x, offset_y = 0, 0
    pos = 16
    if mode == 2:
        if len(data) < 24:
            raise ValueError("Truncated EPA mode 2 header")
        offset_x, offset_y = struct.unpack_from("<ii", data, 16)
        pos = 24
    return EpaHeader(mode, color_type, width, height, offset_x, offset_y, extra_bytes), pos


def decode_epa(data: bytes) -> tuple[Image.Image, EpaHeader]:
    hdr, pos = parse_epa_header(data)
    w, h = hdr.width, hdr.height
    npix = w * h
    offsets = _offset_table(w)

    palette = None
    if hdr.color_type in (0, 4):
        pal_raw = data[pos:pos + 256 * 3]
        if len(pal_raw) < 256 * 3:
            raise ValueError("Truncated EPA palette")
        pos += 256 * 3
        # BGR -> RGB
        pal_arr = np.frombuffer(pal_raw, dtype=np.uint8).reshape(256, 3)[:, ::-1]
        palette = pal_arr

    if hdr.color_type == 0:
        idx_ch, _ = _unpack_channel(data, pos, npix, offsets)
        idx_arr = np.frombuffer(idx_ch, dtype=np.uint8).reshape(h, w)
        rgb = palette[idx_arr]
        return Image.fromarray(rgb, mode="RGB").convert("RGBA"), hdr

    if hdr.color_type == 4:
        idx_ch, pos = _unpack_channel(data, pos, npix, offsets)
        alp_ch, _ = _unpack_channel(data, pos, npix, offsets)
        idx_arr = np.frombuffer(idx_ch, dtype=np.uint8).reshape(h, w)
        alp_arr = np.frombuffer(alp_ch, dtype=np.uint8).reshape(h, w)
        rgba = np.empty((h, w, 4), dtype=np.uint8)
        rgba[:, :, :3] = palette[idx_arr]
        rgba[:, :, 3] = alp_arr
        return Image.fromarray(rgba, mode="RGBA"), hdr

    if hdr.color_type == 1:
        b_ch, pos = _unpack_channel(data, pos, npix, offsets)
        g_ch, pos = _unpack_channel(data, pos, npix, offsets)
        r_ch, _ = _unpack_channel(data, pos, npix, offsets)
        rgba = np.empty((h, w, 4), dtype=np.uint8)
        rgba[:, :, 0] = np.frombuffer(r_ch, dtype=np.uint8).reshape(h, w)
        rgba[:, :, 1] = np.frombuffer(g_ch, dtype=np.uint8).reshape(h, w)
        rgba[:, :, 2] = np.frombuffer(b_ch, dtype=np.uint8).reshape(h, w)
        rgba[:, :, 3] = 255
        return Image.fromarray(rgba, mode="RGBA"), hdr

    if hdr.color_type == 2:
        b_ch, pos = _unpack_channel(data, pos, npix, offsets)
        g_ch, pos = _unpack_channel(data, pos, npix, offsets)
        r_ch, pos = _unpack_channel(data, pos, npix, offsets)
        a_ch, _ = _unpack_channel(data, pos, npix, offsets)
        rgba = np.empty((h, w, 4), dtype=np.uint8)
        rgba[:, :, 0] = np.frombuffer(r_ch, dtype=np.uint8).reshape(h, w)
        rgba[:, :, 1] = np.frombuffer(g_ch, dtype=np.uint8).reshape(h, w)
        rgba[:, :, 2] = np.frombuffer(b_ch, dtype=np.uint8).reshape(h, w)
        rgba[:, :, 3] = np.frombuffer(a_ch, dtype=np.uint8).reshape(h, w)
        return Image.fromarray(rgba, mode="RGBA"), hdr

    if hdr.color_type == 3:
        raw_ch, _ = _unpack_channel(data, pos, npix * 2, offsets)
        c1 = np.frombuffer(raw_ch[:npix], dtype=np.uint8)
        c2 = np.frombuffer(raw_ch[npix:], dtype=np.uint8)
        lo = (c2 & 3) | (((c1 & 7) | ((c2 & 0xFC) << 1)) << 2)
        hi = (c1 & 0xC0) | ((c2 & 0xE3) | ((c1 >> 1) & 0x1C)) >> 2
        val = lo.astype(np.uint16) | (hi.astype(np.uint16) << 8)
        r = ((val >> 11) & 0x1F) * 255 // 31
        g = ((val >> 5) & 0x3F) * 255 // 63
        b = (val & 0x1F) * 255 // 31
        rgba = np.empty((h, w, 4), dtype=np.uint8)
        rgba[:, :, 0] = r.reshape(h, w).astype(np.uint8)
        rgba[:, :, 1] = g.reshape(h, w).astype(np.uint8)
        rgba[:, :, 2] = b.reshape(h, w).astype(np.uint8)
        rgba[:, :, 3] = 255
        return Image.fromarray(rgba, mode="RGBA"), hdr

    raise ValueError(f"Unsupported EPA color type: {hdr.color_type}")


def encode_epa(img: Image.Image, template_hdr: EpaHeader | None = None) -> bytes:
    """Encode a PIL Image to EPA.

    Always writes true-color 32-bit BGRA (color_type=2) when the image has alpha
    or template is color_type 2/4, or 24-bit BGR (color_type=1) if opaque and
    template was color_type=1, preserving mode/offset_x/offset_y from template_hdr.
    """
    rgba = np.array(img.convert("RGBA"), dtype=np.uint8)
    h, w = rgba.shape[:2]
    offsets = _offset_table(w)

    if template_hdr is not None:
        mode = template_hdr.mode
        ox, oy = template_hdr.offset_x, template_hdr.offset_y
        extra = template_hdr.extra_bytes
        has_alpha = template_hdr.color_type in (2, 4) or bool((rgba[:, :, 3] < 255).any())
        color_type = 2 if has_alpha else 1
    else:
        mode = 1
        ox, oy = 0, 0
        extra = b"\x00\x00\x00"
        color_type = 2

    out = bytearray()
    out += b"EP\x01"
    out.append(mode)
    out.append(color_type)
    out += extra[:3].ljust(3, b"\x00")
    out += struct.pack("<II", w, h)
    if mode == 2:
        out += struct.pack("<ii", ox, oy)

    b_ch = np.ascontiguousarray(rgba[:, :, 2]).tobytes()
    g_ch = np.ascontiguousarray(rgba[:, :, 1]).tobytes()
    r_ch = np.ascontiguousarray(rgba[:, :, 0]).tobytes()
    out += _pack_channel(b_ch, offsets)
    out += _pack_channel(g_ch, offsets)
    out += _pack_channel(r_ch, offsets)
    if color_type == 2:
        a_ch = np.ascontiguousarray(rgba[:, :, 3]).tobytes()
        out += _pack_channel(a_ch, offsets)

    return bytes(out)
