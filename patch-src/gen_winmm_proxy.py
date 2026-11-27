"""Generate winmm_proxy.c and winmm_proxy.def forwarding all SysWOW64 winmm.dll exports."""
from pathlib import Path
import pefile

ROOT = Path(__file__).resolve().parent
SYS_WINMM = Path(r"C:\Windows\SysWOW64\winmm.dll")

pe = pefile.PE(str(SYS_WINMM))
exports = sorted({e.name.decode("ascii") for e in pe.DIRECTORY_ENTRY_EXPORT.symbols if e.name})

def_lines = ["LIBRARY winmm", "EXPORTS"]
for idx, name in enumerate(exports):
    def_lines.append(f"    {name}=proxy_{idx}")
(ROOT / "winmm_proxy.def").write_text("\n".join(def_lines) + "\n", encoding="ascii")

name_arr = ",\n".join(f'    "{n}"' for n in exports)
forwards = "\n".join(f"FORWARD({i})" for i in range(len(exports)))

c_src = f'''#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include "engine_patch.h"

/* Process-local PJADV English text patch for KURU2PSS.exe via winmm.dll proxy.
 * Never modifies any game executable on disk. */

#define WINMM_EXPORT_COUNT {len(exports)}

static FARPROC winmm_exports[WINMM_EXPORT_COUNT];
static HANDLE log_file = INVALID_HANDLE_VALUE;

static const char *const winmm_names[WINMM_EXPORT_COUNT] = {{
{name_arr}
}};

static DWORD text_length(const char *text) {{
    DWORD length = 0;
    while (text[length]) ++length;
    return length;
}}

static void log_text(const char *text) {{
    DWORD written;
    if (log_file != INVALID_HANDLE_VALUE)
        WriteFile(log_file, text, text_length(text), &written, NULL);
}}

static void log_hex(const char *label, DWORD value) {{
    char digits[11];
    DWORD index;
    log_text(label);
    digits[0] = '0'; digits[1] = 'x';
    for (index = 0; index < 8; ++index)
        digits[index + 2] = "0123456789abcdef"[(value >> ((7 - index) * 4)) & 15];
    digits[10] = 0;
    log_text(digits); log_text("\\r\\n");
}}

static BOOL supported_game(void) {{
    BYTE *image = (BYTE *)GetModuleHandleW(NULL);
    IMAGE_DOS_HEADER *dos;
    IMAGE_NT_HEADERS32 *nt;
    if (!image) return FALSE;
    dos = (IMAGE_DOS_HEADER *)image;
    if (dos->e_magic != IMAGE_DOS_SIGNATURE) return FALSE;
    nt = (IMAGE_NT_HEADERS32 *)(image + dos->e_lfanew);
    if (nt->Signature != IMAGE_NT_SIGNATURE) return FALSE;
    if (nt->FileHeader.TimeDateStamp == 0x519dd3f1 && nt->OptionalHeader.SizeOfImage == 0x450000)
        return TRUE;
    return FALSE;
}}

#define FORWARD(index) \\
    __declspec(naked) void proxy_##index(void) {{ \\
        __asm {{ jmp dword ptr [winmm_exports + index * 4] }} \\
    }}

{forwards}

BOOL WINAPI DllMain(HINSTANCE module, DWORD reason, LPVOID reserved) {{
    wchar_t path[MAX_PATH];
    HMODULE real_winmm;
    DWORD length, index;
    const wchar_t dll_name[] = L"\\\\winmm.dll";
    const wchar_t log_name[] = L"tc_pss_patch.log";
    (void)reserved;
    if (reason != DLL_PROCESS_ATTACH) return TRUE;
    DisableThreadLibraryCalls(module);

    length = GetSystemDirectoryW(path, MAX_PATH);
    if (!length || length + 11 >= MAX_PATH) return FALSE;
    for (index = 0; index < 11; ++index) path[length + index] = dll_name[index];
    real_winmm = LoadLibraryW(path);
    if (!real_winmm) return FALSE;

    for (index = 0; index < WINMM_EXPORT_COUNT; ++index) {{
        winmm_exports[index] = GetProcAddress(real_winmm, winmm_names[index]);
    }}

    if (!supported_game()) return TRUE;

    length = GetModuleFileNameW(NULL, path, MAX_PATH);
    while (length && path[length - 1] != L'\\\\') --length;
    if (length + 17 < MAX_PATH) {{
        for (index = 0; index < 17; ++index) path[length + index] = log_name[index];
        log_file = CreateFileW(path, GENERIC_WRITE, FILE_SHARE_READ, NULL, CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, NULL);
    }}
    log_text("TC PSS winmm.dll English text engine patch loaded.\\r\\n");
    if (!install_engine_patches(log_text, log_hex)) {{
        log_text("ERROR: install_engine_patches failed!\\r\\n");
    }}
    return TRUE;
}}
'''
(ROOT / "winmm_proxy.c").write_text(c_src, encoding="ascii")
print(f"Generated winmm_proxy.c and winmm_proxy.def ({len(exports)} exports)")
