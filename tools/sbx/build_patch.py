"""Build and verify the distributable Twinkle Crusaders Starlit Brave Xtream!! English Patch zip."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
from tools.sbx.pac2 import Pac2Archive  # noqa: E402

BUILT_DAT = ROOT / "work" / "sbx_build" / "extendSBX_EN.dat"
BUILT_DLL = ROOT / "patch-src" / "build" / "winmm.dll"
PATCHER_SRC = ROOT / "patcher"

PATCHER_TARGETS: list[tuple[str, str, str, str, bool]] = [
    # (goos, goarch, filename, ldflags_extra, unix_executable)
    ("windows", "amd64", "SBX_Patcher.exe", "-H=windowsgui", False),
    ("linux", "amd64", "SBX_Patcher-linux-amd64", "", True),
    ("linux", "arm64", "SBX_Patcher-linux-arm64", "", True),
    ("darwin", "arm64", "SBX_Patcher-macos-arm64", "", True),
    ("darwin", "amd64", "SBX_Patcher-macos-amd64", "", True),
]


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        while chunk := f.read(1 << 20):
            h.update(chunk)
    return h.hexdigest()


def build_patcher_binaries(
    out_dir: Path,
    version: str,
    selected_targets: set[str] | None = None,
) -> list[tuple[str, Path, bool]]:
    """Cross-compile the pure-Go MyGo GUI patcher (CGO_ENABLED=0) for desktop targets."""
    if not (PATCHER_SRC / "go.mod").is_file():
        raise FileNotFoundError(f"Missing Go patcher module at {PATCHER_SRC}")

    built: list[tuple[str, Path, bool]] = []
    for goos, goarch, filename, extra_ld, is_unix_exec in PATCHER_TARGETS:
        target_key = f"{goos}/{goarch}"
        if selected_targets is not None and target_key not in selected_targets:
            continue

        dest = out_dir / filename
        ldflags = f"-s -w -X main.buildVersion={version}"
        if extra_ld:
            ldflags = f"{ldflags} {extra_ld}"

        env = os.environ.copy()
        env["CGO_ENABLED"] = "0"
        env["GOOS"] = goos
        env["GOARCH"] = goarch

        print(f"Building {filename} ({target_key})...", flush=True)
        res = subprocess.run(
            ["go", "build", "-trimpath", "-ldflags", ldflags, "-o", str(dest), "."],
            cwd=str(PATCHER_SRC),
            env=env,
            capture_output=True,
            text=True,
        )
        if res.returncode != 0:
            raise RuntimeError(
                f"go build failed for {target_key} (exit {res.returncode}):\n{res.stdout}\n{res.stderr}"
            )
        if is_unix_exec and os.name != "nt":
            dest.chmod(0o755)
        built.append((target_key, dest, is_unix_exec))
    return built


def _write_zip_entry(zf: zipfile.ZipFile, path: Path, arcname: str, executable: bool) -> None:
    zi = zipfile.ZipInfo.from_file(path, arcname=arcname)
    zi.compress_type = zipfile.ZIP_DEFLATED
    if executable:
        # Preserve Unix executable permission bits (0755) even when zipped on Windows.
        zi.create_system = 3
        zi.external_attr = (0o100755 << 16)
    else:
        zi.create_system = 3
        zi.external_attr = (0o100644 << 16)
    with path.open("rb") as f:
        zf.writestr(zi, f.read(), compress_type=zipfile.ZIP_DEFLATED, compresslevel=6)


def build_release(
    version: str = "v0.1",
    selected_targets: set[str] | None = None,
) -> Path:
    if not BUILT_DAT.is_file():
        raise FileNotFoundError(f"Missing built archive: {BUILT_DAT} (run tools/sbx/ui/pack_ui.py first)")
    if not BUILT_DLL.is_file():
        raise FileNotFoundError(f"Missing built winmm.dll: {BUILT_DLL} (run patch-src/build.py first)")

    arc = Pac2Archive(str(BUILT_DAT))
    names = {m.name.lower() for m in arc.members}
    if "scenario.dat" not in names or "textdata.bin" not in names:
        raise ValueError("extendSBX_EN.dat is missing scenario.dat or textdata.bin")
    epa_count = sum(1 for m in arc.members if m.name.lower().endswith(".epa"))

    dist_dir = ROOT / "dist" / f"TC_SBX_EN_Patch_{version}"
    zip_path = ROOT / "dist" / f"TC_SBX_EN_Patch_{version}.zip"
    if dist_dir.exists():
        shutil.rmtree(dist_dir)
    dist_dir.mkdir(parents=True, exist_ok=True)

    shutil.copy2(BUILT_DAT, dist_dir / "extendSBX_EN.dat")
    shutil.copy2(BUILT_DLL, dist_dir / "winmm.dll")

    dat_size = (dist_dir / "extendSBX_EN.dat").stat().st_size
    dll_size = (dist_dir / "winmm.dll").stat().st_size
    dat_hash = sha256(dist_dir / "extendSBX_EN.dat")
    dll_hash = sha256(dist_dir / "winmm.dll")

    manifest = {
        "version": version,
        "files": {
            "extendSBX_EN.dat": {"sha256": dat_hash, "size": dat_size},
            "winmm.dll": {"sha256": dll_hash, "size": dll_size},
        },
    }
    (dist_dir / "patch_manifest.json").write_text(
        json.dumps(manifest, indent=2) + "\n", encoding="utf-8"
    )

    built_bins = build_patcher_binaries(dist_dir, version, selected_targets=selected_targets)
    unix_exec_names = {p.name for _, p, is_exec in built_bins if is_exec}

    patcher_lines = []
    hash_lines = [
        f"  - extendSBX_EN.dat       : {dat_hash}",
        f"  - winmm.dll              : {dll_hash}",
    ]
    for target_key, bin_path, _ in built_bins:
        bin_hash = sha256(bin_path)
        patcher_lines.append(f"  - {bin_path.name:<23}: Cross-platform native GUI patcher ({target_key})")
        hash_lines.append(f"  - {bin_path.name:<23}: {bin_hash}")

    patcher_block = "\n".join(patcher_lines)
    hash_block = "\n".join(hash_lines)

    readme = f"""Twinkle Crusaders -Starlit Brave!! Xtream- (SBXtream) - English Translation Patch ({version})
=========================================================================================

Target version:
  - Twinkle Crusaders Starlit Brave Xtream PC v1.19 (SBXtream.exe, extendSBX119.dat)

What's Included:
  - extendSBX_EN.dat       : Non-destructive GAMEDAT PAC2 override archive containing:
                             * 100% translated script (1,201 / 1,201 rows, full QC)
                             * Localized GAME.ini window title ("Twinkle Crusaders Starlit Brave Xtream!!")
                             * {epa_count} localized UI, Menu, Select, Battle, Card, EX & Trophy .EPA sheets
  - winmm.dll              : 32-bit in-memory engine patch for SBXtream.exe:
                             * Embedded Barlow Semi Condensed proportional font renderer
                             * Pixel-accurate English word-wrap & 2x line-slot budget
                             * Backlog ASCII speaker & word-wrap fixes
                             * Save/load thumbnail ASCII fix
  - patch_manifest.json    : Verified SHA-256 manifest checked automatically by the GUI patcher
{patcher_block}

Installation (Windows, Linux / Steam Deck, macOS):
  1. Make sure your game is updated to PC v1.19 and closed.
  2. Extract this zip to any folder (keep the patcher binary alongside extendSBX_EN.dat,
     winmm.dll, and patch_manifest.json).
  3. Launch the patcher for your OS:
     - Windows            : Double-click SBX_Patcher.exe
     - Linux / Steam Deck : Run ./SBX_Patcher-linux-amd64 (or -linux-arm64)
     - macOS              : Run ./SBX_Patcher-macos-arm64 (Apple Silicon) or -macos-amd64 (Intel)
                            (If Gatekeeper warns on first launch: right-click -> Open, or run
                             `xattr -d com.apple.quarantine ./SBX_Patcher-macos-arm64`)
  4. Select or drag-and-drop your SBXtream game folder into the window and click "Install Patch".
     (Original *.dat files and SBXtream.exe are never modified.)

Linux / Steam Deck / macOS (Wine, Proton, Lutris, CrossOver, Whisky):
  - Wine/Proton loads its built-in winmm.dll by default, which skips the English font & word-wrap
    hooks unless a native DLL override is configured.
  - The GUI patcher detects Wine/Proton prefixes automatically and can write
    "winmm"="native,builtin" to user.reg (with a user.reg.sbx_orig backup), OR copy the
    Steam / Proton launch option in one click:
      WINEDLLOVERRIDES="winmm=n,b" %command%
  - Direct Wine command:
      WINEDLLOVERRIDES="winmm=n,b" wine SBXtream.exe

Headless / CLI Usage (optional, works on all platforms):
  ./SBX_Patcher-linux-amd64 --install --game /path/to/SBXtream [--configure-wine]
  ./SBX_Patcher-linux-amd64 --uninstall --game /path/to/SBXtream
  ./SBX_Patcher-linux-amd64 --status --game /path/to/SBXtream

Uninstall:
  - Open the GUI patcher, select your SBXtream folder, and click "Uninstall Patch"
    (or restore archive.ini.orig -> archive.ini and delete extendSBX_EN.dat and winmm.dll).

Verified SHA-256 Hashes:
{hash_block}
"""
    (dist_dir / "README.txt").write_text(readme, encoding="utf-8", newline="\n")

    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as zf:
        for p in sorted(dist_dir.iterdir()):
            _write_zip_entry(zf, p, arcname=p.name, executable=(p.name in unix_exec_names))

    zip_hash = sha256(zip_path)
    print(f"Built {dist_dir}")
    print(f"  extendSBX_EN.dat : {dat_size:>10,} bytes ({epa_count} EPAs + script + GAME.ini) sha256={dat_hash[:16]}...")
    print(f"  winmm.dll        : {dll_size:>10,} bytes sha256={dll_hash[:16]}...")
    for target_key, bin_path, _ in built_bins:
        print(f"  {bin_path.name:<23}: {bin_path.stat().st_size:>10,} bytes ({target_key})")
    print(f"Built {zip_path} ({zip_path.stat().st_size:,} bytes, sha256={zip_hash})")
    return zip_path


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--version", default="v0.1")
    ap.add_argument(
        "--targets",
        help="Optional comma-separated GOOS/GOARCH list (default: all 5 desktop targets)",
    )
    args = ap.parse_args()
    selected = None
    if args.targets:
        selected = {t.strip() for t in args.targets.split(",") if t.strip()}
    build_release(args.version, selected_targets=selected)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
