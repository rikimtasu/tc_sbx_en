#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include "engine_patch.h"
#include "pvp_mod.h"

/* Process-local PJADV English text patch for SBXtream.exe via winmm.dll proxy.
 * Never modifies any game executable on disk. */

#define WINMM_EXPORT_COUNT 192

static FARPROC winmm_exports[WINMM_EXPORT_COUNT];
static HANDLE log_file = INVALID_HANDLE_VALUE;

static const char *const winmm_names[WINMM_EXPORT_COUNT] = {
    "CloseDriver",
    "DefDriverProc",
    "DriverCallback",
    "DrvGetModuleHandle",
    "GetDriverModuleHandle",
    "NotifyCallbackData",
    "OpenDriver",
    "PlaySound",
    "PlaySoundA",
    "PlaySoundW",
    "SendDriverMessage",
    "WOW32DriverCallback",
    "WOW32ResolveMultiMediaHandle",
    "WOWAppExit",
    "aux32Message",
    "auxGetDevCapsA",
    "auxGetDevCapsW",
    "auxGetNumDevs",
    "auxGetVolume",
    "auxOutMessage",
    "auxSetVolume",
    "joy32Message",
    "joyConfigChanged",
    "joyGetDevCapsA",
    "joyGetDevCapsW",
    "joyGetNumDevs",
    "joyGetPos",
    "joyGetPosEx",
    "joyGetThreshold",
    "joyReleaseCapture",
    "joySetCapture",
    "joySetThreshold",
    "mci32Message",
    "mciDriverNotify",
    "mciDriverYield",
    "mciExecute",
    "mciFreeCommandResource",
    "mciGetCreatorTask",
    "mciGetDeviceIDA",
    "mciGetDeviceIDFromElementIDA",
    "mciGetDeviceIDFromElementIDW",
    "mciGetDeviceIDW",
    "mciGetDriverData",
    "mciGetErrorStringA",
    "mciGetErrorStringW",
    "mciGetYieldProc",
    "mciLoadCommandResource",
    "mciSendCommandA",
    "mciSendCommandW",
    "mciSendStringA",
    "mciSendStringW",
    "mciSetDriverData",
    "mciSetYieldProc",
    "mid32Message",
    "midiConnect",
    "midiDisconnect",
    "midiInAddBuffer",
    "midiInClose",
    "midiInGetDevCapsA",
    "midiInGetDevCapsW",
    "midiInGetErrorTextA",
    "midiInGetErrorTextW",
    "midiInGetID",
    "midiInGetNumDevs",
    "midiInMessage",
    "midiInOpen",
    "midiInPrepareHeader",
    "midiInReset",
    "midiInStart",
    "midiInStop",
    "midiInUnprepareHeader",
    "midiOutCacheDrumPatches",
    "midiOutCachePatches",
    "midiOutClose",
    "midiOutGetDevCapsA",
    "midiOutGetDevCapsW",
    "midiOutGetErrorTextA",
    "midiOutGetErrorTextW",
    "midiOutGetID",
    "midiOutGetNumDevs",
    "midiOutGetVolume",
    "midiOutLongMsg",
    "midiOutMessage",
    "midiOutOpen",
    "midiOutPrepareHeader",
    "midiOutReset",
    "midiOutSetVolume",
    "midiOutShortMsg",
    "midiOutUnprepareHeader",
    "midiStreamClose",
    "midiStreamOpen",
    "midiStreamOut",
    "midiStreamPause",
    "midiStreamPosition",
    "midiStreamProperty",
    "midiStreamRestart",
    "midiStreamStop",
    "mixerClose",
    "mixerGetControlDetailsA",
    "mixerGetControlDetailsW",
    "mixerGetDevCapsA",
    "mixerGetDevCapsW",
    "mixerGetID",
    "mixerGetLineControlsA",
    "mixerGetLineControlsW",
    "mixerGetLineInfoA",
    "mixerGetLineInfoW",
    "mixerGetNumDevs",
    "mixerMessage",
    "mixerOpen",
    "mixerSetControlDetails",
    "mmDrvInstall",
    "mmGetCurrentTask",
    "mmTaskBlock",
    "mmTaskCreate",
    "mmTaskSignal",
    "mmTaskYield",
    "mmioAdvance",
    "mmioAscend",
    "mmioClose",
    "mmioCreateChunk",
    "mmioDescend",
    "mmioFlush",
    "mmioGetInfo",
    "mmioInstallIOProcA",
    "mmioInstallIOProcW",
    "mmioOpenA",
    "mmioOpenW",
    "mmioRead",
    "mmioRenameA",
    "mmioRenameW",
    "mmioSeek",
    "mmioSendMessage",
    "mmioSetBuffer",
    "mmioSetInfo",
    "mmioStringToFOURCCA",
    "mmioStringToFOURCCW",
    "mmioWrite",
    "mmsystemGetVersion",
    "mod32Message",
    "mxd32Message",
    "sndPlaySoundA",
    "sndPlaySoundW",
    "tid32Message",
    "timeBeginPeriod",
    "timeEndPeriod",
    "timeGetDevCaps",
    "timeGetSystemTime",
    "timeGetTime",
    "timeKillEvent",
    "timeSetEvent",
    "waveInAddBuffer",
    "waveInClose",
    "waveInGetDevCapsA",
    "waveInGetDevCapsW",
    "waveInGetErrorTextA",
    "waveInGetErrorTextW",
    "waveInGetID",
    "waveInGetNumDevs",
    "waveInGetPosition",
    "waveInMessage",
    "waveInOpen",
    "waveInPrepareHeader",
    "waveInReset",
    "waveInStart",
    "waveInStop",
    "waveInUnprepareHeader",
    "waveOutBreakLoop",
    "waveOutClose",
    "waveOutGetDevCapsA",
    "waveOutGetDevCapsW",
    "waveOutGetErrorTextA",
    "waveOutGetErrorTextW",
    "waveOutGetID",
    "waveOutGetNumDevs",
    "waveOutGetPitch",
    "waveOutGetPlaybackRate",
    "waveOutGetPosition",
    "waveOutGetVolume",
    "waveOutMessage",
    "waveOutOpen",
    "waveOutPause",
    "waveOutPrepareHeader",
    "waveOutReset",
    "waveOutRestart",
    "waveOutSetPitch",
    "waveOutSetPlaybackRate",
    "waveOutSetVolume",
    "waveOutUnprepareHeader",
    "waveOutWrite",
    "wid32Message",
    "wod32Message"
};

static DWORD text_length(const char *text) {
    DWORD length = 0;
    while (text[length]) ++length;
    return length;
}

static void log_text(const char *text) {
    DWORD written;
    if (log_file != INVALID_HANDLE_VALUE)
        WriteFile(log_file, text, text_length(text), &written, NULL);
}

static void log_hex(const char *label, DWORD value) {
    char digits[11];
    DWORD index;
    log_text(label);
    digits[0] = '0'; digits[1] = 'x';
    for (index = 0; index < 8; ++index)
        digits[index + 2] = "0123456789abcdef"[(value >> ((7 - index) * 4)) & 15];
    digits[10] = 0;
    log_text(digits); log_text("\r\n");
}

static BOOL wcs_ieq_ascii(const wchar_t *a, const wchar_t *b) {
    while (*a && *b) {
        wchar_t ca = *a, cb = *b;
        if (ca >= L'A' && ca <= L'Z') ca = (wchar_t)(ca - L'A' + L'a');
        if (cb >= L'A' && cb <= L'Z') cb = (wchar_t)(cb - L'A' + L'a');
        if (ca != cb) return FALSE;
        ++a; ++b;
    }
    return *a == 0 && *b == 0;
}

static BOOL supported_game(void) {
    BYTE *image = (BYTE *)GetModuleHandleW(NULL);
    IMAGE_DOS_HEADER *dos;
    IMAGE_NT_HEADERS32 *nt;
    wchar_t exe_path[MAX_PATH];
    DWORD len, base;
    if (!image) return FALSE;
    dos = (IMAGE_DOS_HEADER *)image;
    if (dos->e_magic != IMAGE_DOS_SIGNATURE) return FALSE;
    nt = (IMAGE_NT_HEADERS32 *)(image + dos->e_lfanew);
    if (nt->Signature != IMAGE_NT_SIGNATURE) return FALSE;
    /* Official SBXtream v1.19 (both Japanese Original 1.19 and EN-patched 1.19) */
    if (nt->FileHeader.TimeDateStamp == 0x51caac26 && nt->OptionalHeader.SizeOfImage == 0x450000)
        return TRUE;
    /* Also allow repacked/NoDVD JP 1.19 SBXtream.exe variants (signature-checked before patching) */
    len = GetModuleFileNameW(NULL, exe_path, MAX_PATH);
    if (len > 0 && len < MAX_PATH) {
        base = len;
        while (base > 0 && exe_path[base - 1] != L'\\' && exe_path[base - 1] != L'/') --base;
        if (wcs_ieq_ascii(exe_path + base, L"SBXtream.exe"))
            return TRUE;
    }
    return FALSE;
}

static BOOL dir_has_english_patch(const wchar_t *dir_prefix, DWORD dir_len) {
    static const wchar_t en_dat[] = L"extendSBX_EN.dat";
    wchar_t check[MAX_PATH];
    DWORD i, attr;
    if (dir_len + 17 >= MAX_PATH) return FALSE;
    for (i = 0; i < dir_len; ++i) check[i] = dir_prefix[i];
    for (i = 0; i < 17; ++i) check[dir_len + i] = en_dat[i];
    attr = GetFileAttributesW(check);
    return (attr != INVALID_FILE_ATTRIBUTES) && ((attr & FILE_ATTRIBUTE_DIRECTORY) == 0);
}

#define FORWARD(index) \
    __declspec(naked) void proxy_##index(void) { \
        __asm { jmp dword ptr [winmm_exports + index * 4] } \
    }

FORWARD(0)
FORWARD(1)
FORWARD(2)
FORWARD(3)
FORWARD(4)
FORWARD(5)
FORWARD(6)
FORWARD(7)
FORWARD(8)
FORWARD(9)
FORWARD(10)
FORWARD(11)
FORWARD(12)
FORWARD(13)
FORWARD(14)
FORWARD(15)
FORWARD(16)
FORWARD(17)
FORWARD(18)
FORWARD(19)
FORWARD(20)
FORWARD(21)
FORWARD(22)
FORWARD(23)
FORWARD(24)
FORWARD(25)
FORWARD(26)
FORWARD(27)
FORWARD(28)
FORWARD(29)
FORWARD(30)
FORWARD(31)
FORWARD(32)
FORWARD(33)
FORWARD(34)
FORWARD(35)
FORWARD(36)
FORWARD(37)
FORWARD(38)
FORWARD(39)
FORWARD(40)
FORWARD(41)
FORWARD(42)
FORWARD(43)
FORWARD(44)
FORWARD(45)
FORWARD(46)
FORWARD(47)
FORWARD(48)
FORWARD(49)
FORWARD(50)
FORWARD(51)
FORWARD(52)
FORWARD(53)
FORWARD(54)
FORWARD(55)
FORWARD(56)
FORWARD(57)
FORWARD(58)
FORWARD(59)
FORWARD(60)
FORWARD(61)
FORWARD(62)
FORWARD(63)
FORWARD(64)
FORWARD(65)
FORWARD(66)
FORWARD(67)
FORWARD(68)
FORWARD(69)
FORWARD(70)
FORWARD(71)
FORWARD(72)
FORWARD(73)
FORWARD(74)
FORWARD(75)
FORWARD(76)
FORWARD(77)
FORWARD(78)
FORWARD(79)
FORWARD(80)
FORWARD(81)
FORWARD(82)
FORWARD(83)
FORWARD(84)
FORWARD(85)
FORWARD(86)
FORWARD(87)
FORWARD(88)
FORWARD(89)
FORWARD(90)
FORWARD(91)
FORWARD(92)
FORWARD(93)
FORWARD(94)
FORWARD(95)
FORWARD(96)
FORWARD(97)
FORWARD(98)
FORWARD(99)
FORWARD(100)
FORWARD(101)
FORWARD(102)
FORWARD(103)
FORWARD(104)
FORWARD(105)
FORWARD(106)
FORWARD(107)
FORWARD(108)
FORWARD(109)
FORWARD(110)
FORWARD(111)
FORWARD(112)
FORWARD(113)
FORWARD(114)
FORWARD(115)
FORWARD(116)
FORWARD(117)
FORWARD(118)
FORWARD(119)
FORWARD(120)
FORWARD(121)
FORWARD(122)
FORWARD(123)
FORWARD(124)
FORWARD(125)
FORWARD(126)
FORWARD(127)
FORWARD(128)
FORWARD(129)
FORWARD(130)
FORWARD(131)
FORWARD(132)
FORWARD(133)
FORWARD(134)
FORWARD(135)
FORWARD(136)
FORWARD(137)
FORWARD(138)
FORWARD(139)
FORWARD(140)
FORWARD(141)
FORWARD(142)
FORWARD(143)
FORWARD(144)
FORWARD(145)
FORWARD(146)
FORWARD(147)
FORWARD(148)
FORWARD(149)
FORWARD(150)
FORWARD(151)
FORWARD(152)
FORWARD(153)
FORWARD(154)
FORWARD(155)
FORWARD(156)
FORWARD(157)
FORWARD(158)
FORWARD(159)
FORWARD(160)
FORWARD(161)
FORWARD(162)
FORWARD(163)
FORWARD(164)
FORWARD(165)
FORWARD(166)
FORWARD(167)
FORWARD(168)
FORWARD(169)
FORWARD(170)
FORWARD(171)
FORWARD(172)
FORWARD(173)
FORWARD(174)
FORWARD(175)
FORWARD(176)
FORWARD(177)
FORWARD(178)
FORWARD(179)
FORWARD(180)
FORWARD(181)
FORWARD(182)
FORWARD(183)
FORWARD(184)
FORWARD(185)
FORWARD(186)
FORWARD(187)
FORWARD(188)
FORWARD(189)
FORWARD(190)
FORWARD(191)

BOOL WINAPI DllMain(HINSTANCE module, DWORD reason, LPVOID reserved) {
    wchar_t path[MAX_PATH];
    HMODULE real_winmm;
    DWORD length, index;
    const wchar_t dll_name[] = L"\\winmm.dll";
    const wchar_t log_name[] = L"tc_sbx_patch.log";
    (void)reserved;
    if (reason == DLL_PROCESS_DETACH) {
        if (log_file != INVALID_HANDLE_VALUE) {
            pvp_on_process_detach(reserved != NULL);
            FlushFileBuffers(log_file);
        }
        return TRUE;
    }
    if (reason != DLL_PROCESS_ATTACH) return TRUE;
    DisableThreadLibraryCalls(module);

    length = GetSystemDirectoryW(path, MAX_PATH);
    if (!length || length + 11 >= MAX_PATH) return FALSE;
    for (index = 0; index < 11; ++index) path[length + index] = dll_name[index];
    real_winmm = LoadLibraryW(path);
    if (!real_winmm) return FALSE;

    for (index = 0; index < WINMM_EXPORT_COUNT; ++index) {
        winmm_exports[index] = GetProcAddress(real_winmm, winmm_names[index]);
    }

    if (!supported_game()) return TRUE;

    length = GetModuleFileNameW(NULL, path, MAX_PATH);
    while (length && path[length - 1] != L'\\') --length;
    if (length + 32 < MAX_PATH) {
        wchar_t log_path[MAX_PATH];
        char env_port[16];
        DWORD port_len = GetEnvironmentVariableA("SBX_PVP_PORT", env_port, sizeof(env_port));
        BOOL use_port_suffix = FALSE;
        if (port_len > 0 && port_len <= 6) {
            const char def_port[] = "27841";
            DWORD k;
            use_port_suffix = (port_len != 5);
            if (!use_port_suffix) {
                for (k = 0; k < 5; ++k) {
                    if (env_port[k] != def_port[k]) { use_port_suffix = TRUE; break; }
                }
            }
        }
        for (index = 0; index < length; ++index) log_path[index] = path[index];
        if (use_port_suffix) {
            const wchar_t prefix[] = L"tc_sbx_patch_";
            const wchar_t suffix[] = L".log";
            DWORD pos = length, k;
            for (k = 0; prefix[k]; ++k) log_path[pos++] = prefix[k];
            for (k = 0; k < port_len; ++k) {
                char c = env_port[k];
                if (c >= '0' && c <= '9') log_path[pos++] = (wchar_t)c;
            }
            for (k = 0; suffix[k]; ++k) log_path[pos++] = suffix[k];
            log_path[pos] = 0;
        } else {
            for (index = 0; index < 17; ++index) log_path[length + index] = log_name[index];
        }
        log_file = CreateFileW(log_path, GENERIC_WRITE, FILE_SHARE_READ | FILE_SHARE_WRITE, NULL, CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, NULL);
    }

    {
        char env_pvp_only[16];
        BOOL pvp_only = (GetEnvironmentVariableA("SBX_PVP_ONLY", env_pvp_only, sizeof(env_pvp_only)) > 0 &&
                         env_pvp_only[0] != '0');
        BOOL has_en = dir_has_english_patch(path, length);

        if (has_en && !pvp_only) {
            log_text("TC SBX winmm.dll loaded (EN 1.19 patch + GekkoNet PvP mod).\r\n");
            if (!install_engine_patches(log_text, log_hex)) {
                log_text("ERROR: install_engine_patches failed!\r\n");
            }
        } else {
            log_text("TC SBX winmm.dll loaded (Japanese Original 1.19 / PvP-only mode - EN text patch skipped).\r\n");
        }
    }
    if (!install_pvp_mod(log_text, log_hex)) {
        log_text("WARNING: install_pvp_mod failed!\r\n");
    }
    return TRUE;
}
