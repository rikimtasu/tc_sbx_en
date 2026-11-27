"""Pack translated SBXtream scripts, GAME.ini window title, and localized UI EPAs into extendSBX_EN.dat."""
from __future__ import annotations

import argparse
import json
import shutil
import struct
import sys
from collections import Counter
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from tools.sbx.pac2 import build_archive, decrypt  # noqa: E402
from tools.sbx import scenario as scen  # noqa: E402

DEFAULT_GAME = Path(r"D:\Video_Game\Visual Novel\Lillian\PSS\SBXtream")
DEFAULT_WORK = Path("work/sbx_extract")
PATCH_ARCHIVE_NAME = "extendSBX_EN.dat"
GAME_INI_CONTENT = (
    'gametitle="Twinkle Crusaders Starlit Brave Xtream!!"\r\n'
    'icon="icon.ico"\r\n'
    'gamemode=SBX\r\n'
).encode("cp932")


class PoolBuilder:
    """Append-only PJADV_TF0001 string pool."""

    def __init__(self, td: bytes):
        if td[:12] != b"PJADV_TF0001":
            raise ValueError("textdata.bin is not PJADV_TF0001")
        self.original = td
        self.count = struct.unpack_from("<I", td, 12)[0]
        self.extra = bytearray()
        self.by_text: dict[bytes, int] = {}
        self.base = len(td)

    def add(self, text: str) -> int:
        try:
            raw = text.encode("cp932")
        except UnicodeEncodeError as exc:
            raise ValueError(f"cannot encode {text!r} as CP932: {exc}") from exc
        if b"\x00" in raw:
            raise ValueError(f"NUL byte inside {text!r}")
        if raw in self.by_text:
            return self.by_text[raw]
        offset = self.base + len(self.extra)
        self.extra += raw + b"\x00\x00"
        self.by_text[raw] = offset
        return offset

    def build(self) -> bytes:
        out = bytearray(self.original)
        struct.pack_into("<I", out, 12, self.count + len(self.by_text))
        out += self.extra
        return bytes(out)


def patch_scenario(sc: bytearray, off: int, slot: int, expected: int, value: int) -> None:
    pos = off + slot * 4
    if pos + 4 > len(sc):
        raise ValueError(f"operand {pos:#x} outside scenario")
    current = struct.unpack_from("<I", sc, pos)[0]
    if current != expected:
        raise ValueError(f"operand at {pos:#x} is {current:#x}, expected {expected:#x}")
    struct.pack_into("<I", sc, pos, value)


def pack(
    trans_dir: Path,
    work_dir: Path,
    out_dir: Path,
    extra_dir: Path | None = None,
    include_game_ini: bool = True,
) -> dict:
    slots_by_file = {
        m["file"]: m["slots"]
        for m in json.loads((work_dir / "metadata/scenario_slots.json").read_text(encoding="utf-8"))
    }
    td_orig = (work_dir / "original/textdata.bin").read_bytes()
    sc_orig = (work_dir / "original/scenario.dat").read_bytes()
    pool = PoolBuilder(td_orig)
    sc = bytearray(sc_orig)

    stats: Counter = Counter()
    warnings: list[str] = []

    for name, slots in slots_by_file.items():
        jp = json.loads((work_dir / "gt_input" / name).read_text(encoding="utf-8"))
        en_path = trans_dir / name
        if not en_path.exists():
            warnings.append(f"missing translation file {name}")
            continue
        en = json.loads(en_path.read_text(encoding="utf-8"))
        if len(jp) != len(en) or len(jp) != len(slots):
            raise SystemExit(f"{name}: row count mismatch ({len(jp)}/{len(en)}/{len(slots)})")

        for row_jp, row_en, slot in zip(jp, en, slots):
            if slot["kind"] == "label":
                continue
            stats["rows"] += 1

            new_msg = row_en.get("message", "")
            if new_msg and new_msg != row_jp.get("message", ""):
                text = new_msg + slot.get("suffix", "")
                off = pool.add(text)
                patch_scenario(sc, slot["sc_off"], slot["msg_slot"], slot["orig_msg_off"], off)
                stats["msg_patched"] += 1

            if "name" in row_en and slot.get("orig_spk_off"):
                if row_en["name"] != row_jp.get("name"):
                    off = pool.add(row_en["name"])
                    patch_scenario(sc, slot["sc_off"], slot["spk_slot"], slot["orig_spk_off"], off)
                    stats["spk_patched"] += 1

    new_td = pool.build()
    stats["pool_strings_new"] = len(pool.by_text)
    stats["textdata_before"] = len(td_orig)
    stats["textdata_after"] = len(new_td)
    stats["scenario_size"] = len(sc)

    out_dir.mkdir(parents=True, exist_ok=True)
    (out_dir / "textdata.bin").write_bytes(new_td)
    (out_dir / "scenario.dat").write_bytes(bytes(sc))

    members: list[tuple[str, bytes]] = [
        ("scenario.dat", bytes(sc)),
        ("textdata.bin", decrypt(new_td)),
    ]
    if include_game_ini:
        members.append(("GAME.ini", GAME_INI_CONTENT))
        stats["game_ini_included"] = 1

    if extra_dir and extra_dir.exists():
        for fpath in sorted(extra_dir.iterdir()):
            if fpath.is_file() and fpath.name.lower() not in ("scenario.dat", "textdata.bin", "game.ini"):
                members.append((fpath.name, fpath.read_bytes()))
                stats["extra_members"] += 1

    out_dat = out_dir / PATCH_ARCHIVE_NAME
    stats["archive_size"] = build_archive(members, str(out_dat))

    report = {
        "stats": dict(stats),
        "warnings": warnings,
        "output": str(out_dat),
    }
    (out_dir / "build_report.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    return report


def verify(out_dir: Path, trans_dir: Path) -> tuple[int, int]:
    """Re-extract extendSBX_EN.dat and diff every row against trans_dir."""
    tmp = out_dir / "_verify"
    if tmp.exists():
        shutil.rmtree(tmp)
    scen.extract(str(out_dir / PATCH_ARCHIVE_NAME), str(tmp))

    def by_number(folder: Path) -> dict[str, Path]:
        return {p.name[:4]: p for p in sorted(folder.glob("*.json"))}

    expected_files = by_number(trans_dir)
    checked = mismatched = 0
    for num, path in by_number(tmp / "gt_input").items():
        if num not in expected_files:
            print(f"  scene {num} missing from the translation set")
            mismatched += 1
            continue
        exp = json.loads(expected_files[num].read_text(encoding="utf-8"))
        act = json.loads(path.read_text(encoding="utf-8"))
        if len(exp) != len(act):
            print(f"  scene {num}: row count {len(exp)} != {len(act)}")
            mismatched += 1
            continue
        for i, (a, b) in enumerate(zip(exp, act)):
            checked += 1
            if a != b:
                mismatched += 1
                if mismatched <= 5:
                    print(f"  mismatch {path.name}[{i}]: {a} != {b}")
    shutil.rmtree(tmp)
    return checked, mismatched


def install_override(out_dat: Path, game_dir: Path) -> None:
    target_dat = game_dir / PATCH_ARCHIVE_NAME
    shutil.copy2(out_dat, target_dat)

    ini_path = game_dir / "archive.ini"
    ini_backup = game_dir / "archive.ini.orig"
    if not ini_backup.exists():
        shutil.copy2(ini_path, ini_backup)

    lines = ini_backup.read_text(encoding="cp932").splitlines()
    entry = f"file={PATCH_ARCHIVE_NAME}"
    cleaned = [ln for ln in lines if ln.strip().lower() != entry.lower()]
    ini_path.write_text("\r\n".join([entry] + cleaned) + "\r\n", encoding="cp932")
    print(f"installed {target_dat} and prepended {entry} to {ini_path} (backup: {ini_backup})")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--game", default=str(DEFAULT_GAME))
    ap.add_argument("--work", default=str(DEFAULT_WORK))
    ap.add_argument("--trans", default="work/sbx_trans/gt_output")
    ap.add_argument("--out", default="work/sbx_build")
    ap.add_argument("--extra-dir", help="optional folder of localized .EPA assets to include")
    ap.add_argument("--no-verify", action="store_true")
    ap.add_argument("--install", action="store_true")
    args = ap.parse_args()

    report = pack(
        Path(args.trans),
        Path(args.work),
        Path(args.out),
        extra_dir=Path(args.extra_dir) if args.extra_dir else None,
    )
    print(json.dumps(report["stats"], indent=2))
    if report["warnings"]:
        print("warnings:", report["warnings"][:10])
    if not args.no_verify:
        checked, mismatched = verify(Path(args.out), Path(args.trans))
        print(f"verify: {checked} rows checked, {mismatched} mismatched")
        if mismatched:
            return 1
    if args.install:
        install_override(Path(args.out) / PATCH_ARCHIVE_NAME, Path(args.game))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
