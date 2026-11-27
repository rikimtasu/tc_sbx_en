"""Build and verify the distributable Twinkle Crusaders Starlit Brave Xtream!! English Patch zip."""
from __future__ import annotations

import argparse
import hashlib
import shutil
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
from tools.sbx.pac2 import Pac2Archive  # noqa: E402

BUILT_DAT = ROOT / "work" / "sbx_build" / "extendSBX_EN.dat"
BUILT_DLL = ROOT / "patch-src" / "build" / "winmm.dll"


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        while chunk := f.read(1 << 20):
            h.update(chunk)
    return h.hexdigest()


def build_release(version: str = "v0.1") -> Path:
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

    dat_hash = sha256(dist_dir / "extendSBX_EN.dat")
    dll_hash = sha256(dist_dir / "winmm.dll")

    apply_bat = """@echo off
setlocal
for %%I in ("%~dp0.") do set "PATCH_DIR=%%~fI"

if not "%~1"=="" (
    for %%I in ("%~1\\.") do set "GAME_DIR=%%~fI"
) else if exist "%CD%\\SBXtream.exe" (
    for %%I in ("%CD%\\.") do set "GAME_DIR=%%~fI"
) else (
    set "GAME_DIR=%PATCH_DIR%"
)

if not exist "%GAME_DIR%\\SBXtream.exe" (
    echo Error: SBXtream.exe not found in "%GAME_DIR%".
    echo Place all files in your Twinkle Crusaders Starlit Brave Xtream folder and run apply_patch.bat,
    echo or drag-and-drop the game folder onto apply_patch.bat.
    pause
    exit /b 1
)

if not exist "%GAME_DIR%\\archive.ini" (
    echo Error: archive.ini not found in "%GAME_DIR%".
    pause
    exit /b 1
)

if not exist "%GAME_DIR%\\archive.ini.orig" (
    echo Backing up original archive.ini to archive.ini.orig...
    copy /Y "%GAME_DIR%\\archive.ini" "%GAME_DIR%\\archive.ini.orig" >nul
)

if /I "%PATCH_DIR%"=="%GAME_DIR%" (
    if not exist "%GAME_DIR%\\extendSBX_EN.dat" (
        echo Error: extendSBX_EN.dat not found in "%GAME_DIR%".
        pause
        exit /b 1
    )
    if not exist "%GAME_DIR%\\winmm.dll" (
        echo Error: winmm.dll not found in "%GAME_DIR%".
        pause
        exit /b 1
    )
    echo Patch files already in game folder ^(skipping copy^)...
) else (
    echo Copying extendSBX_EN.dat...
    copy /Y "%PATCH_DIR%\\extendSBX_EN.dat" "%GAME_DIR%\\extendSBX_EN.dat" >nul
    if errorlevel 1 (
        echo Error: Failed to copy extendSBX_EN.dat. Make sure the game is closed.
        pause
        exit /b 1
    )

    echo Copying winmm.dll...
    copy /Y "%PATCH_DIR%\\winmm.dll" "%GAME_DIR%\\winmm.dll" >nul
    if errorlevel 1 (
        echo Error: Failed to copy winmm.dll. Make sure the game is closed.
        pause
        exit /b 1
    )
)

echo Updating archive.ini ^(prepending file=extendSBX_EN.dat^)...
> "%GAME_DIR%\\archive.ini.tmp" echo file=extendSBX_EN.dat
for /f "usebackq delims=" %%L in ("%GAME_DIR%\\archive.ini.orig") do (
    if /I not "%%L"=="file=extendSBX_EN.dat" (
        >> "%GAME_DIR%\\archive.ini.tmp" echo %%L
    )
)
move /Y "%GAME_DIR%\\archive.ini.tmp" "%GAME_DIR%\\archive.ini" >nul
if errorlevel 1 (
    echo Error: Failed to update archive.ini. Make sure the game is closed and folder is writable.
    pause
    exit /b 1
)

echo.
echo Done! Twinkle Crusaders Starlit Brave Xtream English Patch installed ^(original .dat files untouched^).
echo Launch SBXtream.exe to play.
pause
"""
    (dist_dir / "apply_patch.bat").write_text(apply_bat, encoding="ascii", newline="\r\n")

    uninstall_bat = """@echo off
setlocal
for %%I in ("%~dp0.") do set "PATCH_DIR=%%~fI"

if not "%~1"=="" (
    for %%I in ("%~1\\.") do set "GAME_DIR=%%~fI"
) else if exist "%CD%\\SBXtream.exe" (
    for %%I in ("%CD%\\.") do set "GAME_DIR=%%~fI"
) else (
    set "GAME_DIR=%PATCH_DIR%"
)

if not exist "%GAME_DIR%\\SBXtream.exe" (
    echo Error: SBXtream.exe not found in "%GAME_DIR%".
    echo Run uninstall_patch.bat from your game folder or drag-and-drop the game folder onto it.
    pause
    exit /b 1
)

if exist "%GAME_DIR%\\archive.ini.orig" (
    echo Restoring original archive.ini...
    copy /Y "%GAME_DIR%\\archive.ini.orig" "%GAME_DIR%\\archive.ini" >nul
)

for %%F in (extendSBX_EN.dat winmm.dll tc_sbx_patch.log) do (
    if exist "%GAME_DIR%\\%%F" (
        echo Removing %%F...
        del /F /Q "%GAME_DIR%\\%%F"
    )
)

echo.
echo Done! English patch uninstalled and original game restored.
pause
"""
    (dist_dir / "uninstall_patch.bat").write_text(uninstall_bat, encoding="ascii", newline="\r\n")

    readme = f"""Twinkle Crusaders -Starlit Brave!! Xtream- (SBXtream) - English Translation Patch ({version})
=========================================================================================

Target version:
  - Twinkle Crusaders Starlit Brave Xtream PC v1.19 (SBXtream.exe, extendSBX119.dat)

What's Included:
  - extendSBX_EN.dat    : Non-destructive GAMEDAT PAC2 override archive containing:
                          * 100% translated script (1,201 / 1,201 rows, full QC)
                          * Localized GAME.ini window title ("Twinkle Crusaders Starlit Brave Xtream!!")
                          * {epa_count} localized UI, Menu, Select, Battle, Card, EX & Trophy .EPA sheets
  - winmm.dll           : 32-bit in-memory engine patch for SBXtream.exe:
                          * Embedded Barlow Semi Condensed proportional font renderer
                          * Pixel-accurate English word-wrap & 2x line-slot budget
                          * Backlog ASCII speaker & word-wrap fixes
                          * Save/load thumbnail ASCII fix
  - apply_patch.bat     : One-click non-destructive installer
  - uninstall_patch.bat : One-click uninstaller

Installation:
  1. Make sure your game is updated to v1.19 and closed.
  2. Extract all files from this zip into your SBXtream game folder (next to SBXtream.exe),
     or drag-and-drop the game folder onto apply_patch.bat.
  3. Run apply_patch.bat. (None of the original *.dat files are modified.)
  4. Launch SBXtream.exe.

Uninstall:
  - Run uninstall_patch.bat (or restore archive.ini.orig -> archive.ini and delete
    extendSBX_EN.dat and winmm.dll).

Verified SHA-256 Hashes:
  - extendSBX_EN.dat : {dat_hash}
  - winmm.dll        : {dll_hash}
"""
    (dist_dir / "README.txt").write_text(readme, encoding="utf-8", newline="\r\n")

    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as zf:
        for p in sorted(dist_dir.iterdir()):
            zf.write(p, arcname=p.name)

    zip_hash = sha256(zip_path)
    print(f"Built {dist_dir}")
    print(f"  extendSBX_EN.dat : {(dist_dir / 'extendSBX_EN.dat').stat().st_size:>10,} bytes ({epa_count} EPAs + script + GAME.ini) sha256={dat_hash[:16]}...")
    print(f"  winmm.dll        : {(dist_dir / 'winmm.dll').stat().st_size:>10,} bytes sha256={dll_hash[:16]}...")
    print(f"Built {zip_path} ({zip_path.stat().st_size:,} bytes, sha256={zip_hash})")
    return zip_path


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--version", default="v0.1")
    args = ap.parse_args()
    build_release(args.version)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
