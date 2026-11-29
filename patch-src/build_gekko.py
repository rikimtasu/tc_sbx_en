"""Build standalone 32-bit GekkoNet.dll from vendored HeatXD/GekkoNet."""
import os
from pathlib import Path
import subprocess

root = Path(__file__).resolve().parent
repo_root = root.parent
gekko_src = repo_root / "third_party" / "GekkoNet" / "GekkoLib"
compiler_root = Path(r"C:\Program Files\Microsoft Visual Studio\18\Insiders\VC\Tools\MSVC\14.51.36231")
sdk = Path(r"C:\Program Files (x86)\Windows Kits\10")
sdk_version = "10.0.26100.0"
output = root / "build"
obj_dir = output / "gekko_obj"
output.mkdir(exist_ok=True)
obj_dir.mkdir(exist_ok=True)

env = os.environ.copy()
env["INCLUDE"] = ";".join(str(p) for p in [
    compiler_root / "include",
    sdk / "Include" / sdk_version / "ucrt",
    sdk / "Include" / sdk_version / "shared",
    sdk / "Include" / sdk_version / "um",
    gekko_src / "include",
    gekko_src / "include" / "private",
    gekko_src / "thirdparty",
    gekko_src / "thirdparty" / "asio",
])
env["LIB"] = ";".join(str(p) for p in [
    compiler_root / "lib" / "x86",
    sdk / "Lib" / sdk_version / "um" / "x86",
    sdk / "Lib" / sdk_version / "ucrt" / "x86",
])
env["PATH"] = str(compiler_root / "bin" / "Hostx64" / "x86") + ";" + env["PATH"]

cpps = sorted(str(p) for p in (gekko_src / "src").glob("*.cpp"))
cmd = [
    str(compiler_root / "bin" / "Hostx64" / "x86" / "cl.exe"),
    "/nologo", "/utf-8", "/std:c++20", "/EHsc", "/O2", "/MT", "/LD",
    "/DGEKKONET_DLL_EXPORT", "/D_WIN32_WINNT=0x0601", "/DNOMINMAX",
    "/Fo" + str(obj_dir) + "\\",
    *cpps,
    "/link", "/MACHINE:X86",
    "/IMPLIB:" + str(obj_dir / "GekkoNet.lib"),
    "/OUT:" + str(output / "GekkoNet.dll"),
    "ws2_32.lib", "mswsock.lib",
]
subprocess.run(cmd, cwd=obj_dir, env=env, check=True)
print(output / "GekkoNet.dll")
