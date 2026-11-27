"""Decrypt, unlock everything in, and re-encrypt SBXtream syssave.dat + cdata000.dat."""
from __future__ import annotations

import argparse
import shutil
import struct
from pathlib import Path

DEFAULT_GAME = Path(r"d:\Video_Game\Visual Novel\Lillian\PSS\SBXtream")
DEFAULT_BACKUP = Path(__file__).resolve().parents[2] / "work" / "save_backup"

# Character / event clear SYS indices referenced by scenario.dat (#13543..#13728)
CHARA_CLEAR_SYS = [
    406, 407, 408, 411, 416, 417, 418, 421, 422, 423, 426, 427,
    431, 432, 436, 437, 441, 446, 451, 452, 456, 471, 476, 477,
]


def load_tables(exe_path: Path) -> tuple[bytes, bytes]:
    exe = exe_path.read_bytes()
    # .data VA 0x594000 -> file offset 0x194000; T1 @ 0x595040, T2 @ 0x5950c0
    t1 = exe[0x195040 : 0x195040 + 288]
    t2 = exe[0x1950c0 : 0x1950c0 + 288]
    return t1, t2


def decode_syssave(raw: bytes, t1: bytes, t2: bytes) -> tuple[int, bytearray]:
    if len(raw) % 0x111 != 1:
        raise ValueError(f"Invalid syssave.dat length: {len(raw)}")
    seed_key = (raw[0] + 0x6D) & 0xFF
    key = seed_key
    out = bytearray()
    pos = 1
    while pos < len(raw):
        block_sum = 0
        for row in range(16):
            k = key
            row_sum = 0
            for col in range(16):
                p = (raw[pos] - t1[k + col] - t2[k + row]) & 0xFF
                out.append(p)
                row_sum = (row_sum + p) & 0xFF
                pos += 1
            chk = (t1[k + row] + row_sum) & 0xFF
            if raw[pos] != chk:
                raise ValueError(f"Row checksum mismatch at byte {pos}: {raw[pos]:#x} != {chk:#x}")
            pos += 1
            block_sum = (block_sum + row_sum) & 0xFF
            key = (key + row_sum) & 0xFF
        if raw[pos] != block_sum:
            raise ValueError(f"Block checksum mismatch at byte {pos}: {raw[pos]:#x} != {block_sum:#x}")
        pos += 1
    return seed_key, out


def encode_syssave(plain: bytes, seed_key: int, t1: bytes, t2: bytes) -> bytes:
    pad_len = (len(plain) + 0xFF) & ~0xFF
    buf = bytearray(plain) + bytearray(pad_len - len(plain))
    out = bytearray([(seed_key - 0x6D) & 0xFF])
    key = seed_key & 0xFF
    for off in range(0, pad_len, 256):
        block_sum = 0
        for row in range(16):
            k = key
            row_sum = 0
            for col in range(16):
                p = buf[off + row * 16 + col]
                out.append((p + t1[k + col] + t2[k + row]) & 0xFF)
                row_sum = (row_sum + p) & 0xFF
            out.append((t1[k + row] + row_sum) & 0xFF)
            block_sum = (block_sum + row_sum) & 0xFF
            key = (key + row_sum) & 0xFF
        out.append(block_sum)
    return bytes(out)


def unlock_all(game_dir: Path, backup_dir: Path) -> None:
    save_dir = game_dir / "save"
    exe_path = game_dir / "SBXtream.exe"
    sys_path = save_dir / "syssave.dat"
    cd_path = save_dir / "cdata000.dat"

    if not sys_path.is_file():
        raise FileNotFoundError(f"Missing {sys_path}")

    # Preserve untouched backup on first run
    backup_dir.mkdir(parents=True, exist_ok=True)
    for f in (sys_path, cd_path):
        if f.is_file() and not (backup_dir / f.name).is_file():
            shutil.copy2(f, backup_dir / f.name)

    t1, t2 = load_tables(exe_path)
    raw = sys_path.read_bytes()
    seed, plain = decode_syssave(raw, t1, t2)
    if bytes(plain[:16]) != b"PJSYSDAT_Rev1.00":
        raise ValueError(f"Unexpected syssave magic: {plain[:16]!r}")

    s1, s2, s3, _s4 = struct.unpack_from("<4I", plain, 16)
    o1 = 32
    o2 = o1 + s1
    o3 = o2 + s2
    o4 = o3 + s3

    def set_sys(idx: int, val: int) -> None:
        struct.pack_into("<I", plain, o1 + idx * 4, val)

    def get_sys(idx: int) -> int:
        return struct.unpack_from("<I", plain, o1 + idx * 4)[0]

    # 1. Unlock BRAVE MODE, all playable characters, stages, tutorials, modes
    set_sys(1, 1)
    set_sys(11, max(get_sys(11), 25))
    set_sys(344, 1)  # BRAVE MODE unlocked on main menu + Free Battle full 40-char roster
    for idx in (308, 311, 312, 313):
        set_sys(idx, 1)
    for idx in range(100, 106):
        set_sys(idx, 1)
    for idx in range(111, 117):
        set_sys(idx, 1)
    for idx in range(120, 137):
        set_sys(idx, 1)
    for idx in range(201, 255):
        set_sys(idx, 1)
    for idx in CHARA_CLEAR_SYS:
        set_sys(idx, 1)

    # 2. Unlock all 30 Trophies (SYS[501..530] = 2: earned & acknowledged)
    for idx in range(501, 531):
        set_sys(idx, 2)

    # 3. Mark all read-text flags (S2) and all CG/gallery/graphic flags (S3) unlocked
    plain[o2 : o2 + s2] = b"\xff" * s2
    plain[o3 : o3 + s3] = b"\xff" * s3

    # 4. Unlock native engine achievement block 0x7f7c98 (offset o4 + 0xC0 + 0xB6D0 = 0xD9B0)
    ach_off = o4 + 0xC0 + 0xB6D0
    plain[ach_off + 0x00] = 1  # all 34 chars used flag (0x7f7c98)
    struct.pack_into("<I", plain, ach_off + 0x04, 34)  # distinct char count (0x7f7c9c)
    for ch in range(35):
        cur = struct.unpack_from("<I", plain, ach_off + 0x08 + ch * 4)[0]
        struct.pack_into("<I", plain, ach_off + 0x08 + ch * 4, max(cur, 1))
    for fl in range(5):
        plain[ach_off + 0x94 + fl] = 1  # 0x7f7d2c..0x7f7d30 native battle achievements

    # Re-encode and verify round-trip decode!
    encoded = encode_syssave(plain, seed, t1, t2)
    chk_seed, chk_plain = decode_syssave(encoded, t1, t2)
    assert chk_seed == seed and chk_plain == plain, "syssave.dat round-trip verification failed!"
    sys_path.write_bytes(encoded)
    print(f"Unlocked {sys_path} ({len(encoded):,} bytes, round-trip verified OK)")

    # 5. KuruKuru Card data (cdata000.dat): set max Card Rank (12) while keeping player name/comment intact
    if cd_path.is_file():
        cd = bytearray(cd_path.read_bytes())
        if len(cd) >= 0x184:
            cur_rank = struct.unpack_from("<I", cd, 0x180)[0]
            struct.pack_into("<I", cd, 0x180, max(cur_rank, 12))
            cd_path.write_bytes(bytes(cd))
            print(f"Unlocked KuruKuru Card Rank {cur_rank} -> 12 in {cd_path} ({len(cd):,} bytes)")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--game", default=str(DEFAULT_GAME))
    ap.add_argument("--backup", default=str(DEFAULT_BACKUP))
    ap.add_argument("--restore", action="store_true", help="Restore original save files from backup")
    args = ap.parse_args()

    game_dir = Path(args.game)
    backup_dir = Path(args.backup)
    if args.restore:
        for fn in ("syssave.dat", "cdata000.dat"):
            src = backup_dir / fn
            if src.is_file():
                shutil.copy2(src, game_dir / "save" / fn)
                print(f"Restored {fn} -> {game_dir / 'save' / fn}")
        return 0

    unlock_all(game_dir, backup_dir)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
