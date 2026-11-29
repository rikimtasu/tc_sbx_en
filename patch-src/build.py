"""Build native 32-bit winmm.dll proxy for SBXtream.exe."""
import os
from pathlib import Path
import subprocess

root = Path(__file__).resolve().parent
compiler_root = Path(r"C:\Program Files\Microsoft Visual Studio\18\Insiders\VC\Tools\MSVC\14.51.36231")
sdk = Path(r"C:\Program Files (x86)\Windows Kits\10")
sdk_version = "10.0.26100.0"
output = root / "build"
output.mkdir(exist_ok=True)

environment = os.environ.copy()
environment["INCLUDE"] = ";".join(str(p) for p in [
    compiler_root / "include",
    sdk / "Include" / sdk_version / "ucrt",
    sdk / "Include" / sdk_version / "shared",
    sdk / "Include" / sdk_version / "um",
])
environment["LIB"] = ";".join(str(p) for p in [
    compiler_root / "lib" / "x86",
    sdk / "Lib" / sdk_version / "um" / "x86",
    sdk / "Lib" / sdk_version / "ucrt" / "x86",
])
environment["PATH"] = str(compiler_root / "bin" / "Hostx64" / "x86") + ";" + environment["PATH"]

command = [
    str(compiler_root / "bin" / "Hostx64" / "x86" / "cl.exe"),
    "/nologo", "/TC", "/W4", "/Od", "/GS-", "/Zl", "/LD",
    "/Fo" + str(output) + "\\",
    str(root / "winmm_proxy.c"),
    str(root / "engine_patch.c"),
    str(root / "pvp_mod.c"),
    str(root / "pvp_hud.c"),
    "/link",
    "/NODEFAULTLIB",
    "/ENTRY:DllMain@12",
    "/MACHINE:X86",
    "/DEF:" + str(root / "winmm_proxy.def"),
    "/OUT:" + str(output / "winmm.dll"),
    "Kernel32.Lib",
]
subprocess.run(command, cwd=output, env=environment, check=True)
print(output / "winmm.dll")
