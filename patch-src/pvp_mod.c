#include "pvp_mod.h"
#include "pvp_hud.h"

/* ============================================================================
 * SBXtream PC Networked PvP (GekkoNet UDP) + Local Hotseat + Custom Rules
 *
 * Target binary: SBXtream.exe v1.19 (TimeDateStamp=0x51caac26, Size=0x450000)
 * CRT-free (/NODEFAULTLIB), dynamically loads ws2_32.dll and GekkoNet.dll.
 *
 * Localhost IPC protocol (127.0.0.1:<port>, default 27841 or SBX_PVP_PORT):
 *   Lobby -> DLL:
 *     PING
 *     RESET
 *     ARM <mode> <seed> <stage> <bgm> <time_val>
 *         <p1_hp> <p2_hp> <p1_ep> <p2_ep>
 *         <damage_area> <no_union> <god_border> <by_ex_gauge>
 *         <atk_per> <unison_per> <assist_per> <rumble_per> <ex_per>
 *         <stun_frame> <move_speed> <shield_break> <ex_off_atk> <ex_def_atk>
 *     ROSTER <side> <count> <hex_cp932_0> ...
 *     GEKKO <local_udp_port> <remote_ip_port> <input_delay> <disconnect_ms>
 *     SET_DELAY <frames>
 *     LAUNCH
 *     NET_TURN <seq> <cmd> <leader_idx> <target_idx>   (legacy/mock fallback)
 *     NET_RUMBLE <seq> <leader_idx>                    (legacy/mock fallback)
 *     NET_EX <seq> <ex_key> <trigger_frame>            (legacy/mock fallback)
 *     ABORT
 *   DLL -> Lobby:
 *     HELLO <pid> <port>
 *     PONG <pid> <battle_state> <pvp_mode>
 *     ARMED <mode> <seed>
 *     BATTLE_START <mode> <p1_hp> <p2_hp> <p1_ep> <p2_ep>
 *     NET_STATS <conn> <sync_cur> <sync_max> <ping_ms> <avg_x10> <jit_x10>
 *               <delay_f> <ahead_x10> <stalls> <kb_tx_x10> <kb_rx_x10> <desync>
 *     LOCAL_TURN / WAIT_TURN / LOCAL_RUMBLE / LOCAL_EX
 *     BATTLE_END <winner> <p1_hp> <p2_hp> <p1_ep> <p2_ep>
 * ============================================================================ */

/* ---------- PvP Mode Enum ---------- */

#define PVP_OFF           0
#define PVP_LOCAL_HOTSEAT 1
#define PVP_NET_HOST      2
#define PVP_NET_GUEST     3
#define PVP_REPLAY        4
#define PVP_VS_CPU        5

#define REP_MAX_TURNS     512
#define REP_MAX_RUMBLES   128
#define REP_MAX_EX        256

#define MAX_ROSTER_SLOTS  5
#define MAX_CHARA_NAME    64
#define MAX_BGM_KEY       32
#define MAX_CUSTOM_BGMS   64
#define IPC_LINE_MAX      1024
#define IPC_OUT_QUEUE     64

/* ---------- Verified SBXtream.exe v1.19 Addresses ---------- */

#define ADDR_MUTEX_JNE        0x00461B66u
#define ADDR_WINMAIN_PAUSE    0x00461F57u
#define ADDR_WINMAIN_TICK     0x00461F71u
#define ADDR_RNG_MOD          0x00462140u
#define ADDR_DIRECT_RAND_CALL 0x0049ABD5u
#define ADDR_CRT_RAND         0x004FEF58u
#define ADDR_MAIN_IS_BTL_CALL 0x00418ECFu
#define ADDR_MAIN_BTL_CALL    0x00418EEAu
#define ADDR_CHAR_SELECT_CALL 0x00419086u
#define ADDR_STAGE_SELECT_CALL 0x004190BCu
#define ADDR_VSCPU_SETUP_CALL 0x004BC2DCu
#define ADDR_VSCPU_INIT_CALL  0x004BC2ECu
#define ADDR_CMD_UI_DTOR_CALL 0x004C65B0u
#define ADDR_EX_GATE1_CALL    0x004C6E0Cu
#define ADDR_EX_UPDATE_CALL   0x004C6EDBu
#define ADDR_EX_GATE2_CALL    0x004C6F4Du
#define ADDR_UNIT_LOAD_TGT    0x004A95EFu
#define ADDR_BG_ART_CREATE    0x004A92EEu
#define ADDR_BG_LAYOUT_LOAD   0x004A9450u
#define ADDR_BG_LAYOUT_TICK   0x004A99DEu
#define ADDR_LOAD_SCREEN_CALL 0x004C54B6u
#define ADDR_HP0_INIT_CALL     0x004B721Du
#define ADDR_HP1_INIT_CALL     0x004B726Du
#define ADDR_STUN0_INIT_CALL   0x004B72B6u
#define ADDR_STUN1_INIT_CALL   0x004B7300u
#define ADDR_EX_INIT_CALL      0x004B737Eu
#define ADDR_CHIP_INIT_CALL    0x004B73D8u
#define ADDR_LOAD_DONE_CALL    0x004C552Du
#define ADDR_RMB_BANNER1       0x004C7342u
#define ADDR_RMB_BANNER2       0x004C73C0u
#define ADDR_RMB_BANNER3       0x004C73D5u
#define ADDR_RMB_BANNER4       0x004C73FEu
#define ADDR_RESULT_CHARA_CALL 0x004C8C9Au
#define ADDR_RESULT_INIT_CALL  0x004C8D39u
#define ADDR_TGT_SEL_INIT     0x004D7E26u
#define ADDR_ENDSCENE_HOOK    0x0044D030u

/* Engine functions called directly for deterministic remote commits */
#define FN_CHECK_WIN_PAUSE    0x004056D0u
#define FN_ENGINE_PAUSE_ANIM  0x00466830u
#define FN_CLOCK_SET_PAUSED   0x00490970u
#define FN_GET_FRAME_DT       0x00490910u
#define FN_IS_BTL_ACTIVE      0x004C4390u
#define FN_BTL_UPDATE         0x004C5400u
#define FN_START_VSCPU_BTL    0x004BC2B0u
#define FN_CHAR_SELECT_TICK   0x004E6F00u
#define FN_CHAR_SELECT_FREE   0x004E6ED0u
#define FN_STAGE_SELECT_TICK  0x004E8D10u
#define FN_STAGE_SELECT_FREE  0x004E90C0u
#define FN_PRE_BTL_CLEAR1     0x004889D0u
#define FN_PRE_BTL_CLEAR2     0x00488630u
#define FN_BTL_SETUP          0x004ACB10u
#define FN_BTL_INIT1          0x004C4230u
#define FN_GET_ACTIVE_SIDE    0x004DC870u
#define FN_EX_WIN_UPDATE      0x0049F140u
#define FN_CMD_UI_DTOR        0x004D8CD0u
#define FN_CMD_UI_ON_CLICK    0x004D8E10u
#define FN_CMD_UI_UPDATE      0x004D92D0u
#define FN_CMD_UI_GET_STATE   0x004D6CC0u
#define FN_CMD_UI_SET_STATE   0x004D6CA0u
#define FN_CMD_UI_OPEN_LEADER 0x004D7BF0u
#define FN_OP_DELETE          0x004FDE62u
#define FN_GET_ACT_UNIT       0x004A7100u
#define FN_GET_TARGET_UNIT    0x004A72A0u
#define FN_UNIT_SET_ACTION    0x004A7210u
#define FN_UNIT_SET_LEADER    0x004A6AC0u
#define FN_UNIT_SET_TARGET    0x004A7230u
#define FN_UNIT_PREP_ATK      0x004982A0u
#define FN_UNIT_GET_ATK_FLAG  0x00498260u
#define FN_UNIT_FINALIZE_RMB  0x00497E00u
#define FN_BTL_CLEAR_QUEUE    0x004DC3B0u
#define FN_BTL_PUSH_QUEUE     0x004DC3F0u
#define FN_BTL_ANIM_TICK      0x004DCB40u
#define FN_GET_STAGE_PARAM    0x004A5FD0u
#define FN_LOAD_EPA           0x0045BC40u
#define FN_FREE_EPA           0x0045BB80u
#define FN_BLIT_SURFACE       0x00449BE0u
#define FN_UPLOAD_SURFACE     0x00445090u
#define FN_BUILD_TGT_TEXTURE  0x004CBF00u
#define FN_PANEL_SET_TGT_CNT  0x004CF210u
#define FN_PANEL_ADD_UNIT     0x004D71B0u
#define FN_TGT_SEL_INIT       0x004D6570u
#define FN_D3D_UNBIND_TEX     0x0042DEE0u
#define FN_BGM_LOAD           0x00480DC0u
#define FN_BGM_STOP           0x00480E30u
#define FN_BGM_START          0x00480E90u
#define FN_GET_BGM_NAME_BY_ID 0x004022F0u
#define FN_LOAD_SCREEN_INIT   0x004A23F0u
#define FN_BG_ART_CREATE      0x0049D280u
#define FN_BG_ART_SET_POS     0x0049D1A0u
#define FN_BG_LAYOUT          0x0049D6E0u
#define FN_HUD_HP_INIT        0x004BF100u
#define FN_HUD_STUN_INIT      0x004C3AC0u
#define FN_HUD_EX_INIT        0x004BE490u
#define FN_HUD_CHIP_INIT      0x00499910u
#define FN_IS_LOAD_DONE       0x004C46E0u
#define FN_PLAY_BANNER        0x004A42B0u
#define FN_RESULT_CHARA_INIT  0x004C48C0u
#define FN_RESULT_INIT        0x004CAD70u
#define FN_GET_SIDE_HP        0x004A6400u
#define FN_GET_SIDE_EX        0x004A6500u
#define FN_GET_SIDE_SCORE_HI  0x004A68E0u
#define FN_GET_SIDE_SCORE_LO  0x004A68F0u

/* Engine globals */
#define GLOB_D3D9_DEVICE      ((void *volatile *)0x005E644Cu)
#define GLOB_MAIN_STATE       ((volatile DWORD *)0x005E5EE0u)
#define GLOB_VSCPU_OUTFLAG    ((DWORD *)0x005E5EC8u)
#define GLOB_BATTLE_STATE     ((volatile DWORD *)0x005C3370u)
#define GLOB_MANUAL_ENEMY     ((volatile BYTE  *)0x0083A286u)
#define GLOB_CMD_UI           ((void *volatile *)0x0083A2CCu)
#define GLOB_CMD_PANEL        ((BYTE *const *)0x0083C254u)
#define GLOB_BATTLE_ATLAS     ((BYTE *const *)0x00839128u)
#define GLOB_CHARA_NAME_EPA   ((const char *const *)0x005ABB04u)
#define GLOB_NAME_RECTS_PP    ((const int *const *const *)0x005B1F04u)
#define GLOB_FRIEND_CHARA_CNT ((DWORD *)0x00818804u)
#define GLOB_ENEMY_CHARA_CNT  ((DWORD *)0x00818808u)
#define GLOB_FRIEND_UNIT_CNT  ((const DWORD *)0x0081880Cu)
#define GLOB_ENEMY_UNIT_CNT   ((const DWORD *)0x00818810u)
#define GLOB_FRIEND_UNITS     ((void *const *)0x00806994u)
#define GLOB_ENEMY_UNITS      ((void *const *)0x008069BCu)
#define GLOB_FRIEND_CHARAS    ((void **)0x008069E4u)
#define GLOB_ENEMY_CHARAS     ((void **)0x00806A0Cu)
#define GLOB_EX_WINDOW        ((void *volatile *)0x0083A280u)
#define GLOB_BTL_CLICK_SKIP   ((volatile BYTE  *)0x0083A284u)
#define GLOB_LOADER_TID       ((const volatile DWORD *)0x0083A28Cu)
#define GLOB_EX_KEY           ((volatile DWORD *)0x0083A29Cu)
#define GLOB_EX_TRIGGERED     ((volatile BYTE  *)0x0083C10Cu)
#define GLOB_LOADER_HANDLE    ((void *const volatile *)0x0083C118u)
#define GLOB_BATTLE_SPEED     ((volatile DWORD *)0x007F1EE0u)
#define GLOB_OPTION_FLAGS     ((volatile DWORD *)0x007EFE74u)
#define GLOB_STAGE_DATA       ((BYTE *)0x008187D8u)
#define GLOB_SETTING_DATA     ((BYTE *)0x00806AA0u)
#define GLOB_VSCPU_SLOTS      ((BYTE *)0x008420B0u)
#define GLOB_VSCPU_NAMES      ((char *)0x008420B4u)
#define GLOB_VSCPU_COUNTS     ((DWORD *)0x00842AF0u)
#define GLOB_VSCPU_STAGE      ((DWORD *)0x00842B08u)
#define GLOB_VSCPU_BGM        ((DWORD *)0x00842B0Cu)
#define GLOB_VSCPU_TIME       ((DWORD *)0x00842B10u)
#define GLOB_VSCPU_STAGE_TBL  ((const char **)0x005CD65Cu)
#define GLOB_VSCPU_BGM_TBL    ((const char *const *)0x005CD670u)
#define GLOB_BGM_READY        ((const DWORD *)0x007EE10Cu)
#define GLOB_SCRIPT_BGM_ID    ((const DWORD *)0x007F3E38u)
#define GLOB_SCRIPT_BGM_TBL   ((void *const *)0x005E5F14u)
#define GLOB_PAUSE_INACTIVE   ((volatile BYTE *)0x007F79C0u)
#define GLOB_WIN_WAS_PAUSED   ((volatile BYTE *)0x005E5F1Cu)
#define GLOB_CLOCK_PAUSED     ((volatile BYTE *)0x00805FBCu)

/* ---------- Minimal CRT-free helpers ---------- */

static void (*g_log)(const char *);
static void (*g_log_hex)(const char *, DWORD);

static void pvp_zero(void *dst, DWORD n) {
    volatile BYTE *d = (volatile BYTE *)dst;
    DWORD i;
    for (i = 0; i < n; ++i) d[i] = 0;
}

static void pvp_copy(void *dst, const void *src, DWORD n) {
    volatile BYTE *d = (volatile BYTE *)dst;
    const BYTE *s = (const BYTE *)src;
    DWORD i;
    for (i = 0; i < n; ++i) d[i] = s[i];
}

static DWORD pvp_strlen(const char *s) {
    DWORD n = 0;
    while (s[n]) ++n;
    return n;
}

static BOOL pvp_streq(const char *a, const char *b) {
    while (*a && *b) {
        if (*a != *b) return FALSE;
        ++a; ++b;
    }
    return *a == 0 && *b == 0;
}

static BOOL pvp_write_mem(void *addr, const void *bytes, DWORD count) {
    DWORD old_prot, ignored;
    if (!VirtualProtect(addr, count, PAGE_EXECUTE_READWRITE, &old_prot)) return FALSE;
    pvp_copy(addr, bytes, count);
    FlushInstructionCache(GetCurrentProcess(), addr, count);
    VirtualProtect(addr, count, old_prot, &ignored);
    return TRUE;
}

static BOOL pvp_patch_rel32_call(BYTE *call_site, void *detour) {
    BYTE patch[5];
    if (call_site[0] != 0xE8) return FALSE;
    patch[0] = 0xE8;
    *(INT32 *)(patch + 1) = (INT32)((BYTE *)detour - (call_site + 5));
    return pvp_write_mem(call_site, patch, 5);
}

static void *pvp_hook_fn(BYTE *target, void *detour, DWORD stolen_len) {
    BYTE *tramp = (BYTE *)VirtualAlloc(NULL, stolen_len + 5, MEM_RESERVE | MEM_COMMIT, PAGE_EXECUTE_READWRITE);
    BYTE jmp_patch[16];
    DWORD i;
    if (!tramp || stolen_len < 5 || stolen_len > 16) return NULL;
    pvp_copy(tramp, target, stolen_len);
    tramp[stolen_len] = 0xE9;
    *(INT32 *)(tramp + stolen_len + 1) = (INT32)((target + stolen_len) - (tramp + stolen_len + 5));
    FlushInstructionCache(GetCurrentProcess(), tramp, stolen_len + 5);

    jmp_patch[0] = 0xE9;
    *(INT32 *)(jmp_patch + 1) = (INT32)((BYTE *)detour - (target + 5));
    for (i = 5; i < stolen_len; ++i) jmp_patch[i] = 0x90;
    if (!pvp_write_mem(target, jmp_patch, stolen_len)) return NULL;
    return tramp;
}

static BOOL pvp_match_bytes(const BYTE *addr, const BYTE *sig, DWORD len) {
    DWORD i;
    for (i = 0; i < len; ++i) {
        if (addr[i] != sig[i]) return FALSE;
    }
    return TRUE;
}

/* Simple integer formatting / parsing without CRT */
static int pvp_fmt_int(char *buf, int cap, INT32 v) {
    char tmp[16];
    int n = 0, out = 0;
    DWORD u;
    if (cap <= 1) return 0;
    if (v < 0) {
        buf[out++] = '-';
        u = (DWORD)(0 - (DWORD)v);
    } else {
        u = (DWORD)v;
    }
    if (u == 0) {
        tmp[n++] = '0';
    } else {
        while (u > 0 && n < 15) {
            tmp[n++] = (char)('0' + (u % 10));
            u /= 10;
        }
    }
    while (n > 0 && out < cap - 1) buf[out++] = tmp[--n];
    buf[out] = 0;
    return out;
}

static int pvp_fmt_uint(char *buf, int cap, DWORD u) {
    char tmp[16];
    int n = 0, out = 0;
    if (cap <= 1) return 0;
    if (u == 0) {
        tmp[n++] = '0';
    } else {
        while (u > 0 && n < 15) {
            tmp[n++] = (char)('0' + (u % 10));
            u /= 10;
        }
    }
    while (n > 0 && out < cap - 1) buf[out++] = tmp[--n];
    buf[out] = 0;
    return out;
}

static int pvp_fmt_hex(char *buf, int cap, DWORD u) {
    int i, out = 0;
    if (cap < 9) return 0;
    for (i = 0; i < 8; ++i) {
        buf[out++] = "0123456789abcdef"[(u >> ((7 - i) * 4)) & 15];
    }
    buf[out] = 0;
    return out;
}

static int pvp_append_str(char *dst, int pos, int cap, const char *s) {
    while (*s && pos < cap - 1) dst[pos++] = *s++;
    dst[pos] = 0;
    return pos;
}

static int pvp_append_int(char *dst, int pos, int cap, INT32 v) {
    char tmp[16];
    pvp_fmt_int(tmp, sizeof(tmp), v);
    return pvp_append_str(dst, pos, cap, tmp);
}

static int pvp_append_uint(char *dst, int pos, int cap, DWORD u) {
    char tmp[16];
    pvp_fmt_uint(tmp, sizeof(tmp), u);
    return pvp_append_str(dst, pos, cap, tmp);
}

static int pvp_append_hex(char *dst, int pos, int cap, DWORD u) {
    char tmp[16];
    pvp_fmt_hex(tmp, sizeof(tmp), u);
    return pvp_append_str(dst, pos, cap, tmp);
}

static const char *pvp_next_tok(const char *p, char *tok, int cap) {
    int n = 0;
    while (*p == ' ' || *p == '\t' || *p == '\r' || *p == '\n') ++p;
    if (!*p) { tok[0] = 0; return NULL; }
    while (*p && *p != ' ' && *p != '\t' && *p != '\r' && *p != '\n') {
        if (n < cap - 1) tok[n++] = *p;
        ++p;
    }
    tok[n] = 0;
    return p;
}

static INT32 pvp_parse_int(const char *s) {
    INT32 sign = 1;
    DWORD v = 0;
    if (*s == '-') { sign = -1; ++s; }
    while (*s >= '0' && *s <= '9') {
        v = v * 10 + (DWORD)(*s - '0');
        ++s;
    }
    return sign < 0 ? -(INT32)v : (INT32)v;
}

static DWORD pvp_parse_uint(const char *s) {
    DWORD v = 0;
    while (*s >= '0' && *s <= '9') {
        v = v * 10 + (DWORD)(*s - '0');
        ++s;
    }
    return v;
}

static int pvp_hex_val(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return 10 + (c - 'a');
    if (c >= 'A' && c <= 'F') return 10 + (c - 'A');
    return -1;
}

static int pvp_decode_hex(const char *hex, char *out, int cap) {
    int n = 0;
    while (hex[0] && hex[1] && n < cap - 1) {
        int hi = pvp_hex_val(hex[0]);
        int lo = pvp_hex_val(hex[1]);
        if (hi < 0 || lo < 0) break;
        out[n++] = (char)((hi << 4) | lo);
        hex += 2;
    }
    out[n] = 0;
    return n;
}

/* CRT-free IEEE-754 float -> tenths integer (never emits __ftol2_sse) */
static int pvp_float_to_tenths(float f) {
    union { float f; DWORD u; } conv;
    DWORD sign, exp_raw, frac, mant, q8, val;
    int exp;
    conv.f = f;
    sign = conv.u >> 31;
    exp_raw = (conv.u >> 23) & 0xFFu;
    frac = conv.u & 0x7FFFFFu;
    if (exp_raw == 0 || exp_raw == 0xFFu) return 0;
    exp = (int)exp_raw - 127;
    if (exp < -8) return 0;
    if (exp > 20) return sign ? -99999 : 99999;
    mant = (1u << 23) | frac;
    if (exp >= 15) {
        q8 = mant << (exp - 15);
    } else {
        q8 = mant >> (15 - exp);
    }
    val = (q8 * 10u + 128u) >> 8;
    return sign ? -(int)val : (int)val;
}

/* ---------- Dynamic Winsock2 Definitions (zero static link dep) ---------- */

typedef UINT_PTR PVP_SOCKET;
#define PVP_INVALID_SOCKET ((PVP_SOCKET)(~0u))
#define PVP_SOCKET_ERROR   (-1)
#define PVP_AF_INET        2
#define PVP_SOCK_STREAM    1
#define PVP_IPPROTO_TCP    6
#define PVP_SOL_SOCKET     0xFFFF
#define PVP_SO_REUSEADDR   0x0004
#define PVP_TCP_NODELAY    0x0001
#define PVP_FIONBIO        0x8004667Eu

typedef struct {
    WORD wVersion;
    WORD wHighVersion;
    char szDescription[257];
    char szSystemStatus[129];
    WORD iMaxSockets;
    WORD iMaxUdpDg;
    char *lpVendorInfo;
} PVP_WSADATA;

typedef struct {
    short sin_family;
    WORD  sin_port;
    DWORD sin_addr;
    char  sin_zero[8];
} PVP_SOCKADDR_IN;

typedef int        (WINAPI *fn_WSAStartup)(WORD, PVP_WSADATA *);
typedef PVP_SOCKET (WINAPI *fn_socket)(int, int, int);
typedef int        (WINAPI *fn_setsockopt)(PVP_SOCKET, int, int, const char *, int);
typedef int        (WINAPI *fn_bind)(PVP_SOCKET, const void *, int);
typedef int        (WINAPI *fn_listen)(PVP_SOCKET, int);
typedef PVP_SOCKET (WINAPI *fn_accept)(PVP_SOCKET, void *, int *);
typedef int        (WINAPI *fn_recv)(PVP_SOCKET, char *, int, int);
typedef int        (WINAPI *fn_send)(PVP_SOCKET, const char *, int, int);
typedef int        (WINAPI *fn_closesocket)(PVP_SOCKET);
typedef int        (WINAPI *fn_ioctlsocket)(PVP_SOCKET, long, DWORD *);
typedef WORD       (WINAPI *fn_htons)(WORD);

static struct {
    BOOL           loaded;
    fn_WSAStartup  WSAStartup;
    fn_socket      socket;
    fn_setsockopt  setsockopt;
    fn_bind        bind;
    fn_listen      listen;
    fn_accept      accept;
    fn_recv        recv;
    fn_send        send;
    fn_closesocket closesocket;
    fn_ioctlsocket ioctlsocket;
    fn_htons       htons;
} g_ws;

static BOOL load_winsock(void) {
    HMODULE mod;
    PVP_WSADATA wsa;
    if (g_ws.loaded) return TRUE;
    mod = LoadLibraryA("ws2_32.dll");
    if (!mod) return FALSE;
    g_ws.WSAStartup  = (fn_WSAStartup)GetProcAddress(mod, "WSAStartup");
    g_ws.socket      = (fn_socket)GetProcAddress(mod, "socket");
    g_ws.setsockopt  = (fn_setsockopt)GetProcAddress(mod, "setsockopt");
    g_ws.bind        = (fn_bind)GetProcAddress(mod, "bind");
    g_ws.listen      = (fn_listen)GetProcAddress(mod, "listen");
    g_ws.accept      = (fn_accept)GetProcAddress(mod, "accept");
    g_ws.recv        = (fn_recv)GetProcAddress(mod, "recv");
    g_ws.send        = (fn_send)GetProcAddress(mod, "send");
    g_ws.closesocket = (fn_closesocket)GetProcAddress(mod, "closesocket");
    g_ws.ioctlsocket = (fn_ioctlsocket)GetProcAddress(mod, "ioctlsocket");
    g_ws.htons       = (fn_htons)GetProcAddress(mod, "htons");
    if (!g_ws.WSAStartup || !g_ws.socket || !g_ws.bind || !g_ws.listen ||
        !g_ws.accept || !g_ws.recv || !g_ws.send || !g_ws.closesocket || !g_ws.htons) {
        return FALSE;
    }
    if (g_ws.WSAStartup(0x0202, &wsa) != 0) return FALSE;
    g_ws.loaded = TRUE;
    return TRUE;
}

/* ---------- Match Configuration & Lockstep State ---------- */

typedef struct {
    int   mode;          /* PVP_OFF / LOCAL_HOTSEAT / NET_HOST / NET_GUEST */
    DWORD seed;
    int   stage;         /* -1 = keep in-game, 0..3 = VSCPU01..VSCPU04 */
    int   bgm;           /* -1 = keep in-game, 0..27 */
    int   time_val;      /* -1 = keep, 0..3 = preset idx, >3 = custom maxframe */
    int   p1_hp;         /* 0 = default, >0 = exact HP */
    int   p2_hp;
    int   p1_ep;         /* -1 = default, 0..300 */
    int   p2_ep;
    int   damage_area;   /* -1 = stage default, 0..2 */
    int   no_union;      /* 0/1 */
    int   god_border;    /* -1 = default, 0 = disable EX, >0 = custom */
    int   by_ex_gauge;   /* 0 = default, 1..4 */
    int   atk_per;       /* 0 = default (100), else symmetric % */
    int   unison_per;
    int   assist_per;
    int   rumble_per;
    int   ex_per;
    int   stun_frame;    /* 0 = default, >0 = override SettingData */
    int   move_speed;
    int   shield_break;
    int   ex_off_atk;
    int   ex_def_atk;
    int   cpu_difficulty; /* 0=Easy, 1=Normal, 2=Hard, 3=Very Hard (PVP_VS_CPU) */
    char  bgm_key[MAX_BGM_KEY]; /* optional explicit BGM.ini section or custom bgm/<key>.ogg/.wav */
    int   roster_count[2];
    char  roster[2][MAX_ROSTER_SLOTS][MAX_CHARA_NAME];
} PvpConfig;

typedef struct {
    BOOL  valid;
    DWORD seq;
    int   cmd;
    int   leader_idx;
    int   target_idx;
} NetTurnPkt;

typedef struct {
    BOOL  valid;
    DWORD seq;
    int   leader_idx;
} NetRumblePkt;

typedef struct {
    BOOL  valid;
    DWORD seq;
    DWORD ex_key;
    int   trigger_frame;
} NetExPkt;

static CRITICAL_SECTION g_lock;
static BOOL             g_lock_init = FALSE;
static BOOL             g_ipc_started = FALSE;
static WORD             g_ipc_port = 27841;
static PVP_SOCKET       g_ipc_client = PVP_INVALID_SOCKET;

/* Outgoing IPC queue (game thread -> IPC thread) */
static char  g_out_q[IPC_OUT_QUEUE][IPC_LINE_MAX];
static DWORD g_out_head = 0;
static DWORD g_out_tail = 0;

/* Armed config (set by Lobby) & live battle state */
static PvpConfig    g_cfg;
static BOOL         g_armed = FALSE;
static BOOL         g_allow_multi = FALSE;
static BOOL         g_pause_flag_saved = FALSE;
static BYTE         g_orig_pause_bit = 0;
static BOOL         g_unpause_fns_ok = FALSE;
static volatile BOOL g_pending_launch = FALSE;
static DWORD        g_winmain_frames = 0;
static int          g_pvp_mode = PVP_OFF;
static int          g_local_side = 0;
static BOOL         g_pvp_in_battle = FALSE;
static BOOL         g_net_aborted = FALSE;
static BOOL         g_battle_end_sent = FALSE;

/* Deterministic PRNG (main simulation thread + dedicated loader thread stream) */
static DWORD        g_rng_state = 0x1337C0DEu;
static DWORD        g_rng_calls = 0;
static BOOL         g_rng_seeded = FALSE;
static BOOL         g_in_sim_step = FALSE;
static DWORD        g_main_tid = 0;
static DWORD        g_load_rng_state = 0x5A3C96E1u;
static DWORD        g_load_rng_calls = 0;
static BOOL         g_load_rng_seeded = FALSE;
static BOOL         g_in_visual_only = FALSE;
static BOOL         g_btl_anim_tick_ok = FALSE;
static BOOL         g_cmd_ui_fns_ok = FALSE;
static BOOL         g_p2_win_result = FALSE;
static BOOL         g_p1_win_defeat = FALSE;
static BOOL         g_speed_saved = FALSE;
static DWORD        g_saved_battle_speed = 50u;
static DWORD        g_saved_option_flags = 0u;

/* Lockstep turn / rumble / EX state */
static DWORD        g_turn_seq = 0;
static BOOL         g_wait_turn_sent = FALSE;
static NetTurnPkt   g_net_turn;

static DWORD        g_rumble_seq = 0;
static int          g_rumble_phase = 0; /* 0=local pick, 1=wait remote */
static BOOL         g_guest_rumble_switched = FALSE;
static int          g_local_rumble_pick = 0;
static NetRumblePkt g_net_rumble;

static DWORD        g_ex_seq = 0;
static BOOL         g_ex_active = FALSE;
static int          g_ex_side = 0;
static BOOL         g_ex_sent = FALSE;
static BOOL         g_injecting_remote_ex = FALSE;
static NetExPkt     g_net_ex;

/* ---------- Dynamic GekkoNet.dll C ABI (HeatXD/GekkoNet) ---------- */

typedef struct GekkoSession GekkoSession;
typedef struct GekkoNetAdapter GekkoNetAdapter;

#define GEKKO_GAME_SESSION            0
#define GEKKO_LOCAL_PLAYER            0
#define GEKKO_REMOTE_PLAYER           1

#define GEKKO_EV_ADVANCE              0
#define GEKKO_EV_SAVE                 1
#define GEKKO_EV_LOAD                 2

#define GEKKO_SEV_PLAYER_SYNCING      0
#define GEKKO_SEV_PLAYER_CONNECTED    1
#define GEKKO_SEV_PLAYER_DISCONNECTED 2
#define GEKKO_SEV_SESSION_STARTED     3
#define GEKKO_SEV_DESYNC_DETECTED     6

typedef struct GekkoConfig {
    BYTE  num_players;
    BYTE  max_spectators;
    BYTE  max_input_prediction_window;
    DWORD spectator_delay;
    DWORD input_size;
    DWORD state_size;
    BYTE  limited_saving;
    BYTE  desync_detection;
    DWORD check_distance;
} GekkoConfig;

typedef struct GekkoNetAddress {
    void *data;
    DWORD size;
} GekkoNetAddress;

typedef struct GekkoGameEvent {
    int type;
    union {
        struct {
            int   frame;
            DWORD input_len;
            BYTE *inputs;
            BYTE  rolling_back;
            BYTE  running_ahead;
        } adv;
        struct {
            int    frame;
            BYTE   portable;
            DWORD *checksum;
            DWORD *state_len;
            BYTE  *state;
        } save;
        struct {
            int   frame;
            DWORD state_len;
            BYTE *state;
        } load;
    } data;
} GekkoGameEvent;

typedef struct GekkoSessionEvent {
    int type;
    union {
        struct {
            int  handle;
            BYTE current;
            BYTE max;
        } syncing;
        struct {
            int handle;
        } connected;
        struct {
            int handle;
        } disconnected;
        struct {
            int   frame;
            DWORD local_checksum;
            DWORD remote_checksum;
            int   remote_handle;
        } desynced;
    } data;
} GekkoSessionEvent;

typedef struct GekkoNetworkStats {
    float kb_sent;
    float kb_received;
    WORD  last_ping;
    float avg_ping;
    float jitter;
} GekkoNetworkStats;

typedef struct GekkoRollbackStats {
    DWORD total_count;
    DWORD last_frames;
    float avg_frames;
    DWORD max_frames;
    DWORD total_stalls;
} GekkoRollbackStats;

typedef BYTE (__cdecl *fn_gekko_create_t)(GekkoSession **, int);
typedef BYTE (__cdecl *fn_gekko_destroy_t)(GekkoSession **);
typedef void (__cdecl *fn_gekko_start_t)(GekkoSession *, GekkoConfig *);
typedef void (__cdecl *fn_gekko_net_adapter_set_t)(GekkoSession *, GekkoNetAdapter *);
typedef GekkoNetAdapter *(__cdecl *fn_gekko_default_adapter_t)(WORD);
typedef BYTE (__cdecl *fn_gekko_default_adapter_destroy_t)(void);
typedef int  (__cdecl *fn_gekko_add_actor_t)(GekkoSession *, int, GekkoNetAddress *);
typedef BYTE (__cdecl *fn_gekko_disconnect_actor_t)(GekkoSession *, int);
typedef void (__cdecl *fn_gekko_set_disconnect_timeout_t)(GekkoSession *, DWORD);
typedef void (__cdecl *fn_gekko_set_local_delay_t)(GekkoSession *, int, BYTE);
typedef void (__cdecl *fn_gekko_add_local_input_t)(GekkoSession *, int, void *);
typedef GekkoGameEvent **(__cdecl *fn_gekko_update_session_t)(GekkoSession *, int *);
typedef GekkoSessionEvent **(__cdecl *fn_gekko_session_events_t)(GekkoSession *, int *);
typedef float (__cdecl *fn_gekko_frames_ahead_t)(GekkoSession *);
typedef void (__cdecl *fn_gekko_network_stats_t)(GekkoSession *, int, GekkoNetworkStats *);
typedef void (__cdecl *fn_gekko_rollback_stats_t)(GekkoSession *, GekkoRollbackStats *);
typedef void (__cdecl *fn_gekko_network_poll_t)(GekkoSession *);
typedef void (__cdecl *fn_gekko_log_callback_t)(int, const char *);
typedef void (__cdecl *fn_gekko_set_log_callback_t)(fn_gekko_log_callback_t);

typedef SHORT (WINAPI *fn_get_async_key_state_t)(int);

static struct {
    HMODULE                             mod;
    fn_gekko_create_t                   create;
    fn_gekko_destroy_t                  destroy;
    fn_gekko_start_t                    start;
    fn_gekko_net_adapter_set_t          net_adapter_set;
    fn_gekko_default_adapter_t          default_adapter;
    fn_gekko_default_adapter_destroy_t  default_adapter_destroy;
    fn_gekko_add_actor_t                add_actor;
    fn_gekko_disconnect_actor_t         disconnect_actor;
    fn_gekko_set_disconnect_timeout_t   set_disconnect_timeout;
    fn_gekko_set_local_delay_t          set_local_delay;
    fn_gekko_add_local_input_t          add_local_input;
    fn_gekko_update_session_t           update_session;
    fn_gekko_session_events_t           session_events;
    fn_gekko_frames_ahead_t             frames_ahead;
    fn_gekko_network_stats_t            network_stats;
    fn_gekko_rollback_stats_t           rollback_stats;
    fn_gekko_network_poll_t             network_poll;
    fn_gekko_set_log_callback_t         set_log_callback;
    BOOL                                loaded;
} g_gk;

static fn_get_async_key_state_t g_get_async_key_state = NULL;

static void __cdecl gekko_log_bridge(int level, const char *message) {
    char line[600];
    int pos = 0;
    const char *tag = (level == 0) ? "ERR" : (level == 1) ? "WARN" : "INFO";
    if (!g_log || !message) return;
    pos = pvp_append_str(line, pos, sizeof(line), "GekkoNet[");
    pos = pvp_append_str(line, pos, sizeof(line), tag);
    pos = pvp_append_str(line, pos, sizeof(line), "]: ");
    pos = pvp_append_str(line, pos, sizeof(line), message);
    pos = pvp_append_str(line, pos, sizeof(line), "\r\n");
    g_log(line);
}

static BOOL load_gekkonet(void) {
    if (g_gk.loaded) return TRUE;
    g_gk.mod = LoadLibraryA("GekkoNet.dll");
    if (!g_gk.mod) {
        if (g_log) g_log("PvP: failed to load GekkoNet.dll; falling back to IPC relay.\r\n");
        return FALSE;
    }
    g_gk.create                  = (fn_gekko_create_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_create");
    g_gk.destroy                 = (fn_gekko_destroy_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_destroy");
    g_gk.start                   = (fn_gekko_start_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_start");
    g_gk.net_adapter_set         = (fn_gekko_net_adapter_set_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_net_adapter_set");
    g_gk.default_adapter         = (fn_gekko_default_adapter_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_default_adapter");
    g_gk.default_adapter_destroy = (fn_gekko_default_adapter_destroy_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_default_adapter_destroy");
    g_gk.add_actor               = (fn_gekko_add_actor_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_add_actor");
    g_gk.disconnect_actor        = (fn_gekko_disconnect_actor_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_disconnect_actor");
    g_gk.set_disconnect_timeout  = (fn_gekko_set_disconnect_timeout_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_set_disconnect_timeout");
    g_gk.set_local_delay         = (fn_gekko_set_local_delay_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_set_local_delay");
    g_gk.add_local_input         = (fn_gekko_add_local_input_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_add_local_input");
    g_gk.update_session          = (fn_gekko_update_session_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_update_session");
    g_gk.session_events          = (fn_gekko_session_events_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_session_events");
    g_gk.frames_ahead            = (fn_gekko_frames_ahead_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_frames_ahead");
    g_gk.network_stats           = (fn_gekko_network_stats_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_network_stats");
    g_gk.rollback_stats          = (fn_gekko_rollback_stats_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_rollback_stats");
    g_gk.network_poll            = (fn_gekko_network_poll_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_network_poll");
    g_gk.set_log_callback        = (fn_gekko_set_log_callback_t)(UINT_PTR)GetProcAddress(g_gk.mod, "gekko_set_log_callback");

    if (!g_gk.create || !g_gk.destroy || !g_gk.start || !g_gk.net_adapter_set ||
        !g_gk.default_adapter || !g_gk.default_adapter_destroy || !g_gk.add_actor ||
        !g_gk.set_local_delay || !g_gk.add_local_input || !g_gk.update_session ||
        !g_gk.session_events || !g_gk.network_stats || !g_gk.rollback_stats || !g_gk.network_poll) {
        if (g_log) g_log("PvP: GekkoNet.dll missing required exports.\r\n");
        return FALSE;
    }
    if (g_gk.set_log_callback) {
        g_gk.set_log_callback(gekko_log_bridge);
    }
    g_gk.loaded = TRUE;
    if (g_log) g_log("PvP: loaded GekkoNet.dll successfully.\r\n");
    return TRUE;
}

#define SBX_IN_NONE   0
#define SBX_IN_TURN   1
#define SBX_IN_RUMBLE 2
#define SBX_IN_EX     3
#define SBX_IN_ABORT  4

typedef struct SbxGekkoInput {
    BYTE  kind;
    BYTE  cmd;
    INT8  leader_idx;
    INT8  target_idx;
    DWORD seq;
    DWORD ex_key;
    INT32 ex_frame;
} SbxGekkoInput;

typedef struct GekkoPeerConfig {
    BOOL  enabled;
    WORD  local_udp_port;
    char  remote_addr[96];
    BYTE  input_delay;
    DWORD disconnect_ms;
} GekkoPeerConfig;

#define GEKKO_OUT_Q_SIZE 16

static GekkoPeerConfig g_gk_cfg;
static GekkoSession   *g_gk_session = NULL;
static BOOL            g_gk_active = FALSE;
static BOOL            g_gk_deferred_start = FALSE;
static BOOL            g_gk_started = FALSE;
static int             g_gk_local_handle = 0;
static int             g_gk_remote_handle = 1;
static BYTE            g_gk_delay = 2;
static int             g_gk_pending_delay = -1;
static BOOL            g_gk_hold_local_turn = FALSE;
static BOOL            g_gk_release_skip_tick = FALSE;
static BOOL            g_gk_hold_local_rumble = FALSE;
static BOOL            g_gk_ex_fire_valid = FALSE;
static DWORD           g_gk_ex_fire_key = 0;
static int             g_gk_frame = -1;
static DWORD           g_trace_prev_st = 0xFFFFFFFFu;
static DWORD           g_trace_st_count = 0;
static SbxGekkoInput   g_gk_out_q[GEKKO_OUT_Q_SIZE];
static DWORD           g_gk_out_head = 0;
static DWORD           g_gk_out_tail = 0;
static DWORD           g_gk_stats_tick = 0;
static BOOL            g_f9_prev = FALSE;
static BOOL            g_f10_prev = FALSE;
static BOOL            g_f7_prev = FALSE;
static BOOL            g_f8_prev = FALSE;
static PvpHudState     g_hud;

/* Live BGM selection & custom bgm/ cycling state */
static BOOL            g_bgm_fns_ok = FALSE;
static BOOL            g_bgm_stop_ok = FALSE;
static BOOL            g_bgm_name_fn_ok = FALSE;
static volatile BOOL   g_pending_bgm_switch = FALSE;
static char            g_pending_bgm_key[MAX_BGM_KEY];
static char            g_live_bgm_key[MAX_BGM_KEY];
static char            g_custom_bgm_keys[MAX_CUSTOM_BGMS][MAX_BGM_KEY];
static int             g_custom_bgm_count = 0;
static int             g_bgm_cycle_idx = 0;

/* Post-Match In-Game Overlay Menu (Quick Rematch / Title Screen / Exit Game) */
typedef HWND  (WINAPI *fn_GetForegroundWindow_t)(void);
typedef DWORD (WINAPI *fn_GetWindowThreadProcessId_t)(HWND, LPDWORD);
typedef BOOL  (WINAPI *fn_GetCursorPos_t)(LPPOINT);
typedef BOOL  (WINAPI *fn_ScreenToClient_t)(HWND, LPPOINT);
typedef BOOL  (WINAPI *fn_GetClientRect_t)(HWND, LPRECT);
typedef BOOL  (WINAPI *fn_PostMessageA_t)(HWND, UINT, WPARAM, LPARAM);

static struct {
    BOOL                         loaded;
    fn_GetForegroundWindow_t     GetForegroundWindow;
    fn_GetWindowThreadProcessId_t GetWindowThreadProcessId;
    fn_GetCursorPos_t            GetCursorPos;
    fn_ScreenToClient_t          ScreenToClient;
    fn_GetClientRect_t           GetClientRect;
    fn_PostMessageA_t            PostMessageA;
} g_u32;

static BOOL            g_post_menu_active = FALSE;
static DWORD           g_post_menu_frames = 0;
static int             g_last_winner = -1;
static int             g_last_battle_mode = PVP_OFF;
static BOOL            g_pm_up_prev = FALSE;
static BOOL            g_pm_down_prev = FALSE;
static BOOL            g_pm_ok_prev = FALSE;
static BOOL            g_pm_k1_prev = FALSE;
static BOOL            g_pm_k2_prev = FALSE;
static BOOL            g_pm_k3_prev = FALSE;
static BOOL            g_pm_esc_prev = FALSE;
static BOOL            g_pm_lmb_prev = FALSE;

/* Local Replay recording / playback state */
typedef struct {
    int   side;
    int   cmd;
    int   leader_idx;
    int   target_idx;
} RepTurn;

typedef struct {
    int   p1_leader;
    int   p2_leader;
} RepRumble;

typedef struct {
    int   side;
    DWORD ex_key;
    int   trigger_frame;
} RepEx;

static RepTurn   g_rep_turns[REP_MAX_TURNS];
static DWORD     g_rep_turn_count = 0;
static DWORD     g_rep_turn_pos = 0;
static RepRumble g_rep_rumbles[REP_MAX_RUMBLES];
static DWORD     g_rep_rumble_count = 0;
static DWORD     g_rep_rumble_pos = 0;
static RepEx     g_rep_ex[REP_MAX_EX];
static DWORD     g_rep_ex_count = 0;
static DWORD     g_rep_ex_pos = 0;

static DWORD     g_rec_turn_seq = 0;
static DWORD     g_rec_rumble_seq = 0;
static DWORD     g_rec_ex_seq = 0;
static DWORD     g_hotseat_prev_st = 0;
static int       g_hotseat_rmb_p1 = 0;
static int       g_hotseat_rmb_p2 = 0;

/* Target-nameplate texture cache (avoids redundant EPA reloads on same-side turns) */
static int          g_tgt_tex_count = 0;
static void        *g_tgt_tex_units[8];
static DWORD        g_tgt_tex_attrs[8];

/* ---------- Original Engine Function Pointers ---------- */

typedef int   (__cdecl *fn_check_win_pause_t)(HWND);
typedef DWORD (__cdecl *fn_rng_mod_t)(DWORD);
typedef int   (__cdecl *fn_crt_rand_t)(void);
typedef BYTE  (__cdecl *fn_is_btl_active_t)(void);
typedef DWORD (__cdecl *fn_btl_update_t)(int);
typedef BYTE  (__cdecl *fn_btl_setup_t)(const char *, DWORD, DWORD, DWORD);
typedef void  (__cdecl *fn_btl_init1_t)(DWORD, DWORD);
typedef int   (__cdecl *fn_get_active_side_t)(void);
typedef int   (__fastcall *fn_ex_win_update_t)(void *, void *, int);
typedef void  (__fastcall *fn_cmd_ui_dtor_t)(void *, void *);
typedef void  (__fastcall *fn_cmd_ui_on_click_t)(void *, void *);
typedef int   (__fastcall *fn_cmd_ui_update_t)(void *, void *, int);
typedef int   (__fastcall *fn_cmd_ui_get_state_t)(void *, void *);
typedef void  (__fastcall *fn_cmd_ui_set_state_t)(void *, void *, int);
typedef void  (__fastcall *fn_cmd_ui_open_leader_t)(void *, void *, int, int);
typedef void  (__cdecl *fn_op_delete_t)(void *);
typedef BYTE  (__cdecl *fn_get_unit_t)(int, void **, int);
typedef void  (__cdecl *fn_set_action_t)(int, DWORD);
typedef void  (__cdecl *fn_set_leader_t)(int, void *);
typedef void  (__cdecl *fn_set_target_t)(int, void *);
typedef void  (__fastcall *fn_unit_prep_atk_t)(void *, void *, int);
typedef DWORD (__fastcall *fn_unit_get_atk_flag_t)(void *, void *, int);
typedef void  (__fastcall *fn_unit_finalize_rmb_t)(void *, void *);
typedef void  (__cdecl *fn_btl_clear_queue_t)(void);
typedef void  (__cdecl *fn_btl_push_queue_t)(DWORD);
typedef DWORD (__cdecl *fn_get_stage_param_t)(int, int);
typedef void *(__cdecl *fn_load_epa_t)(const char *, int);
typedef void  (__cdecl *fn_free_epa_t)(void *);
typedef void  (__cdecl *fn_blit_surface_t)(void *, int, int, int, int, void *, int, int);
typedef void  (__cdecl *fn_upload_surface_t)(void *);
typedef void  (__cdecl *fn_build_tgt_tex_t)(int, void **);
typedef void  (__fastcall *fn_panel_set_tgt_cnt_t)(void *, void *, int);
typedef void  (__cdecl *fn_panel_add_unit_t)(void *);
typedef void  (__fastcall *fn_tgt_sel_init_t)(void *, void *, DWORD, DWORD);
typedef void  (__cdecl *fn_d3d_unbind_tex_t)(DWORD);
typedef void  (__cdecl *fn_bgm_load_t)(const char *, int);
typedef void  (__cdecl *fn_bgm_stop_t)(void);
typedef void  (__cdecl *fn_bgm_start_t)(void);
typedef const char *(__cdecl *fn_get_bgm_name_by_id_t)(DWORD);
typedef BYTE  (__cdecl *fn_load_screen_init_t)(BYTE *);
typedef void *(__cdecl *fn_bg_art_create_t)(const char *, const char *, const char *, const char *, int);
typedef void  (__fastcall *fn_bg_art_set_pos_t)(void *, void *, int, int);
typedef void  (__cdecl *fn_bg_layout_t)(int, DWORD);
typedef void  (__fastcall *fn_hud_bar_init_t)(void *, void *, DWORD, DWORD, DWORD);
typedef void  (__fastcall *fn_hud_chip_init_t)(void *, void *, DWORD, DWORD, DWORD, DWORD, DWORD, DWORD);
typedef BYTE  (__cdecl *fn_is_load_done_t)(void);
typedef void  (__cdecl *fn_play_banner_t)(DWORD, DWORD, DWORD);
typedef void  (__cdecl *fn_result_chara_init_t)(void);
typedef void  (__cdecl *fn_result_init_t)(DWORD, int, DWORD, DWORD, DWORD, DWORD);
typedef DWORD (__cdecl *fn_get_side_stat_t)(int);

static fn_rng_mod_t g_orig_rng_mod = NULL;
int _fltused = 0;

static BOOL gekko_session_start(void);

/* ---------- IPC Queue Helpers ---------- */

static void ipc_send_line(const char *line) {
    if (!g_lock_init) return;
    EnterCriticalSection(&g_lock);
    if (((g_out_tail + 1) % IPC_OUT_QUEUE) != g_out_head) {
        DWORD n = pvp_strlen(line);
        if (n > IPC_LINE_MAX - 2) n = IPC_LINE_MAX - 2;
        pvp_copy(g_out_q[g_out_tail], line, n);
        g_out_q[g_out_tail][n] = '\n';
        g_out_q[g_out_tail][n + 1] = 0;
        g_out_tail = (g_out_tail + 1) % IPC_OUT_QUEUE;
    }
    LeaveCriticalSection(&g_lock);
}

static DWORD read_live_side_hp(int side) {
    BYTE *obj = ((BYTE *const *)0x00838B28u)[side & 1];
    return obj ? *(DWORD *)(obj + 0x0C) : 0;
}

static DWORD read_live_side_ex(int side) {
    BYTE *obj = ((BYTE *const *)0x00838B54u)[side & 1];
    return obj ? *(DWORD *)(obj + 0x0C) : 0;
}

static DWORD compute_state_hash(void) {
    DWORD h = 0x811C9DC5u;
    DWORD vals[6];
    int i;
    vals[0] = read_live_side_hp(0);
    vals[1] = read_live_side_hp(1);
    vals[2] = read_live_side_ex(0);
    vals[3] = read_live_side_ex(1);
    vals[4] = g_rng_state;
    vals[5] = g_rng_calls;
    for (i = 0; i < 6; ++i) {
        h ^= vals[i];
        h *= 0x01000193u;
    }
    return h;
}

/* ---------- Deterministic PRNG ---------- */

static DWORD xorshift32_step(DWORD *state, DWORD *calls) {
    DWORD x = *state;
    if (x == 0) x = 0x1337C0DEu;
    x ^= x << 13;
    x ^= x >> 17;
    x ^= x << 5;
    *state = x;
    ++(*calls);
    return x;
}

static BOOL is_battle_loader_thread(DWORD tid) {
    if (g_in_visual_only) return FALSE;
    if (!g_pvp_in_battle || g_pvp_mode == PVP_OFF || !g_load_rng_seeded) return FALSE;
    if (tid == g_main_tid) return FALSE;
    if (*GLOB_LOADER_TID != 0 && tid == *GLOB_LOADER_TID) return TRUE;
    if (*GLOB_LOADER_HANDLE != NULL) return TRUE;
    return FALSE;
}

static DWORD __cdecl detour_rng_mod(DWORD n) {
    DWORD tid = GetCurrentThreadId();
    if (g_in_sim_step && g_rng_seeded && tid == g_main_tid) {
        DWORD r = xorshift32_step(&g_rng_state, &g_rng_calls);
        return n ? (r % n) : 0;
    }
    if (is_battle_loader_thread(tid)) {
        DWORD r = xorshift32_step(&g_load_rng_state, &g_load_rng_calls);
        return n ? (r % n) : 0;
    }
    return g_orig_rng_mod(n);
}

/* 0x0049ABD5 (inside BgArtAnim1::Tick 0x0049AB70) is the only CRT rand() call
 * in the battle engine, and it is purely cosmetic (random hit-shake angle for
 * the opponent's background standing art). Never advance g_rng_state here:
 * Host displays Side 1 standing art while Guest displays Side 0, so sharing
 * g_rng_state with cosmetic background sprite shakes would desync gameplay RNG! */
static int __cdecl detour_battle_rand(void) {
    return ((fn_crt_rand_t)ADDR_CRT_RAND)();
}

/* Normalize local user Options that directly affect battle timeline speed or
 * EX triggering (Battle Speed 0x7F1EE0 and Auto-EX bit 0x10000 in 0x7EFE74)
 * during Netplay/Replay so mismatched local Options never cause desyncs. */
static void sync_battle_options_begin(void) {
    if (!g_speed_saved) {
        g_saved_battle_speed = *GLOB_BATTLE_SPEED;
        g_saved_option_flags = *GLOB_OPTION_FLAGS;
        g_speed_saved = TRUE;
    }
    *GLOB_BATTLE_SPEED = 50u;
    *GLOB_OPTION_FLAGS = g_saved_option_flags & ~0x00010000u;
}

static void sync_battle_options_end(void) {
    if (g_speed_saved) {
        *GLOB_BATTLE_SPEED = g_saved_battle_speed;
        *GLOB_OPTION_FLAGS = g_saved_option_flags;
        g_speed_saved = FALSE;
    }
}

/* ---------- IPC Line Parser (runs on IPC thread under g_lock) ---------- */

static void handle_ipc_line(const char *line) {
    char cmd[32], tok[160];
    const char *p = pvp_next_tok(line, cmd, sizeof(cmd));
    if (!cmd[0]) return;

    if (pvp_streq(cmd, "PING")) {
        char buf[128];
        int pos = 0;
        pos = pvp_append_str(buf, pos, sizeof(buf), "PONG ");
        pos = pvp_append_uint(buf, pos, sizeof(buf), GetCurrentProcessId());
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_uint(buf, pos, sizeof(buf), *GLOB_BATTLE_STATE);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_pvp_mode);
        ipc_send_line(buf);
        return;
    }

    EnterCriticalSection(&g_lock);

    if (pvp_streq(cmd, "RESET")) {
        pvp_zero(&g_cfg, sizeof(g_cfg));
        pvp_zero(&g_gk_cfg, sizeof(g_gk_cfg));
        g_cfg.stage = -1;
        g_cfg.bgm = -1;
        g_cfg.time_val = -1;
        g_cfg.p1_ep = -1;
        g_cfg.p2_ep = -1;
        g_cfg.damage_area = -1;
        g_cfg.god_border = -1;
        g_armed = FALSE;
        g_net_aborted = TRUE;
        g_post_menu_active = FALSE;
        g_hud.post_menu_visible = FALSE;
        LeaveCriticalSection(&g_lock);
        ipc_send_line("ARMED 0 0");
        return;
    }

    if (pvp_streq(cmd, "GEKKO")) {
        DWORD udp_port = 0, disc_ms = 5000;
        int delay = 2;
        char remote[96];
        remote[0] = 0;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); udp_port = pvp_parse_uint(tok); }
        if (p) { p = pvp_next_tok(p, remote, sizeof(remote)); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); delay = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); disc_ms = pvp_parse_uint(tok); }
        if (delay < 0) delay = 0;
        if (delay > 15) delay = 15;
        if (udp_port >= 1024 && udp_port <= 65535 && remote[0]) {
            g_gk_cfg.enabled        = TRUE;
            g_gk_cfg.local_udp_port = (WORD)udp_port;
            pvp_copy(g_gk_cfg.remote_addr, remote, pvp_strlen(remote) + 1);
            g_gk_cfg.input_delay    = (BYTE)delay;
            g_gk_cfg.disconnect_ms  = disc_ms;
            g_gk_delay              = (BYTE)delay;
        } else {
            pvp_zero(&g_gk_cfg, sizeof(g_gk_cfg));
        }
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "SET_DELAY")) {
        int delay = 2;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); delay = pvp_parse_int(tok); }
        if (delay < 0) delay = 0;
        if (delay > 15) delay = 15;
        g_gk_cfg.input_delay = (BYTE)delay;
        g_gk_pending_delay = delay;
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "BGM_KEY")) {
        char key[MAX_BGM_KEY];
        int i = 0;
        pvp_zero(key, sizeof(key));
        if (p) {
            p = pvp_next_tok(p, tok, sizeof(tok));
            if (tok[0] && !pvp_streq(tok, "-")) {
                while (tok[i] && i < MAX_BGM_KEY - 1) {
                    char ch = tok[i];
                    if ((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
                        (ch >= '0' && ch <= '9') || ch == '_' || ch == '-') {
                        key[i] = ch;
                    } else {
                        break;
                    }
                    ++i;
                }
                key[i] = 0;
            }
        }
        pvp_copy(g_cfg.bgm_key, key, sizeof(g_cfg.bgm_key));
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "PLAY_BGM")) {
        char key[MAX_BGM_KEY];
        int i = 0;
        pvp_zero(key, sizeof(key));
        if (p) {
            p = pvp_next_tok(p, tok, sizeof(tok));
            while (tok[i] && i < MAX_BGM_KEY - 1) {
                char ch = tok[i];
                if ((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
                    (ch >= '0' && ch <= '9') || ch == '_' || ch == '-') {
                    key[i] = ch;
                } else {
                    break;
                }
                ++i;
            }
            key[i] = 0;
        }
        if (key[0]) {
            pvp_copy(g_pending_bgm_key, key, sizeof(g_pending_bgm_key));
            g_pending_bgm_switch = TRUE;
        }
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "REP_CLEAR")) {
        g_rep_turn_count = 0;
        g_rep_turn_pos = 0;
        g_rep_rumble_count = 0;
        g_rep_rumble_pos = 0;
        g_rep_ex_count = 0;
        g_rep_ex_pos = 0;
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "REP_TURN")) {
        int side = 0, c = 1, l = 0, t = 0;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); side = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); c = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); l = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); t = pvp_parse_int(tok); }
        if (g_rep_turn_count < REP_MAX_TURNS) {
            g_rep_turns[g_rep_turn_count].side       = side;
            g_rep_turns[g_rep_turn_count].cmd        = c;
            g_rep_turns[g_rep_turn_count].leader_idx = l;
            g_rep_turns[g_rep_turn_count].target_idx = t;
            ++g_rep_turn_count;
        }
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "REP_RUMBLE")) {
        int p1 = 0, p2 = 0;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); p1 = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); p2 = pvp_parse_int(tok); }
        if (g_rep_rumble_count < REP_MAX_RUMBLES) {
            g_rep_rumbles[g_rep_rumble_count].p1_leader = p1;
            g_rep_rumbles[g_rep_rumble_count].p2_leader = p2;
            ++g_rep_rumble_count;
        }
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "REP_EX")) {
        int side = 0, fr = 0;
        DWORD key = 0;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); side = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); key = pvp_parse_uint(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); fr = pvp_parse_int(tok); }
        if (g_rep_ex_count < REP_MAX_EX) {
            g_rep_ex[g_rep_ex_count].side          = side;
            g_rep_ex[g_rep_ex_count].ex_key        = key;
            g_rep_ex[g_rep_ex_count].trigger_frame = fr;
            ++g_rep_ex_count;
        }
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "ABORT")) {
        g_net_aborted = TRUE;
        g_pending_launch = FALSE;
        g_post_menu_active = FALSE;
        g_hud.post_menu_visible = FALSE;
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "LAUNCH")) {
        if (g_armed && g_cfg.mode != PVP_OFF &&
            g_cfg.roster_count[0] > 0 && g_cfg.roster_count[1] > 0) {
            g_pending_launch = TRUE;
        }
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "ARM")) {
        int vals[24];
        int i;
        pvp_zero(vals, sizeof(vals));
        vals[2] = -1; vals[3] = -1; vals[4] = -1;
        vals[7] = -1; vals[8] = -1; vals[9] = -1; vals[11] = -1;
        vals[23] = 1; /* default Normal CPU difficulty */
        for (i = 0; i < 24 && p; ++i) {
            p = pvp_next_tok(p, tok, sizeof(tok));
            if (!tok[0]) break;
            vals[i] = (i == 1) ? (int)pvp_parse_uint(tok) : pvp_parse_int(tok);
        }
        g_cfg.mode           = vals[0];
        g_cfg.seed           = (DWORD)vals[1];
        g_cfg.stage          = vals[2];
        g_cfg.bgm            = vals[3];
        g_cfg.time_val       = vals[4];
        g_cfg.p1_hp          = vals[5];
        g_cfg.p2_hp          = vals[6];
        g_cfg.p1_ep          = vals[7];
        g_cfg.p2_ep          = vals[8];
        g_cfg.damage_area    = vals[9];
        g_cfg.no_union       = vals[10];
        g_cfg.god_border     = vals[11];
        g_cfg.by_ex_gauge    = vals[12];
        g_cfg.atk_per        = vals[13];
        g_cfg.unison_per     = vals[14];
        g_cfg.assist_per     = vals[15];
        g_cfg.rumble_per     = vals[16];
        g_cfg.ex_per         = vals[17];
        g_cfg.stun_frame     = vals[18];
        g_cfg.move_speed     = vals[19];
        g_cfg.shield_break   = vals[20];
        g_cfg.ex_off_atk     = vals[21];
        g_cfg.ex_def_atk     = vals[22];
        g_cfg.cpu_difficulty = vals[23];
        g_armed              = (g_cfg.mode != PVP_OFF);
        g_net_aborted        = FALSE;

        {
            char buf[96];
            int pos = 0;
            pos = pvp_append_str(buf, pos, sizeof(buf), "ARMED ");
            pos = pvp_append_int(buf, pos, sizeof(buf), g_cfg.mode);
            pos = pvp_append_str(buf, pos, sizeof(buf), " ");
            pos = pvp_append_uint(buf, pos, sizeof(buf), g_cfg.seed);
            LeaveCriticalSection(&g_lock);
            ipc_send_line(buf);
        }
        return;
    }

    if (pvp_streq(cmd, "ROSTER")) {
        int side = 0, count = 0, i;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); side = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); count = pvp_parse_int(tok); }
        if (side >= 0 && side <= 1) {
            if (count < 0) count = 0;
            if (count > MAX_ROSTER_SLOTS) count = MAX_ROSTER_SLOTS;
            g_cfg.roster_count[side] = count;
            for (i = 0; i < count && p; ++i) {
                p = pvp_next_tok(p, tok, sizeof(tok));
                pvp_decode_hex(tok, g_cfg.roster[side][i], MAX_CHARA_NAME);
            }
        }
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "NET_TURN")) {
        DWORD seq = 0;
        int c = 1, l = 0, t = 0;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); seq = pvp_parse_uint(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); c = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); l = pvp_parse_int(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); t = pvp_parse_int(tok); }
        g_net_turn.seq        = seq;
        g_net_turn.cmd        = c;
        g_net_turn.leader_idx = l;
        g_net_turn.target_idx = t;
        g_net_turn.valid      = TRUE;
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "NET_RUMBLE")) {
        DWORD seq = 0;
        int l = 0;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); seq = pvp_parse_uint(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); l = pvp_parse_int(tok); }
        g_net_rumble.seq        = seq;
        g_net_rumble.leader_idx = l;
        g_net_rumble.valid      = TRUE;
        LeaveCriticalSection(&g_lock);
        return;
    }

    if (pvp_streq(cmd, "NET_EX")) {
        DWORD seq = 0, key = 0;
        int fr = 0;
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); seq = pvp_parse_uint(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); key = pvp_parse_uint(tok); }
        if (p) { p = pvp_next_tok(p, tok, sizeof(tok)); fr = pvp_parse_int(tok); }
        g_net_ex.seq           = seq;
        g_net_ex.ex_key        = key;
        g_net_ex.trigger_frame = fr;
        g_net_ex.valid         = TRUE;
        LeaveCriticalSection(&g_lock);
        return;
    }

    LeaveCriticalSection(&g_lock);
}

/* ---------- Background Localhost IPC Server Thread ---------- */

static void flush_ipc_outgoing(PVP_SOCKET sock) {
    char local[IPC_LINE_MAX];
    for (;;) {
        DWORD len = 0;
        EnterCriticalSection(&g_lock);
        if (g_out_head != g_out_tail) {
            len = pvp_strlen(g_out_q[g_out_head]);
            pvp_copy(local, g_out_q[g_out_head], len + 1);
            g_out_head = (g_out_head + 1) % IPC_OUT_QUEUE;
        }
        LeaveCriticalSection(&g_lock);
        if (len == 0) break;
        if (g_ws.send(sock, local, (int)len, 0) <= 0) break;
    }
}

static DWORD WINAPI ipc_server_thread(LPVOID param) {
    PVP_SOCKET listen_sock;
    PVP_SOCKADDR_IN addr;
    int opt = 1;
    (void)param;

    if (!load_winsock()) {
        if (g_log) g_log("PvP: failed to load ws2_32.dll\r\n");
        return 0;
    }

    listen_sock = g_ws.socket(PVP_AF_INET, PVP_SOCK_STREAM, PVP_IPPROTO_TCP);
    if (listen_sock == PVP_INVALID_SOCKET) return 0;

    if (g_ws.setsockopt) {
        g_ws.setsockopt(listen_sock, PVP_SOL_SOCKET, PVP_SO_REUSEADDR, (const char *)&opt, sizeof(opt));
    }

    pvp_zero(&addr, sizeof(addr));
    addr.sin_family = PVP_AF_INET;
    addr.sin_port   = g_ws.htons(g_ipc_port);
    addr.sin_addr   = 0x0100007Fu; /* 127.0.0.1 in network byte order */

    if (g_ws.bind(listen_sock, &addr, sizeof(addr)) == PVP_SOCKET_ERROR ||
        g_ws.listen(listen_sock, 2) == PVP_SOCKET_ERROR) {
        g_ws.closesocket(listen_sock);
        if (g_log) g_log("PvP: IPC bind/listen failed\r\n");
        return 0;
    }

    if (g_log_hex) g_log_hex("PvP: IPC server listening on 127.0.0.1 port ", g_ipc_port);

    for (;;) {
        PVP_SOCKET cli = g_ws.accept(listen_sock, NULL, NULL);
        char rxbuf[IPC_LINE_MAX];
        DWORD rxlen = 0;
        DWORD nonblock = 1;
        if (cli == PVP_INVALID_SOCKET) {
            Sleep(50);
            continue;
        }
        if (g_ws.setsockopt) {
            int nodelay = 1;
            g_ws.setsockopt(cli, PVP_IPPROTO_TCP, PVP_TCP_NODELAY, (const char *)&nodelay, sizeof(nodelay));
        }
        if (g_ws.ioctlsocket) {
            g_ws.ioctlsocket(cli, PVP_FIONBIO, &nonblock);
        }
        g_ipc_client = cli;

        /* Send HELLO greeting */
        {
            char hello[96];
            int pos = 0;
            pos = pvp_append_str(hello, pos, sizeof(hello), "HELLO ");
            pos = pvp_append_uint(hello, pos, sizeof(hello), GetCurrentProcessId());
            pos = pvp_append_str(hello, pos, sizeof(hello), " ");
            pos = pvp_append_uint(hello, pos, sizeof(hello), g_ipc_port);
            ipc_send_line(hello);
        }

        for (;;) {
            char tmp[256];
            int r;
            flush_ipc_outgoing(cli);
            r = g_ws.recv(cli, tmp, sizeof(tmp), 0);
            if (r > 0) {
                int i;
                for (i = 0; i < r; ++i) {
                    if (tmp[i] == '\n') {
                        rxbuf[rxlen] = 0;
                        handle_ipc_line(rxbuf);
                        rxlen = 0;
                    } else if (tmp[i] != '\r' && rxlen < IPC_LINE_MAX - 1) {
                        rxbuf[rxlen++] = tmp[i];
                    }
                }
            } else if (r == 0) {
                break; /* disconnected */
            } else {
                Sleep(4);
            }
        }

        g_ipc_client = PVP_INVALID_SOCKET;
        g_ws.closesocket(cli);
    }
}

/* ---------- In-Game BGM Selection, Custom bgm/ Scan & Live Switch ---------- */

static const char *const k_vscpu_bgm_labels[28] = {
    "01 STARRY CRUSADERS",
    "02 METEOR STREAM",
    "03 BLAZING STRIKE",
    "04 DANCE WITH PEERESS",
    "05 FATAL BEAT CLASH",
    "06 ONE FOR ALL",
    "07 CHANT OF SERAPH",
    "08 SPLENDID TWISTER",
    "09 TURBULENCE OF MAJESTY",
    "10 AERIAL RAVE",
    "11 AIR RAID",
    "12 ASSAULT FIGHT",
    "13 GRUDGE OF DARKNESS",
    "14 CAMPANELLA SB MIX",
    "15 LAPIS LAZULI",
    "16 EMIYA SB MIX",
    "17 TRY ON SB MIX",
    "18 FLYABLE HEART",
    "19 MECHA KOI RANMAN",
    "20 FUTARISHOKU",
    "21 ILL TRY MY BEST",
    "22 YUMEMIBOSHI BOOM",
    "23 STAR CARNIVAL INST",
    "24 HOSHI NO YUUKI",
    "25 HOSHI NO YUUKI IYASHI",
    "26 LAST FORTUNE",
    "27 MIRACLE MILKY WAY",
    "28 MECHA MAJI SSS"
};

static BOOL bgm_get_game_dir(char *out, DWORD cap) {
    DWORD n, last_slash = 0, i;
    if (!out || cap < 16) return FALSE;
    n = GetModuleFileNameA(NULL, out, cap - 1);
    if (n == 0 || n >= cap - 1) {
        out[0] = 0;
        return FALSE;
    }
    out[n] = 0;
    for (i = 0; i < n; ++i) {
        if (out[i] == '\\' || out[i] == '/') last_slash = i + 1;
    }
    out[last_slash] = 0;
    return last_slash > 0;
}

static BOOL bgm_file_exists_local(const char *key) {
    char dir[MAX_PATH];
    char path[MAX_PATH + 64];
    int pos;
    DWORD attr;
    if (!key || !key[0]) return FALSE;
    if (!bgm_get_game_dir(dir, sizeof(dir))) return FALSE;

    pos = 0;
    pos = pvp_append_str(path, pos, sizeof(path), dir);
    pos = pvp_append_str(path, pos, sizeof(path), "bgm\\");
    pos = pvp_append_str(path, pos, sizeof(path), key);
    pos = pvp_append_str(path, pos, sizeof(path), ".ogg");
    attr = GetFileAttributesA(path);
    if (attr != INVALID_FILE_ATTRIBUTES && !(attr & FILE_ATTRIBUTE_DIRECTORY)) return TRUE;

    pos = 0;
    pos = pvp_append_str(path, pos, sizeof(path), dir);
    pos = pvp_append_str(path, pos, sizeof(path), "bgm\\");
    pos = pvp_append_str(path, pos, sizeof(path), key);
    pos = pvp_append_str(path, pos, sizeof(path), ".wav");
    attr = GetFileAttributesA(path);
    if (attr != INVALID_FILE_ATTRIBUTES && !(attr & FILE_ATTRIBUTE_DIRECTORY)) return TRUE;

    return FALSE;
}

static BOOL bgm_is_custom_key(const char *key) {
    return (key && (key[0] == 'c' || key[0] == 'C') && key[1] == '_');
}

static void bgm_scan_ext(const char *dir, const char *pattern) {
    char search[MAX_PATH + 32];
    WIN32_FIND_DATAA fd;
    HANDLE h;
    int pos = 0;
    pos = pvp_append_str(search, pos, sizeof(search), dir);
    pos = pvp_append_str(search, pos, sizeof(search), pattern);
    h = FindFirstFileA(search, &fd);
    if (h == INVALID_HANDLE_VALUE) return;
    do {
        if (!(fd.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY)) {
            DWORD len = pvp_strlen(fd.cFileName);
            if (len > 4 && len - 4 < MAX_BGM_KEY && g_custom_bgm_count < MAX_CUSTOM_BGMS) {
                char stem[MAX_BGM_KEY];
                DWORD i;
                BOOL ok = TRUE, dup = FALSE;
                for (i = 0; i < len - 4; ++i) {
                    char ch = fd.cFileName[i];
                    if ((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
                        (ch >= '0' && ch <= '9') || ch == '_' || ch == '-') {
                        stem[i] = ch;
                    } else {
                        ok = FALSE;
                        break;
                    }
                }
                stem[len - 4] = 0;
                if (ok && stem[0]) {
                    int k;
                    for (k = 0; k < g_custom_bgm_count; ++k) {
                        if (pvp_streq(g_custom_bgm_keys[k], stem)) {
                            dup = TRUE;
                            break;
                        }
                    }
                    if (!dup) {
                        pvp_copy(g_custom_bgm_keys[g_custom_bgm_count], stem, len - 3);
                        ++g_custom_bgm_count;
                    }
                }
            }
        }
    } while (FindNextFileA(h, &fd));
    FindClose(h);
}

static void bgm_scan_custom_files(void) {
    char dir[MAX_PATH];
    g_custom_bgm_count = 0;
    if (!bgm_get_game_dir(dir, sizeof(dir))) return;
    bgm_scan_ext(dir, "bgm\\*.ogg");
    bgm_scan_ext(dir, "bgm\\*.wav");
}

static void bgm_format_toast(const char *key, const char *override_label) {
    int pos = 0, i;
    const char *lbl = override_label;
    if (!lbl || !lbl[0]) {
        for (i = 0; i < 28; ++i) {
            const char *tk = GLOB_VSCPU_BGM_TBL[i];
            if (tk && pvp_streq(tk, key)) {
                lbl = k_vscpu_bgm_labels[i];
                break;
            }
        }
        if (!lbl || !lbl[0]) lbl = key;
    }
    pos = pvp_append_str(g_hud.bgm_toast, pos, sizeof(g_hud.bgm_toast), "BGM: ");
    pos = pvp_append_str(g_hud.bgm_toast, pos, sizeof(g_hud.bgm_toast), lbl);
    pos = pvp_append_str(g_hud.bgm_toast, pos, sizeof(g_hud.bgm_toast), " [F7/F8]");
    g_hud.bgm_toast_frames = 210;
}

static void bgm_switch_now(const char *key, const char *override_label) {
    char msg[96];
    int pos = 0;
    if (!g_bgm_fns_ok || !key || !key[0]) return;
    if (*GLOB_BGM_READY == 0) return;
    if (bgm_is_custom_key(key) && !bgm_file_exists_local(key)) return;

    pvp_zero(g_live_bgm_key, sizeof(g_live_bgm_key));
    {
        DWORD n = pvp_strlen(key);
        if (n >= MAX_BGM_KEY) n = MAX_BGM_KEY - 1;
        pvp_copy(g_live_bgm_key, key, n);
        g_live_bgm_key[n] = 0;
    }
    ((fn_bgm_load_t)FN_BGM_LOAD)(g_live_bgm_key, 1);
    ((fn_bgm_start_t)FN_BGM_START)();
    bgm_format_toast(g_live_bgm_key, override_label);

    pos = pvp_append_str(msg, pos, sizeof(msg), "BGM_NOW ");
    pos = pvp_append_str(msg, pos, sizeof(msg), g_live_bgm_key);
    ipc_send_line(msg);
}

static void bgm_cycle_step(int delta) {
    int total;
    const char *key = NULL;
    const char *lbl = NULL;
    bgm_scan_custom_files();
    total = 28 + g_custom_bgm_count;
    if (total <= 0) return;
    g_bgm_cycle_idx = (g_bgm_cycle_idx + delta) % total;
    if (g_bgm_cycle_idx < 0) g_bgm_cycle_idx += total;

    if (g_bgm_cycle_idx < 28) {
        key = GLOB_VSCPU_BGM_TBL[g_bgm_cycle_idx];
        lbl = k_vscpu_bgm_labels[g_bgm_cycle_idx];
    } else {
        key = g_custom_bgm_keys[g_bgm_cycle_idx - 28];
        lbl = key;
    }
    if (key && key[0]) {
        bgm_switch_now(key, lbl);
    }
}

/* Stops lingering Victory/Battle BGM when exiting battle back to Title/Menu,
 * and restores the script/title BGM recorded in GLOB_SCRIPT_BGM_ID (0x007F3E38)
 * if one was active before battle started. */
static void bgm_restore_after_battle(void) {
    g_hud.bgm_toast_frames = 0;
    if (!g_bgm_fns_ok || *GLOB_BGM_READY == 0) return;
    {
        DWORD bgm_word = *GLOB_SCRIPT_BGM_ID;
        if (bgm_word != 0 && *GLOB_SCRIPT_BGM_TBL != NULL && g_bgm_name_fn_ok) {
            int loop = (int)((bgm_word >> 31) & 1u);
            DWORD id = bgm_word & 0x0FFFFFFFu;
            const char *name = ((fn_get_bgm_name_by_id_t)FN_GET_BGM_NAME_BY_ID)(id);
            if (name && name[0]) {
                ((fn_bgm_load_t)FN_BGM_LOAD)(name, loop);
                ((fn_bgm_start_t)FN_BGM_START)();
                if (g_log) g_log("PvP: restored menu/title BGM after battle exit.\r\n");
                return;
            }
        }
        if (g_bgm_stop_ok) {
            ((fn_bgm_stop_t)FN_BGM_STOP)();
            if (g_log) g_log("PvP: stopped battle/victory BGM after battle exit.\r\n");
        }
    }
}

/* ---------- Custom Rules & Roster Injection ---------- */

static void apply_custom_rules_to_memory(void) {
    BYTE *stage = GLOB_STAGE_DATA;
    BYTE *setting = GLOB_SETTING_DATA;

    if (g_cfg.p1_hp > 0) *(DWORD *)(stage + 0x24) = (DWORD)g_cfg.p1_hp;
    if (g_cfg.p2_hp > 0) *(DWORD *)(stage + 0x28) = (DWORD)g_cfg.p2_hp;
    if (g_cfg.p1_ep >= 0) *(DWORD *)(stage + 0x60) = (DWORD)(g_cfg.p1_ep > 300 ? 300 : g_cfg.p1_ep);
    if (g_cfg.p2_ep >= 0) *(DWORD *)(stage + 0x64) = (DWORD)(g_cfg.p2_ep > 300 ? 300 : g_cfg.p2_ep);
    if (g_cfg.damage_area >= 0) *(DWORD *)(stage + 0x20) = (DWORD)g_cfg.damage_area;
    if (g_cfg.no_union > 0) *(DWORD *)(stage + 0x1C) = 1;
    if (g_cfg.god_border >= 0) *(DWORD *)(stage + 0xA8) = (DWORD)g_cfg.god_border;
    if (g_cfg.time_val > 3) *(DWORD *)(stage + 0xB0) = (DWORD)g_cfg.time_val;
    if (g_cfg.by_ex_gauge > 0) *(DWORD *)(stage + 0x1C320) = (DWORD)g_cfg.by_ex_gauge;

    if (g_cfg.atk_per > 0) {
        *(DWORD *)(stage + 0x68) = (DWORD)g_cfg.atk_per;
        *(DWORD *)(stage + 0x6C) = (DWORD)g_cfg.atk_per;
    }
    if (g_cfg.assist_per > 0) {
        *(DWORD *)(stage + 0x70) = (DWORD)g_cfg.assist_per;
        *(DWORD *)(stage + 0x74) = (DWORD)g_cfg.assist_per;
    }
    if (g_cfg.unison_per > 0) {
        *(DWORD *)(stage + 0x78) = (DWORD)g_cfg.unison_per;
        *(DWORD *)(stage + 0x7C) = (DWORD)g_cfg.unison_per;
    }
    if (g_cfg.rumble_per > 0) {
        *(DWORD *)(stage + 0x80) = (DWORD)g_cfg.rumble_per;
        *(DWORD *)(stage + 0x84) = (DWORD)g_cfg.rumble_per;
    }
    if (g_cfg.ex_per > 0) {
        *(DWORD *)(stage + 0x88) = (DWORD)g_cfg.ex_per;
        *(DWORD *)(stage + 0x8C) = (DWORD)g_cfg.ex_per;
    }

    /* SettingData (0x00806AA0) overrides */
    if (g_cfg.stun_frame > 0)   *(DWORD *)(setting + 0x0C) = (DWORD)g_cfg.stun_frame;
    if (g_cfg.move_speed > 0)   *(DWORD *)(setting + 0x38) = (DWORD)g_cfg.move_speed;
    if (g_cfg.ex_off_atk > 0)   *(DWORD *)(setting + 0x3C) = (DWORD)g_cfg.ex_off_atk;
    if (g_cfg.ex_def_atk > 0)   *(DWORD *)(setting + 0x60) = (DWORD)g_cfg.ex_def_atk;
    if (g_cfg.shield_break > 0) *(DWORD *)(setting + 0x90) = (DWORD)g_cfg.shield_break;

    /* Explicit BGM.ini section or Custom bgm/<key>.ogg/.wav override in StageData+0x238 (32 bytes) */
    if (g_cfg.bgm_key[0] != 0) {
        BOOL can_use = TRUE;
        if (bgm_is_custom_key(g_cfg.bgm_key)) {
            can_use = bgm_file_exists_local(g_cfg.bgm_key);
        }
        if (can_use) {
            DWORD klen = pvp_strlen(g_cfg.bgm_key);
            if (klen >= MAX_BGM_KEY) klen = MAX_BGM_KEY - 1;
            pvp_zero(stage + 0x198, 5 * 32); /* clear stagebgm slots so lastbgm plays */
            pvp_zero(stage + 0x238, MAX_BGM_KEY);
            pvp_copy(stage + 0x238, g_cfg.bgm_key, klen);
            bgm_format_toast(g_cfg.bgm_key, NULL);
        }
    }

    /* VS CPU Difficulty scaling (0=Easy, 1=Normal, 2=Hard, 3=Very Hard) */
    if (g_cfg.mode == PVP_VS_CPU) {
        int diff = g_cfg.cpu_difficulty;
        DWORD rank_val = 1u;
        DWORD hp_pct = 100u;
        DWORD dmg_pct = 100u;
        if (diff <= 0) {
            rank_val = 0u;
            hp_pct = 80u;
            dmg_pct = 70u;
        } else if (diff == 2) {
            rank_val = 2u;
            hp_pct = 135u;
            dmg_pct = 125u;
        } else if (diff >= 3) {
            rank_val = 2u;
            hp_pct = 175u;
            dmg_pct = 150u;
        }
        *(DWORD *)(stage + 0x04) = rank_val;
        if (hp_pct != 100u && g_cfg.p2_hp <= 0) {
            DWORD cur_hp = *(DWORD *)(stage + 0x28);
            if (cur_hp > 0) {
                DWORD scaled = (cur_hp * hp_pct) / 100u;
                *(DWORD *)(stage + 0x28) = scaled > 0 ? scaled : 1u;
            }
        }
        if (g_cfg.p2_ep < 0) {
            DWORD cur_ep = *(DWORD *)(stage + 0x64);
            if (diff <= 0) {
                *(DWORD *)(stage + 0x64) = 0u;
            } else if (diff == 2) {
                cur_ep += 100u;
                if (cur_ep > 300u) cur_ep = 300u;
                *(DWORD *)(stage + 0x64) = cur_ep;
            } else if (diff >= 3) {
                *(DWORD *)(stage + 0x64) = 300u;
            }
        }
        if (dmg_pct != 100u) {
            static const DWORD k_enemy_per_offs[5] = { 0x6Cu, 0x74u, 0x7Cu, 0x84u, 0x8Cu };
            int k;
            for (k = 0; k < 5; ++k) {
                DWORD base = *(DWORD *)(stage + k_enemy_per_offs[k]);
                if (base == 0) base = 100u;
                *(DWORD *)(stage + k_enemy_per_offs[k]) = (base * dmg_pct) / 100u;
            }
        }
    }
}

static BYTE __cdecl detour_vscpu_battle_setup(const char *stage_name, DWORD mode_type, DWORD a3, DWORD a4) {
    BYTE ok;
    int side, slot;

    EnterCriticalSection(&g_lock);
    if (g_armed && g_cfg.mode != PVP_OFF) {
        /* Inject custom rosters if provided by Lobby */
        for (side = 0; side < 2; ++side) {
            if (g_cfg.roster_count[side] > 0) {
                GLOB_VSCPU_COUNTS[side] = (DWORD)g_cfg.roster_count[side];
                for (slot = 0; slot < g_cfg.roster_count[side]; ++slot) {
                    BYTE *entry = GLOB_VSCPU_SLOTS + (side * 8 + slot) * 0xA4;
                    char *dst = (char *)(entry + 4);
                    pvp_zero(entry, 0xA4);
                    pvp_copy(dst, g_cfg.roster[side][slot], pvp_strlen(g_cfg.roster[side][slot]) + 1);
                }
            }
        }
        /* Override Stage / BGM / Time preset before BattleSetup loads stage.bbn */
        if (g_cfg.stage >= 0 && g_cfg.stage <= 3) {
            *GLOB_VSCPU_STAGE = (DWORD)g_cfg.stage;
            stage_name = GLOB_VSCPU_STAGE_TBL[g_cfg.stage];
        }
        if (g_cfg.bgm_key[0] != 0) {
            /* Safe fallback index (0..27) without invoking rng_mod(28) */
            *GLOB_VSCPU_BGM = (g_cfg.bgm >= 0 && g_cfg.bgm <= 27) ? (DWORD)g_cfg.bgm : 0u;
        } else if (g_cfg.bgm == 28) {
            /* Deterministic synced Random BGM (never consumes battle RNG) */
            DWORD r = g_cfg.seed ? g_cfg.seed : GetTickCount();
            DWORD pick = r % 28u;
            *GLOB_VSCPU_BGM = pick;
            g_bgm_cycle_idx = (int)pick;
        } else if (g_cfg.bgm >= 0 && g_cfg.bgm <= 27) {
            *GLOB_VSCPU_BGM = (DWORD)g_cfg.bgm;
            g_bgm_cycle_idx = g_cfg.bgm;
        }
        if (g_cfg.time_val >= 0 && g_cfg.time_val <= 3) {
            *GLOB_VSCPU_TIME = (DWORD)g_cfg.time_val;
        }
        g_main_tid = GetCurrentThreadId();
        g_rng_state = g_cfg.seed ? g_cfg.seed : 0x1337C0DEu;
        g_rng_calls = 0;
        g_rng_seeded = TRUE;
        g_load_rng_state = (g_rng_state ^ 0x5A3C96E1u) | 1u;
        g_load_rng_calls = 0;
        g_load_rng_seeded = TRUE;
        g_in_sim_step = TRUE;
    }
    LeaveCriticalSection(&g_lock);

    ok = ((fn_btl_setup_t)FN_BTL_SETUP)(stage_name, mode_type, a3, a4);
    g_in_sim_step = FALSE;

    EnterCriticalSection(&g_lock);
    if (ok && g_armed && g_cfg.mode != PVP_OFF) {
        apply_custom_rules_to_memory();
        g_rng_state = g_cfg.seed ? g_cfg.seed : 0x1337C0DEu;
        g_rng_calls = 0;
        g_rng_seeded = TRUE;
        g_turn_seq = 0;
        g_wait_turn_sent = FALSE;
        g_net_turn.valid = FALSE;
        g_rumble_seq = 0;
        g_rumble_phase = 0;
        g_guest_rumble_switched = FALSE;
        g_net_rumble.valid = FALSE;
        g_ex_seq = 0;
        g_ex_active = FALSE;
        g_ex_sent = FALSE;
        g_injecting_remote_ex = FALSE;
        g_net_ex.valid = FALSE;
        g_battle_end_sent = FALSE;
        g_p2_win_result = FALSE;
        g_p1_win_defeat = FALSE;
        g_last_winner = -1;
        g_post_menu_active = FALSE;
        g_hud.post_menu_visible = FALSE;
        g_net_aborted = FALSE;
        g_tgt_tex_count = 0;
        g_rec_turn_seq = 0;
        g_rec_rumble_seq = 0;
        g_rec_ex_seq = 0;
        g_rep_turn_pos = 0;
        g_rep_rumble_pos = 0;
        g_rep_ex_pos = 0;
        g_hotseat_prev_st = 0;
        g_hotseat_rmb_p1 = 0;
        g_hotseat_rmb_p2 = 0;
    }
    LeaveCriticalSection(&g_lock);

    return ok;
}

static void __cdecl detour_vscpu_battle_init(DWORD a, DWORD b) {
    ((fn_btl_init1_t)FN_BTL_INIT1)(a, b);

    EnterCriticalSection(&g_lock);
    if (g_armed && g_cfg.mode != PVP_OFF) {
        char buf[160];
        int pos = 0;
        g_pvp_mode = g_cfg.mode;
        g_local_side = (g_pvp_mode == PVP_NET_GUEST) ? 1 : 0;
        g_pvp_in_battle = TRUE;
        /* Unlock 2-side manual control except in VS CPU (where AI controls Side 1) */
        *GLOB_MANUAL_ENEMY = (g_pvp_mode == PVP_VS_CPU) ? 0 : 1;

        {
            char saved_toast[64];
            int saved_frames = g_hud.bgm_toast_frames;
            pvp_copy(saved_toast, g_hud.bgm_toast, sizeof(saved_toast));
            pvp_zero(&g_hud, sizeof(g_hud));
            pvp_copy(g_hud.bgm_toast, saved_toast, sizeof(saved_toast));
            g_hud.bgm_toast_frames = saved_frames;
        }
        g_hud.visible = (g_pvp_mode != PVP_VS_CPU);
        g_hud.is_replay = (g_pvp_mode == PVP_REPLAY);
        g_hud.is_netplay = (g_pvp_mode == PVP_NET_HOST || g_pvp_mode == PVP_NET_GUEST);
        g_hud.sync_cur = 0;
        g_hud.sync_max = g_hud.is_netplay ? 5 : 0;
        g_hud.delay_frames = g_hud.is_netplay ? (int)g_gk_cfg.input_delay : 0;
        g_hud.replay_turn = 0;
        g_hud.replay_total = g_rep_turn_count;

        if (g_pvp_mode == PVP_NET_HOST || g_pvp_mode == PVP_NET_GUEST || g_pvp_mode == PVP_REPLAY) {
            sync_battle_options_begin();
        }
        g_gk_deferred_start = (g_pvp_mode == PVP_NET_HOST || g_pvp_mode == PVP_NET_GUEST);
        g_gk_hold_local_turn = FALSE;
        g_gk_release_skip_tick = FALSE;
        g_gk_hold_local_rumble = FALSE;
        g_gk_ex_fire_valid = FALSE;
        g_gk_ex_fire_key = 0;

        pos = pvp_append_str(buf, pos, sizeof(buf), "BATTLE_START ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_pvp_mode);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_uint(buf, pos, sizeof(buf), *(DWORD *)(GLOB_STAGE_DATA + 0x24));
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_uint(buf, pos, sizeof(buf), *(DWORD *)(GLOB_STAGE_DATA + 0x28));
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_uint(buf, pos, sizeof(buf), *(DWORD *)(GLOB_STAGE_DATA + 0x60));
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_uint(buf, pos, sizeof(buf), *(DWORD *)(GLOB_STAGE_DATA + 0x64));
        LeaveCriticalSection(&g_lock);

        /* Defer gekko_session_start() until local BattleState reaches >= 0x05
         * (after background asset-loading thread [0x83C118] finishes), so both
         * peers start GekkoNet Frame 0 at the exact same post-load barrier. */
        ipc_send_line(buf);
        if (g_log_hex) g_log_hex("PvP: battle started, mode=", (DWORD)g_pvp_mode);
        return;
    }
    g_pvp_mode = PVP_OFF;
    g_pvp_in_battle = FALSE;
    g_hud.visible = FALSE;
    LeaveCriticalSection(&g_lock);
}

/* ---------- Side-1 Battle UI Nameplate & Target List Fixes ---------- */

static DWORD get_unit_target_attr(void *unit) {
    BYTE *u = (BYTE *)unit;
    BYTE *udata;
    if (!u) return 0;
    udata = *(BYTE **)(u + 0x134);
    if (!udata) return 0;
    return *(DWORD *)(udata + 0x84);
}

static void cache_target_texture(int count, void **units) {
    int i;
    if (count < 0) count = 0;
    if (count > 8) count = 8;
    g_tgt_tex_count = count;
    for (i = 0; i < count; ++i) {
        g_tgt_tex_units[i] = units ? units[i] : NULL;
        g_tgt_tex_attrs[i] = get_unit_target_attr(g_tgt_tex_units[i]);
    }
}

/* Fix vanilla chara.bbn copy-paste bug in extendSBX119.dat where Tsubame
 * (charano=27) and Ciel (charano=60) VS/SB entries mistakenly point BackGraph
 * and BackStunGraph at Lurushe (btl_BG_char56 / bt00_BGstun56) even though
 * btl_BG_char27/60 and bt00_BGstun27/60 exist in extendSBX110.dat. */
static void fix_chara_bg_art_entry(BYTE *cdata) {
    DWORD charano = *(DWORD *)(cdata + 0x00);
    const char *want_bg = NULL;
    const char *want_stun = NULL;
    if (charano == 27u) {
        want_bg = "btl_BG_char27";
        want_stun = "bt00_BGstun27";
    } else if (charano == 60u) {
        want_bg = "btl_BG_char60";
        want_stun = "bt00_BGstun60";
    }
    if (want_bg && pvp_streq((const char *)(cdata + 0x188), "btl_BG_char56")) {
        DWORD n = pvp_strlen(want_bg);
        pvp_zero(cdata + 0x188, 0x20);
        pvp_copy(cdata + 0x188, want_bg, n);
    }
    if (want_stun && pvp_streq((const char *)(cdata + 0x208), "bt00_BGstun56")) {
        DWORD n = pvp_strlen(want_stun);
        pvp_zero(cdata + 0x208, 0x20);
        pvp_copy(cdata + 0x208, want_stun, n);
    }
}

static void fix_stage_bg_art_bugs(BYTE *stage_data) {
    DWORD side, i;
    if (!stage_data) return;
    for (side = 0; side < 2u; ++side) {
        BYTE *base = stage_data + 0x258u + side * 0xD070u;
        for (i = 0; i < 10u; ++i) {
            BYTE *cdata = base + i * 0x14D8u;
            if (cdata[0x188] != 0) {
                fix_chara_bg_art_entry(cdata);
            }
        }
    }
}

/* Hook at 0x004C54B6 (Loading screen init 0x004A23F0(StageData)):
 * Vanilla 0x004A23F0 always displays Side 0 (StageData+0x258) characters.
 * In Online PvP, show each player their OPPONENT ("enemy side") on the
 * Loading Screen: Host (Side 0) sees Side 1 (StageData+0xD070), while Guest
 * (Side 1) already sees Side 0 (StageData). */
static BYTE __cdecl detour_load_screen_init(BYTE *stage_data) {
    fix_stage_bg_art_bugs(stage_data);
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_HOST && stage_data == GLOB_STAGE_DATA) {
        BYTE *enemy_base = stage_data + 0xD070u;
        BYTE saved_flag = enemy_base[0x14];
        BYTE ok;
        enemy_base[0x14] = stage_data[0x14];
        ok = ((fn_load_screen_init_t)FN_LOAD_SCREEN_INIT)(enemy_base);
        enemy_base[0x14] = saved_flag;
        return ok;
    }
    return ((fn_load_screen_init_t)FN_LOAD_SCREEN_INIT)(stage_data);
}

/* Hook at 0x004A92EE (Enemy standing-art creation inside BattleUnitLoad):
 * On Guest (2P, Side 1), suppress Side 1's own background standing art so
 * detour_unit_load_target_tex can display Host (Side 0 = Guest's opponent)
 * in the Battle Background instead. */
static void *__cdecl detour_bg_art_create(
    const char *norm, const char *dmg, const char *atk, const char *stun, int pos) {
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_GUEST) {
        return NULL;
    }
    return ((fn_bg_art_create_t)FN_BG_ART_CREATE)(norm, dmg, atk, stun, pos);
}

/* Hook at 0x004A9450 and 0x004A99DE (Background standing-art layout 0x0049D6E0):
 * On Guest (2P), pass Side 0's character count so opponent background art
 * positions cleanly across the screen. */
static void __cdecl detour_bg_layout(int flag, DWORD count) {
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_GUEST) {
        count = *GLOB_FRIEND_CHARA_CNT;
    }
    ((fn_bg_layout_t)FN_BG_LAYOUT)(flag, count);
}

/* Hooks at 0x004B721D..0x004B73D8 (Battle HUD object Init calls):
 * In vanilla SBXtream.exe, Side 0 always renders on the Bottom ("PLAYER") and
 * Side 1 always renders on the Top ("ENEMY"). On Guest (2P, Side 1), flip the
 * visual side parameter (side ^= 1) when initializing HP, Stun, EX, and
 * Timeline Chip objects so Guest's own team appears on Bottom ("PLAYER") and
 * Host's team appears on Top ("ENEMY"), without altering simulation arrays. */
static void __fastcall detour_hud_hp_init(void *obj, void *edx_unused, DWORD side, DWORD z_order, DWORD max_hp) {
    (void)edx_unused;
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_GUEST) side ^= 1u;
    ((fn_hud_bar_init_t)FN_HUD_HP_INIT)(obj, NULL, side, z_order, max_hp);
}

static void __fastcall detour_hud_stun_init(void *obj, void *edx_unused, DWORD side, DWORD z_order, DWORD max_stun) {
    (void)edx_unused;
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_GUEST) side ^= 1u;
    ((fn_hud_bar_init_t)FN_HUD_STUN_INIT)(obj, NULL, side, z_order, max_stun);
}

static void __fastcall detour_hud_ex_init(void *obj, void *edx_unused, DWORD side, DWORD z_order, DWORD max_ex) {
    (void)edx_unused;
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_GUEST) side ^= 1u;
    ((fn_hud_bar_init_t)FN_HUD_EX_INIT)(obj, NULL, side, z_order, max_ex);
}

static void __fastcall detour_hud_chip_init(
    void *obj, void *edx_unused, DWORD side, DWORD slot, DWORD a3, DWORD a4, DWORD a5, DWORD a6) {
    (void)edx_unused;
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_GUEST) side ^= 1u;
    ((fn_hud_chip_init_t)FN_HUD_CHIP_INIT)(obj, NULL, side, slot, a3, a4, a5, a6);
}

/* Forward declaration for loading-screen handshake helper */
static void gekko_poll_handshake_only(void);

/* Hook at 0x004C552D (BattleState 0x01 loading completion check 0x004C46E0):
 * Once local disk loading finishes, start GekkoNet and keep the Loading Screen
 * displayed until BOTH peers have finished loading and completed the GekkoNet
 * UDP sync handshake, so the match starts simultaneously on both windows. */
static BYTE __cdecl detour_is_load_done(void) {
    BYTE done = ((fn_is_load_done_t)FN_IS_LOAD_DONE)();
    if (!done) return 0;
    if (g_pvp_in_battle && (g_pvp_mode == PVP_NET_HOST || g_pvp_mode == PVP_NET_GUEST)) {
        if (g_gk_deferred_start) {
            g_gk_deferred_start = FALSE;
            g_load_rng_seeded = FALSE;
            g_rng_state = g_cfg.seed ? g_cfg.seed : 0x1337C0DEu;
            g_rng_calls = 0;
            g_rng_seeded = TRUE;
            if (g_log) {
                char bmsg[128];
                int bp = 0;
                bp = pvp_append_str(bmsg, bp, sizeof(bmsg), "PvP: load-screen barrier st=");
                bp = pvp_append_uint(bmsg, bp, sizeof(bmsg), *GLOB_BATTLE_STATE);
                bp = pvp_append_str(bmsg, bp, sizeof(bmsg), " load_rng=");
                bp = pvp_append_uint(bmsg, bp, sizeof(bmsg), g_load_rng_calls);
                bp = pvp_append_str(bmsg, bp, sizeof(bmsg), "\r\n");
                g_log(bmsg);
            }
            gekko_session_start();
        }
        if (g_gk_active && !g_gk_started && !g_net_aborted) {
            gekko_poll_handshake_only();
            if (!g_gk_started && !g_net_aborted) {
                return 0; /* stay on Loading Screen until remote peer finishes loading */
            }
        }
    }
    return 1;
}

/* Hooks at 0x004C7342, 0x004C73C0, 0x004C73D5, 0x004C73FE (Rumble WIN/LOSE
 * result banners 0x004A42B0):
 * Vanilla 0x004C7334..0x004C7413 always judges Rumble WIN (5/15, SE 0x0A) vs
 * LOSE (6/16, SE 0x0C) from Side 0's perspective. On Guest (2P, Side 1), swap
 * WIN <-> LOSE banners and sound effects so the Rumble winner sees WIN and the
 * loser sees LOSE (including Reflect reversals; DRAW=7 stays unchanged). */
static void __cdecl detour_rumble_banner(DWORD banner_id, DWORD z_layer, DWORD se_id) {
    if (g_pvp_in_battle && g_pvp_mode == PVP_NET_GUEST) {
        if (banner_id == 5u)       banner_id = 6u;
        else if (banner_id == 6u)  banner_id = 5u;
        else if (banner_id == 15u) banner_id = 16u;
        else if (banner_id == 16u) banner_id = 15u;

        if (se_id == 0x0Au)        se_id = 0x0Cu;
        else if (se_id == 0x0Cu)   se_id = 0x0Au;
    }
    ((fn_play_banner_t)FN_PLAY_BANNER)(banner_id, z_layer, se_id);
}

/* Hook at 0x004C8C9A (BattleState 0x0F Victory/MVP portrait loader 0x004C48C0):
 * Vanilla 0x004C48C0 calls GetCharaInfo(0, ...) to sort and display Side 0's
 * team behind the Result screen. When 2P (Side 1) won, temporarily swap Side 0
 * and Side 1 character pointer tables/counts so Side 1's team & MVP appear. */
static void __cdecl detour_result_chara_init(void) {
    if (g_pvp_in_battle && g_p2_win_result) {
        DWORD tmp_cnt = *GLOB_FRIEND_CHARA_CNT;
        void *tmp_arr[10];
        int i;
        *GLOB_FRIEND_CHARA_CNT = *GLOB_ENEMY_CHARA_CNT;
        *GLOB_ENEMY_CHARA_CNT = tmp_cnt;
        for (i = 0; i < 10; ++i) {
            tmp_arr[i] = GLOB_FRIEND_CHARAS[i];
            GLOB_FRIEND_CHARAS[i] = GLOB_ENEMY_CHARAS[i];
            GLOB_ENEMY_CHARAS[i] = tmp_arr[i];
        }
        ((fn_result_chara_init_t)FN_RESULT_CHARA_INIT)();
        *GLOB_ENEMY_CHARA_CNT = *GLOB_FRIEND_CHARA_CNT;
        *GLOB_FRIEND_CHARA_CNT = tmp_cnt;
        for (i = 0; i < 10; ++i) {
            GLOB_ENEMY_CHARAS[i] = GLOB_FRIEND_CHARAS[i];
            GLOB_FRIEND_CHARAS[i] = tmp_arr[i];
        }
        return;
    }
    ((fn_result_chara_init_t)FN_RESULT_CHARA_INIT)();
}

/* Hook at 0x004C8D39 (BattleState 0x0F Result & Ranking setup 0x004CAD70):
 * When 2P (Side 1) won in PvP/Hotseat/Replay, feed Side 1's exact Remaining HP,
 * EX differential, and Score into the official Result & Ranking screen. */
static void __cdecl detour_result_screen_init(
    DWORD hp_rem, int ex_diff, DWORD score_lo, DWORD score_hi, DWORD p24, DWORD p25) {
    if (g_pvp_in_battle && g_p2_win_result) {
        fn_get_side_stat_t get_hp  = (fn_get_side_stat_t)FN_GET_SIDE_HP;
        fn_get_side_stat_t get_ex  = (fn_get_side_stat_t)FN_GET_SIDE_EX;
        fn_get_side_stat_t get_shi = (fn_get_side_stat_t)FN_GET_SIDE_SCORE_HI;
        fn_get_side_stat_t get_slo = (fn_get_side_stat_t)FN_GET_SIDE_SCORE_LO;
        hp_rem   = get_hp(1);
        ex_diff  = (int)get_ex(1) - (int)get_ex(0);
        score_lo = get_slo(1);
        score_hi = get_shi(1);
    }
    ((fn_result_init_t)FN_RESULT_INIT)(hp_rem, ex_diff, score_lo, score_hi, p24, p25);
}

/* Hook at 0x004A95EF (end of BattleUnitLoad 0x004A8EA0):
 * In vanilla SBXtream.exe, Enemy units never blit their acting nameplate from
 * btl_char_name.EPA into the shared battle atlas [0x00839128] (passing NULL to
 * 0x00496340) and are never registered into BattleCommandPanel [0x0083C254].
 * In PvP mode, blit Enemy nameplates into reserved atlas slots 8..12 (leaving
 * 0..4 for Friend units and 5..7 for 0x186 extra forms) and add Enemy units to
 * BattleCommandPanel (which already has 10 unit slots at +0x60..+0x84). */
static void __cdecl detour_unit_load_target_tex(int count, void **units) {
    ((fn_build_tgt_tex_t)FN_BUILD_TGT_TEXTURE)(count, units);
    cache_target_texture(count, units);

    if (g_pvp_in_battle && g_pvp_mode != PVP_OFF) {
        BYTE *atlas = *GLOB_BATTLE_ATLAS;
        void *atlas_surf = atlas ? *(void **)(atlas + 0x28) : NULL;
        const int *const *rects_ptr = *GLOB_NAME_RECTS_PP;
        const int *name_rects = rects_ptr ? *rects_ptr : NULL;
        DWORD enemy_charas = *GLOB_ENEMY_CHARA_CNT;
        DWORD enemy_units = *GLOB_ENEMY_UNIT_CNT;
        BYTE *panel = *GLOB_CMD_PANEL;
        DWORD i;

        if (atlas_surf && name_rects && enemy_charas > 0) {
            void *epa = ((fn_load_epa_t)FN_LOAD_EPA)(*GLOB_CHARA_NAME_EPA, 0);
            if (epa) {
                void *epa_pixels = *(void **)((BYTE *)epa + 0x14);
                if (epa_pixels) {
                    for (i = 0; i < enemy_charas && i < 5; ++i) {
                        BYTE *cinfo = (BYTE *)GLOB_ENEMY_CHARAS[i];
                        BYTE *cdata;
                        const int *rect;
                        int sx, sy;
                        if (!cinfo) continue;
                        cdata = *(BYTE **)(cinfo + 4);
                        if (!cdata) continue;
                        rect = name_rects + (8 + i) * 4;
                        sx = *(int *)(cdata + 0x3F0) - 1;
                        sy = *(int *)(cdata + 0x3F4) - 1;
                        if (sx >= 0 && sy >= 0) {
                            ((fn_blit_surface_t)FN_BLIT_SURFACE)(
                                atlas_surf,
                                rect[0] - 1, rect[1] - 1,
                                rect[2] + 2, rect[3] + 2,
                                epa_pixels, sx, sy);
                        }
                        *(int *)(cdata + 0x400) = rect[0];
                        *(int *)(cdata + 0x404) = rect[1];
                        *(int *)(cdata + 0x408) = rect[2];
                        *(int *)(cdata + 0x40C) = rect[3];
                    }
                }
                ((fn_free_epa_t)FN_FREE_EPA)(epa);
                ((fn_upload_surface_t)FN_UPLOAD_SURFACE)(atlas_surf);
            }
        }

        if (panel) {
            for (i = 0; i < enemy_units && i < 5; ++i) {
                void *u = GLOB_ENEMY_UNITS[i];
                if (u && *(int *)(panel + 8) < 10) {
                    ((fn_panel_add_unit_t)FN_PANEL_ADD_UNIT)(u);
                }
            }
        }

        /* On Guest (2P, Side 1), create Battle Background standing art for
         * Host's units (Side 0 = Guest's opponent) instead of Guest's own team. */
        if (g_pvp_mode == PVP_NET_GUEST) {
            DWORD friend_units = *GLOB_FRIEND_UNIT_CNT;
            g_in_visual_only = TRUE;
            for (i = 0; i < friend_units && i < 5; ++i) {
                BYTE *u = (BYTE *)GLOB_FRIEND_UNITS[i];
                BYTE *cinfo, *cdata;
                void *art;
                if (!u) continue;
                cinfo = *(BYTE **)(u + 0x130);
                cdata = cinfo ? *(BYTE **)(cinfo + 4) : NULL;
                if (!cdata) continue;
                art = ((fn_bg_art_create_t)FN_BG_ART_CREATE)(
                    (const char *)(cdata + 0x188),
                    (const char *)(cdata + 0x1A8),
                    (const char *)(cdata + 0x1C8),
                    (const char *)(cdata + 0x1E8),
                    *(int *)(u + 0x1C));
                if (art) {
                    *(void **)(u + 0x10C) = art;
                    *(void **)(cinfo + 0x1AC) = art;
                    ((fn_bg_art_set_pos_t)FN_BG_ART_SET_POS)(
                        art, NULL, *(int *)(u + 0x1C), *(int *)(u + 0x2C));
                }
            }
            ((fn_bg_layout_t)FN_BG_LAYOUT)(1, *GLOB_FRIEND_CHARA_CNT);
            g_in_visual_only = FALSE;
        }

        if (g_log) g_log("PvP: blitted Side-1 acting nameplates and registered enemy units.\r\n");
    }
}

/* Hook at 0x004D7E26 (inside BattleCommandUI::OpenTargetSelect 0x004D7DD0):
 * Always runs when Target Select opens (0x004D7E45 is skipped whenever
 * [BattleCommandUI+0x4F4]==0, which is true on normal state-0x0A turns).
 * Updates BattleCommandPanel target count (0x004CF210) and rebuilds the
 * target-nameplate texture [0x00839130] (0x004CBF00) for [BattleCommandUI+0x78]
 * whenever the target units or their attributes change. */
static void __fastcall detour_tgt_sel_init(void *tgt_ui, void *edx_unused, DWORD flags, DWORD z_order) {
    (void)edx_unused;
    ((fn_tgt_sel_init_t)FN_TGT_SEL_INIT)(tgt_ui, NULL, flags, z_order);

    if (g_pvp_in_battle && g_pvp_mode != PVP_OFF) {
        BYTE *cmd_ui = (BYTE *)(*GLOB_CMD_UI);
        BYTE *panel = *GLOB_CMD_PANEL;
        if (cmd_ui) {
            int target_count = *(int *)(cmd_ui + 0xB8);
            if (target_count >= 1 && target_count <= 8) {
                void **targets = (void **)(cmd_ui + 0x78);
                BOOL dirty = (target_count != g_tgt_tex_count);
                int i;
                if (panel) {
                    ((fn_panel_set_tgt_cnt_t)FN_PANEL_SET_TGT_CNT)(panel, NULL, target_count);
                }
                if (!dirty) {
                    for (i = 0; i < target_count; ++i) {
                        if (targets[i] != g_tgt_tex_units[i] ||
                            get_unit_target_attr(targets[i]) != g_tgt_tex_attrs[i]) {
                            dirty = TRUE;
                            break;
                        }
                    }
                }
                if (dirty) {
                    ((fn_build_tgt_tex_t)FN_BUILD_TGT_TEXTURE)(target_count, targets);
                    cache_target_texture(target_count, targets);
                }
            }
        }
    }
}

/* Hook at 0x0044D030 (main-loop EndScene wrapper 0x0044D000, right before
 * IDirect3DDevice9::EndScene): renders the live GekkoNet ping/delay HUD pill. */
static BOOL g_hud_logged = FALSE;

static void __cdecl detour_endscene_hud(DWORD arg) {
    ((fn_d3d_unbind_tex_t)FN_D3D_UNBIND_TEX)(arg);
    if ((g_pvp_in_battle && g_pvp_mode != PVP_OFF && g_hud.visible) ||
        (g_hud.bgm_toast_frames > 0 && g_hud.bgm_toast[0] != 0) ||
        g_hud.post_menu_visible) {
        void *dev = *GLOB_D3D9_DEVICE;
        if (dev) {
            if (!g_hud_logged && g_log) {
                g_hud_logged = TRUE;
                g_log("PvP: D3D9 HUD overlay rendering active.\r\n");
            }
            pvp_hud_render_d3d9(dev, &g_hud);
        }
    }
}

/* ---------- GekkoNet Lockstep Session Management ---------- */

static void gekko_enqueue_local(const SbxGekkoInput *in) {
    if (((g_gk_out_tail + 1) % GEKKO_OUT_Q_SIZE) != g_gk_out_head) {
        g_gk_out_q[g_gk_out_tail] = *in;
        g_gk_out_tail = (g_gk_out_tail + 1) % GEKKO_OUT_Q_SIZE;
    }
}

static void gekko_session_stop(void) {
    if (g_gk_session && g_gk.loaded) {
        if (g_gk.disconnect_actor) {
            g_gk.disconnect_actor(g_gk_session, g_gk_local_handle);
        }
        g_gk.destroy(&g_gk_session);
        g_gk.default_adapter_destroy();
    }
    g_gk_session = NULL;
    g_gk_active = FALSE;
    g_gk_deferred_start = FALSE;
    g_gk_started = FALSE;
    g_gk_hold_local_turn = FALSE;
    g_gk_release_skip_tick = FALSE;
    g_gk_hold_local_rumble = FALSE;
    g_gk_ex_fire_valid = FALSE;
    g_gk_ex_fire_key = 0;
    g_gk_frame = -1;
    g_trace_prev_st = 0xFFFFFFFFu;
    g_trace_st_count = 0;
    g_gk_out_head = 0;
    g_gk_out_tail = 0;
    g_hud.visible = FALSE;
}

static void gekko_apply_delay_live(int new_delay) {
    if (new_delay < 0) new_delay = 0;
    if (new_delay > 15) new_delay = 15;
    g_gk_delay = (BYTE)new_delay;
    g_hud.delay_frames = new_delay;
    if (g_gk_active && g_gk_session && g_gk.loaded) {
        g_gk.set_local_delay(g_gk_session, g_gk_local_handle, g_gk_delay);
    }
}

static BOOL gekko_session_start(void) {
    GekkoConfig cfg;
    GekkoNetAdapter *adapter;
    GekkoNetAddress raddr;
    int h0, h1;

    gekko_session_stop();
    if (!g_gk_cfg.enabled || !load_gekkonet()) {
        return FALSE;
    }

    if (!g_gk.create(&g_gk_session, GEKKO_GAME_SESSION) || !g_gk_session) {
        if (g_log) g_log("PvP: gekko_create failed.\r\n");
        return FALSE;
    }

    pvp_zero(&cfg, sizeof(cfg));
    cfg.num_players                 = 2;
    cfg.max_spectators              = 0;
    cfg.max_input_prediction_window = 0; /* GekkoNet native lockstep mode */
    cfg.spectator_delay             = 0;
    cfg.input_size                  = sizeof(SbxGekkoInput);
    cfg.state_size                  = 4;
    cfg.limited_saving              = 1;
    cfg.desync_detection            = 1;
    cfg.check_distance              = 60;
    g_gk.start(g_gk_session, &cfg);

    adapter = g_gk.default_adapter(g_gk_cfg.local_udp_port);
    if (!adapter) {
        if (g_log) g_log("PvP: gekko_default_adapter bind failed.\r\n");
        g_gk.destroy(&g_gk_session);
        g_gk_session = NULL;
        return FALSE;
    }
    g_gk.net_adapter_set(g_gk_session, adapter);
    if (g_gk.set_disconnect_timeout && g_gk_cfg.disconnect_ms > 0) {
        g_gk.set_disconnect_timeout(g_gk_session, g_gk_cfg.disconnect_ms);
    }

    raddr.data = (void *)g_gk_cfg.remote_addr;
    raddr.size = pvp_strlen(g_gk_cfg.remote_addr);

    /* Canonical actor order: 0 = Host (Side 0), 1 = Guest (Side 1) */
    if (g_local_side == 0) {
        h0 = g_gk.add_actor(g_gk_session, GEKKO_LOCAL_PLAYER, NULL);
        h1 = g_gk.add_actor(g_gk_session, GEKKO_REMOTE_PLAYER, &raddr);
        g_gk_local_handle = h0;
        g_gk_remote_handle = h1;
    } else {
        h0 = g_gk.add_actor(g_gk_session, GEKKO_REMOTE_PLAYER, &raddr);
        h1 = g_gk.add_actor(g_gk_session, GEKKO_LOCAL_PLAYER, NULL);
        g_gk_remote_handle = h0;
        g_gk_local_handle = h1;
    }

    if (h0 < 0 || h1 < 0) {
        if (g_log) g_log("PvP: gekko_add_actor failed.\r\n");
        gekko_session_stop();
        return FALSE;
    }

    g_gk_delay = g_gk_cfg.input_delay;
    g_gk.set_local_delay(g_gk_session, g_gk_local_handle, g_gk_delay);
    g_gk_active = TRUE;
    g_gk_started = FALSE;
    g_gk_hold_local_turn = FALSE;
    g_gk_stats_tick = 0;

    {
        char saved_toast[64];
        int saved_frames = g_hud.bgm_toast_frames;
        pvp_copy(saved_toast, g_hud.bgm_toast, sizeof(saved_toast));
        pvp_zero(&g_hud, sizeof(g_hud));
        pvp_copy(g_hud.bgm_toast, saved_toast, sizeof(saved_toast));
        g_hud.bgm_toast_frames = saved_frames;
    }
    g_hud.visible      = TRUE;
    g_hud.is_netplay   = TRUE;
    g_hud.sync_max     = 5;
    g_hud.delay_frames = (int)g_gk_delay;

    if (g_log_hex) g_log_hex("PvP: GekkoNet UDP session started on port ", g_gk_cfg.local_udp_port);
    return TRUE;
}

static void gekko_publish_stats(BOOL force_ipc) {
    GekkoNetworkStats ns;
    GekkoRollbackStats rs;
    float ahead = 0.0f;
    int avg_x10, jit_x10, ahead_x10, tx_x10, rx_x10;

    if (!g_gk_active || !g_gk_session || !g_gk.loaded) return;

    pvp_zero(&ns, sizeof(ns));
    pvp_zero(&rs, sizeof(rs));
    g_gk.network_stats(g_gk_session, g_gk_remote_handle, &ns);
    g_gk.rollback_stats(g_gk_session, &rs);
    if (g_gk.frames_ahead) ahead = g_gk.frames_ahead(g_gk_session);

    avg_x10   = pvp_float_to_tenths(ns.avg_ping);
    jit_x10   = pvp_float_to_tenths(ns.jitter);
    ahead_x10 = pvp_float_to_tenths(ahead);
    tx_x10    = pvp_float_to_tenths(ns.kb_sent);
    rx_x10    = pvp_float_to_tenths(ns.kb_received);

    g_hud.last_ping_ms = (int)ns.last_ping;
    g_hud.avg_ping_x10 = avg_x10;
    g_hud.jitter_x10   = jit_x10;
    g_hud.delay_frames = (int)g_gk_delay;
    g_hud.ahead_x10    = ahead_x10;
    g_hud.stalls       = rs.total_stalls;

    ++g_gk_stats_tick;
    if (force_ipc || (g_gk_stats_tick % 15u) == 0u) {
        char buf[192];
        int pos = 0;
        pos = pvp_append_str(buf, pos, sizeof(buf), "NET_STATS ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_hud.connected ? 1 : 0);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_hud.sync_cur);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_hud.sync_max);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_hud.last_ping_ms);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), avg_x10);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), jit_x10);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_hud.delay_frames);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), ahead_x10);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_uint(buf, pos, sizeof(buf), rs.total_stalls);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), tx_x10);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), rx_x10);
        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_hud.desynced ? 1 : 0);
        ipc_send_line(buf);
    }
}

static void gekko_poll_delay_controls(void) {
    int pending = -1;
    EnterCriticalSection(&g_lock);
    if (g_gk_pending_delay >= 0) {
        pending = g_gk_pending_delay;
        g_gk_pending_delay = -1;
    }
    LeaveCriticalSection(&g_lock);
    if (pending >= 0) {
        gekko_apply_delay_live(pending);
        gekko_publish_stats(TRUE);
    }

    /* Live in-game hotkeys: F9 = Delay -1f, F10 = Delay +1f */
    if (!g_get_async_key_state) {
        HMODULE u32 = GetModuleHandleA("user32.dll");
        if (u32) g_get_async_key_state = (fn_get_async_key_state_t)(UINT_PTR)GetProcAddress(u32, "GetAsyncKeyState");
    }
    if (g_get_async_key_state && g_gk_active) {
        BOOL f9  = (g_get_async_key_state(VK_F9)  & 0x8000) != 0;
        BOOL f10 = (g_get_async_key_state(VK_F10) & 0x8000) != 0;
        if (f9 && !g_f9_prev && g_gk_delay > 0) {
            gekko_apply_delay_live((int)g_gk_delay - 1);
            gekko_publish_stats(TRUE);
        }
        if (f10 && !g_f10_prev && g_gk_delay < 15) {
            gekko_apply_delay_live((int)g_gk_delay + 1);
            gekko_publish_stats(TRUE);
        }
        g_f9_prev = f9;
        g_f10_prev = f10;
    }
}

/* Polls the GekkoNet UDP sync handshake while still on the Loading Screen
 * (BattleState 0x01) WITHOUT submitting Frame-0 local input yet, so both peers
 * stay on the Loading Screen until both finish loading and handshake cleanly. */
static void gekko_poll_handshake_only(void) {
    int scount = 0, gcount = 0, i;
    GekkoSessionEvent **sev;
    if (!g_gk_active || !g_gk_session || !g_gk.loaded || g_gk_started) return;
    gekko_poll_delay_controls();
    if (g_gk.network_poll) g_gk.network_poll(g_gk_session);
    g_gk.update_session(g_gk_session, &gcount);
    sev = g_gk.session_events(g_gk_session, &scount);
    for (i = 0; i < scount; ++i) {
        GekkoSessionEvent *e = sev[i];
        if (!e) continue;
        if (e->type == GEKKO_SEV_PLAYER_SYNCING) {
            g_hud.sync_cur = (int)e->data.syncing.current;
            g_hud.sync_max = (int)e->data.syncing.max;
        } else if (e->type == GEKKO_SEV_PLAYER_CONNECTED) {
            g_hud.connected = TRUE;
        } else if (e->type == GEKKO_SEV_SESSION_STARTED) {
            g_gk_started = TRUE;
            g_hud.connected = TRUE;
            gekko_publish_stats(TRUE);
            if (g_log) g_log("PvP: GekkoNet session started on loading screen (both peers loaded).\r\n");
        } else if (e->type == GEKKO_SEV_PLAYER_DISCONNECTED) {
            g_hud.disconnected = TRUE;
            g_hud.connected = FALSE;
            g_net_aborted = TRUE;
            gekko_publish_stats(TRUE);
            if (g_log) g_log("PvP: GekkoNet remote peer disconnected during load sync.\r\n");
        }
    }
    gekko_publish_stats(FALSE);
}

/* Advances the GekkoNet session by 1 tick; returns TRUE if a confirmed
 * GekkoAdvanceEvent fired on this tick (so lockstep simulation may advance). */
static BOOL gekko_step_frame(void) {
    int scount = 0, gcount = 0, i;
    GekkoSessionEvent **sev;
    GekkoGameEvent **gev;
    SbxGekkoInput local_in;
    BOOL advanced = FALSE;

    if (!g_gk_active || !g_gk_session || !g_gk.loaded) return TRUE;

    gekko_poll_delay_controls();

    /* Submit next local input (or SBX_IN_NONE heartbeat) before update_session */
    pvp_zero(&local_in, sizeof(local_in));
    if (g_gk_started && g_gk_out_head != g_gk_out_tail) {
        local_in = g_gk_out_q[g_gk_out_head];
        g_gk_out_head = (g_gk_out_head + 1) % GEKKO_OUT_Q_SIZE;
    }
    g_gk.add_local_input(g_gk_session, g_gk_local_handle, &local_in);

    /* Always call update_session so AllActorsValid() completes the handshake
     * and emits GekkoSessionStarted + GekkoAdvanceEvent / GekkoSaveEvent. */
    gev = g_gk.update_session(g_gk_session, &gcount);

    /* Drain session events raised during update_session */
    sev = g_gk.session_events(g_gk_session, &scount);
    for (i = 0; i < scount; ++i) {
        GekkoSessionEvent *e = sev[i];
        if (!e) continue;
        if (e->type == GEKKO_SEV_PLAYER_SYNCING) {
            g_hud.sync_cur = (int)e->data.syncing.current;
            g_hud.sync_max = (int)e->data.syncing.max;
        } else if (e->type == GEKKO_SEV_PLAYER_CONNECTED) {
            g_hud.connected = TRUE;
        } else if (e->type == GEKKO_SEV_SESSION_STARTED) {
            g_gk_started = TRUE;
            g_hud.connected = TRUE;
            gekko_publish_stats(TRUE);
            if (g_log) g_log("PvP: GekkoNet session started (UDP lockstep synced).\r\n");
        } else if (e->type == GEKKO_SEV_PLAYER_DISCONNECTED) {
            if (*GLOB_BATTLE_STATE < 0x0Eu) {
                g_hud.disconnected = TRUE;
                g_hud.connected = FALSE;
                g_net_aborted = TRUE;
                gekko_publish_stats(TRUE);
                if (g_log) g_log("PvP: GekkoNet remote peer disconnected.\r\n");
            }
        } else if (e->type == GEKKO_SEV_DESYNC_DETECTED) {
            g_hud.desynced = TRUE;
            gekko_publish_stats(TRUE);
            if (g_log) {
                char dmsg[224];
                int dp = 0;
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), "PvP: GekkoNet DESYNC frame=");
                dp = pvp_append_uint(dmsg, dp, sizeof(dmsg), (DWORD)e->data.desynced.frame);
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), " loc=");
                dp = pvp_append_hex(dmsg, dp, sizeof(dmsg), e->data.desynced.local_checksum);
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), " rem=");
                dp = pvp_append_hex(dmsg, dp, sizeof(dmsg), e->data.desynced.remote_checksum);
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), " st=");
                dp = pvp_append_uint(dmsg, dp, sizeof(dmsg), *GLOB_BATTLE_STATE);
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), " hp=");
                dp = pvp_append_uint(dmsg, dp, sizeof(dmsg), read_live_side_hp(0));
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), "/");
                dp = pvp_append_uint(dmsg, dp, sizeof(dmsg), read_live_side_hp(1));
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), " ex=");
                dp = pvp_append_uint(dmsg, dp, sizeof(dmsg), read_live_side_ex(0));
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), "/");
                dp = pvp_append_uint(dmsg, dp, sizeof(dmsg), read_live_side_ex(1));
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), " rng=");
                dp = pvp_append_uint(dmsg, dp, sizeof(dmsg), g_rng_calls);
                dp = pvp_append_str(dmsg, dp, sizeof(dmsg), "\r\n");
                g_log(dmsg);
            }
        }
    }

    {
        int adv_cnt = 0;
        for (i = 0; i < gcount; ++i) {
            GekkoGameEvent *ev = gev[i];
            if (!ev) continue;
            if (ev->type == GEKKO_EV_SAVE) {
                DWORD h = compute_state_hash();
                if (ev->data.save.state) *(DWORD *)ev->data.save.state = h;
                if (ev->data.save.state_len) *ev->data.save.state_len = 4;
                if (ev->data.save.checksum) *ev->data.save.checksum = h;
            } else if (ev->type == GEKKO_EV_ADVANCE) {
                int p_idx;
                ++adv_cnt;
                advanced = TRUE;
                g_gk_frame = ev->data.adv.frame;
                g_gk_ex_fire_valid = FALSE;
                if (ev->data.adv.inputs && ev->data.adv.input_len >= 2u * sizeof(SbxGekkoInput)) {
                    for (p_idx = 0; p_idx < 2; ++p_idx) {
                        const SbxGekkoInput *in = (const SbxGekkoInput *)(ev->data.adv.inputs + (DWORD)p_idx * sizeof(SbxGekkoInput));
                        if (in->kind == SBX_IN_NONE) continue;
                        if (in->kind == SBX_IN_TURN) {
                            if (p_idx == g_local_side) {
                                /* Our own turn reached confirmed frame -> release hold and skip
                                 * this tick so both Host and Guest enter State 0x0D on the exact
                                 * same next GekkoNet frame (matching Guest's commit_remote_turn). */
                                g_gk_hold_local_turn = FALSE;
                                g_gk_release_skip_tick = TRUE;
                            } else {
                                EnterCriticalSection(&g_lock);
                                g_net_turn.seq        = in->seq;
                                g_net_turn.cmd        = (int)in->cmd;
                                g_net_turn.leader_idx = (int)in->leader_idx;
                                g_net_turn.target_idx = (int)in->target_idx;
                                g_net_turn.valid      = TRUE;
                                LeaveCriticalSection(&g_lock);
                            }
                        } else if (in->kind == SBX_IN_RUMBLE) {
                            if (p_idx == g_local_side) {
                                g_gk_hold_local_rumble = FALSE;
                            } else {
                                EnterCriticalSection(&g_lock);
                                g_net_rumble.seq        = in->seq;
                                g_net_rumble.leader_idx = (int)in->leader_idx;
                                g_net_rumble.valid      = TRUE;
                                LeaveCriticalSection(&g_lock);
                            }
                        } else if (in->kind == SBX_IN_EX) {
                            /* Real-time per-frame EX trigger: inject identically on BOTH peers
                             * on the exact same confirmed GekkoNet frame with zero pause/drift. */
                            g_gk_ex_fire_key   = in->ex_key;
                            g_gk_ex_fire_valid = TRUE;
                        } else if (in->kind == SBX_IN_ABORT) {
                            g_net_aborted = TRUE;
                        }
                    }
                }
            }
        }
        if (adv_cnt > 1 && g_log_hex) {
            g_log_hex("PvP: WARNING multi GEKKO_EV_ADVANCE in one tick, count=", (DWORD)adv_cnt);
        }
    }

    gekko_publish_stats(FALSE);
    return advanced;
}

/* ---------- Local Replay Recording Helpers ---------- */

static void rec_emit_turn(int side, int cmd_type, int leader_idx, int target_idx) {
    char buf[128];
    int pos = 0;
    if (!g_pvp_in_battle || g_pvp_mode == PVP_OFF || g_pvp_mode == PVP_REPLAY || g_pvp_mode == PVP_VS_CPU) return;
    pos = pvp_append_str(buf, pos, sizeof(buf), "REC_TURN ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), g_rec_turn_seq++);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), side);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), cmd_type);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), leader_idx);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), target_idx);
    ipc_send_line(buf);
}

static void rec_emit_rumble(int p1_idx, int p2_idx) {
    char buf[96];
    int pos = 0;
    if (!g_pvp_in_battle || g_pvp_mode == PVP_OFF || g_pvp_mode == PVP_REPLAY || g_pvp_mode == PVP_VS_CPU) return;
    pos = pvp_append_str(buf, pos, sizeof(buf), "REC_RUMBLE ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), g_rec_rumble_seq++);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), p1_idx);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), p2_idx);
    ipc_send_line(buf);
}

static void rec_emit_ex(int side, DWORD ex_key, int trigger_frame) {
    char buf[112];
    int pos = 0;
    if (!g_pvp_in_battle || g_pvp_mode == PVP_OFF || g_pvp_mode == PVP_REPLAY || g_pvp_mode == PVP_VS_CPU) return;
    pos = pvp_append_str(buf, pos, sizeof(buf), "REC_EX ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), g_rec_ex_seq++);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), side);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), ex_key);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_int(buf, pos, sizeof(buf), trigger_frame);
    ipc_send_line(buf);
}

/* ---------- Remote Command & Secret Rumble Committers ---------- */

static void commit_remote_turn(int side, int cmd_type, int leader_idx, int target_idx) {
    fn_get_unit_t         get_act_unit = (fn_get_unit_t)FN_GET_ACT_UNIT;
    fn_get_unit_t         get_tgt_unit = (fn_get_unit_t)FN_GET_TARGET_UNIT;
    fn_set_action_t       set_action   = (fn_set_action_t)FN_UNIT_SET_ACTION;
    fn_set_leader_t       set_leader   = (fn_set_leader_t)FN_UNIT_SET_LEADER;
    fn_set_target_t       set_target   = (fn_set_target_t)FN_UNIT_SET_TARGET;
    fn_unit_prep_atk_t    prep_atk     = (fn_unit_prep_atk_t)FN_UNIT_PREP_ATK;
    fn_unit_get_atk_flag_t get_atk_flg = (fn_unit_get_atk_flag_t)FN_UNIT_GET_ATK_FLAG;
    fn_btl_clear_queue_t  clear_queue  = (fn_btl_clear_queue_t)FN_BTL_CLEAR_QUEUE;
    void *leader = NULL;
    void *target = NULL;

    if (leader_idx < 0) leader_idx = 0;
    if (!get_act_unit(side, &leader, leader_idx)) {
        get_act_unit(side, &leader, 0);
    }
    if (!leader) return;

    if (cmd_type == 1) { /* Attack */
        DWORD atk_flag;
        if (target_idx < 0) target_idx = 0;
        if (!get_tgt_unit(side, &target, target_idx)) {
            get_tgt_unit(side, &target, 0);
        }
        prep_atk(leader, NULL, 0);
        atk_flag = get_atk_flg(leader, NULL, 0);
        set_action(side, atk_flag);
        set_leader(side, leader);
        if (target) set_target(side, target);
    } else if (cmd_type == 2) { /* Charge (0x100) */
        set_action(side, 0x100u);
        set_leader(side, leader);
    } else { /* Guard (0x400) */
        set_action(side, 0x400u);
        set_leader(side, leader);
    }

    clear_queue();
    *GLOB_BATTLE_STATE = 0x0Du;
    if (g_log) {
        char tmsg[192];
        int tp = 0;
        DWORD act_val = ((const DWORD *)0x00838B38u)[side & 1];
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), "PvP: REMOTE_TURN f=");
        tp = pvp_append_int(tmsg, tp, sizeof(tmsg), g_gk_frame);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " seq=");
        tp = pvp_append_uint(tmsg, tp, sizeof(tmsg), g_turn_seq);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " side=");
        tp = pvp_append_int(tmsg, tp, sizeof(tmsg), side);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " cmd=");
        tp = pvp_append_int(tmsg, tp, sizeof(tmsg), cmd_type);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " ldr=");
        tp = pvp_append_int(tmsg, tp, sizeof(tmsg), leader_idx);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " tgt=");
        tp = pvp_append_int(tmsg, tp, sizeof(tmsg), target_idx);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " act=");
        tp = pvp_append_hex(tmsg, tp, sizeof(tmsg), act_val);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " rng=");
        tp = pvp_append_uint(tmsg, tp, sizeof(tmsg), g_rng_calls);
        tp = pvp_append_str(tmsg, tp, sizeof(tmsg), "\r\n");
        g_log(tmsg);
    }
    rec_emit_turn(side, cmd_type, leader_idx, target_idx);
}

static void commit_rumble_picks(int p1_idx, int p2_idx) {
    fn_get_unit_t          get_act_unit = (fn_get_unit_t)FN_GET_ACT_UNIT;
    fn_set_action_t        set_action   = (fn_set_action_t)FN_UNIT_SET_ACTION;
    fn_set_leader_t        set_leader   = (fn_set_leader_t)FN_UNIT_SET_LEADER;
    fn_unit_get_atk_flag_t get_atk_flg  = (fn_unit_get_atk_flag_t)FN_UNIT_GET_ATK_FLAG;
    fn_unit_finalize_rmb_t finalize_u   = (fn_unit_finalize_rmb_t)FN_UNIT_FINALIZE_RMB;
    fn_btl_clear_queue_t   clear_queue  = (fn_btl_clear_queue_t)FN_BTL_CLEAR_QUEUE;
    void *u = NULL;
    int idx;

    if (p1_idx < 0) p1_idx = 0;
    if (!get_act_unit(0, &u, p1_idx)) get_act_unit(0, &u, 0);
    if (u) {
        set_action(0, get_atk_flg(u, NULL, 0));
        set_leader(0, u);
    }

    u = NULL;
    if (p2_idx < 0) p2_idx = 0;
    if (!get_act_unit(1, &u, p2_idx)) get_act_unit(1, &u, 0);
    if (u) {
        set_action(1, get_atk_flg(u, NULL, 0));
        set_leader(1, u);
    }

    /* Finalize all acting units on both sides (matches 0x004C6872..0x004C68EF) */
    for (idx = 0; get_act_unit(0, &u, idx); ++idx) {
        if (u) finalize_u(u, NULL);
    }
    for (idx = 0; get_act_unit(1, &u, idx); ++idx) {
        if (u) finalize_u(u, NULL);
    }

    clear_queue();
    *GLOB_BATTLE_STATE = 0x0Du;
    rec_emit_rumble(p1_idx, p2_idx);
}

/* ---------- Local Turn Capture (0x004C65B0: CommandUI::~CommandUI) ---------- */

static void __fastcall detour_cmd_ui_dtor(void *ui, void *edx_unused) {
    (void)edx_unused;
    if (g_pvp_in_battle && g_pvp_mode != PVP_OFF && g_pvp_mode != PVP_REPLAY && ui) {
        int side       = *(int *)((BYTE *)ui + 0xBC);
        int cmd_type   = *(int *)((BYTE *)ui + 0x4E4);
        int leader_idx = *(int *)((BYTE *)ui + 0x4E8);
        int target_idx = *(int *)((BYTE *)ui + 0x4EC);

        if (g_pvp_mode == PVP_LOCAL_HOTSEAT) {
            rec_emit_turn(side, cmd_type, leader_idx, target_idx);
        } else if ((g_pvp_mode == PVP_NET_HOST || g_pvp_mode == PVP_NET_GUEST) && side == g_local_side) {
            rec_emit_turn(side, cmd_type, leader_idx, target_idx);
            if (g_log) {
                char tmsg[192];
                int tp = 0;
                DWORD act_val = ((const DWORD *)0x00838B38u)[side & 1];
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), "PvP: LOCAL_TURN f=");
                tp = pvp_append_int(tmsg, tp, sizeof(tmsg), g_gk_frame);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " seq=");
                tp = pvp_append_uint(tmsg, tp, sizeof(tmsg), g_turn_seq);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " side=");
                tp = pvp_append_int(tmsg, tp, sizeof(tmsg), side);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " cmd=");
                tp = pvp_append_int(tmsg, tp, sizeof(tmsg), cmd_type);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " ldr=");
                tp = pvp_append_int(tmsg, tp, sizeof(tmsg), leader_idx);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " tgt=");
                tp = pvp_append_int(tmsg, tp, sizeof(tmsg), target_idx);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " act=");
                tp = pvp_append_hex(tmsg, tp, sizeof(tmsg), act_val);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), " rng=");
                tp = pvp_append_uint(tmsg, tp, sizeof(tmsg), g_rng_calls);
                tp = pvp_append_str(tmsg, tp, sizeof(tmsg), "\r\n");
                g_log(tmsg);
            }
            if (g_gk_active) {
                SbxGekkoInput in;
                pvp_zero(&in, sizeof(in));
                in.kind       = SBX_IN_TURN;
                in.cmd        = (BYTE)cmd_type;
                in.leader_idx = (INT8)leader_idx;
                in.target_idx = (INT8)target_idx;
                in.seq        = g_turn_seq;
                gekko_enqueue_local(&in);
                g_gk_hold_local_turn = TRUE;
            } else {
                char buf[160];
                int pos = 0;
                pos = pvp_append_str(buf, pos, sizeof(buf), "LOCAL_TURN ");
                pos = pvp_append_uint(buf, pos, sizeof(buf), g_turn_seq);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_int(buf, pos, sizeof(buf), side);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_int(buf, pos, sizeof(buf), cmd_type);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_int(buf, pos, sizeof(buf), leader_idx);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_int(buf, pos, sizeof(buf), target_idx);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_hex(buf, pos, sizeof(buf), compute_state_hash());
                ipc_send_line(buf);
            }
            ++g_turn_seq;
        }
    }
    ((fn_cmd_ui_dtor_t)FN_CMD_UI_DTOR)(ui, NULL);
}

/* ---------- Side-1 EX Skill Gates & Lockstep / Replay EX Sync ---------- */

static int __cdecl detour_ex_gate1(void) {
    int side = ((fn_get_active_side_t)FN_GET_ACTIVE_SIDE)();
    if (!g_pvp_in_battle || g_pvp_mode == PVP_OFF || g_pvp_mode == PVP_VS_CPU) return side;
    if (g_pvp_mode == PVP_REPLAY) return 1; /* block manual input during replay */
    if (g_pvp_mode == PVP_LOCAL_HOTSEAT) return 0; /* allow both sides */
    return (side == g_local_side) ? 0 : 1;
}

static int __cdecl detour_ex_gate2(void) {
    int side = ((fn_get_active_side_t)FN_GET_ACTIVE_SIDE)();
    if (!g_pvp_in_battle || g_pvp_mode == PVP_OFF || g_pvp_mode == PVP_VS_CPU) return side;
    if (g_pvp_mode == PVP_LOCAL_HOTSEAT) return 0;
    if (g_injecting_remote_ex) {
        g_injecting_remote_ex = FALSE;
        return 0;
    }
    if (g_pvp_mode == PVP_REPLAY) return 1;
    /* Under GekkoNet lockstep, all EX triggers (both local and remote) are routed
     * through SBX_IN_EX so both peers trigger on the exact same confirmed frame. */
    if (g_gk_active) return 1;
    return (side == g_local_side) ? 0 : 1;
}

static int __fastcall detour_ex_win_update(void *ex_win, void *edx_unused, int delta) {
    fn_ex_win_update_t orig_upd = (fn_ex_win_update_t)FN_EX_WIN_UPDATE;
    (void)edx_unused;

    if (!g_pvp_in_battle || g_pvp_mode == PVP_OFF || g_pvp_mode == PVP_VS_CPU || !ex_win) {
        return orig_upd(ex_win, NULL, delta);
    }

    /* Detect opening of an EX timing window */
    if (!g_ex_active && *((BYTE *)ex_win + 0x25) != 0) {
        g_ex_active = TRUE;
        g_ex_side = ((fn_get_active_side_t)FN_GET_ACTIVE_SIDE)();
        g_ex_sent = FALSE;
    }

    if (!g_ex_active) {
        return orig_upd(ex_win, NULL, delta);
    }

    /* Local Hotseat 2P: let player play normally and record EX trigger for replay */
    if (g_pvp_mode == PVP_LOCAL_HOTSEAT) {
        int res = orig_upd(ex_win, NULL, delta);
        BYTE triggered = *((BYTE *)ex_win + 0x24);
        BYTE still_open = *((BYTE *)ex_win + 0x25);
        if (!g_ex_sent && (triggered || !still_open)) {
            DWORD key = triggered ? *GLOB_EX_KEY : 0;
            int fr = triggered ? *(int *)((BYTE *)ex_win + 0x04) : 0;
            rec_emit_ex(g_ex_side, key, fr);
            g_ex_sent = TRUE;
            g_ex_active = FALSE;
        }
        return res;
    }

    /* Local Replay Playback: inject exact recorded EX key & frame */
    if (g_pvp_mode == PVP_REPLAY) {
        if (g_rep_ex_pos < g_rep_ex_count) {
            DWORD r_key = g_rep_ex[g_rep_ex_pos].ex_key;
            int r_fr = g_rep_ex[g_rep_ex_pos].trigger_frame;
            if (r_key != 0 && *((BYTE *)ex_win + 0x24) == 0) {
                int cur_fr = *(int *)((BYTE *)ex_win + 0x04);
                if (cur_fr >= r_fr) {
                    *GLOB_EX_KEY = r_key;
                    *GLOB_EX_TRIGGERED = 1;
                    g_injecting_remote_ex = TRUE;
                }
            }
        }
        {
            int res = orig_upd(ex_win, NULL, delta);
            if (*((BYTE *)ex_win + 0x24) != 0 || *((BYTE *)ex_win + 0x25) == 0) {
                if (g_rep_ex_pos < g_rep_ex_count) ++g_rep_ex_pos;
                g_ex_active = FALSE;
            }
            return res;
        }
    }

    /* Under GekkoNet UDP lockstep: real-time per-frame EX input routing!
     * Neither peer pauses during the EX window; local EX presses are queued into
     * GekkoNet as SBX_IN_EX and injected identically on BOTH peers on the exact
     * same confirmed advance frame. */
    if (g_gk_active && (g_pvp_mode == PVP_NET_HOST || g_pvp_mode == PVP_NET_GUEST)) {
        BYTE triggered = *((BYTE *)ex_win + 0x24);
        BYTE still_open = *((BYTE *)ex_win + 0x25);
        if (g_gk_ex_fire_valid) {
            DWORD fire_key = g_gk_ex_fire_key;
            g_gk_ex_fire_valid = FALSE;
            if (still_open && !triggered && fire_key != 0) {
                int cur_fr = *(int *)((BYTE *)ex_win + 0x04);
                *GLOB_EX_KEY = fire_key;
                *GLOB_EX_TRIGGERED = 1;
                g_injecting_remote_ex = TRUE;
                rec_emit_ex(g_ex_side, fire_key, cur_fr);
                if (g_log) {
                    char emsg[128];
                    int ep = 0;
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), "PvP: EX_FIRE f=");
                    ep = pvp_append_int(emsg, ep, sizeof(emsg), g_gk_frame);
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), " side=");
                    ep = pvp_append_int(emsg, ep, sizeof(emsg), g_ex_side);
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), " key=");
                    ep = pvp_append_uint(emsg, ep, sizeof(emsg), fire_key);
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), " ex_fr=");
                    ep = pvp_append_int(emsg, ep, sizeof(emsg), cur_fr);
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), "\r\n");
                    g_log(emsg);
                }
                g_ex_active = FALSE;
            }
        } else if (g_ex_side == g_local_side && *GLOB_EX_TRIGGERED != 0 && still_open && !triggered) {
            DWORD key = *GLOB_EX_KEY;
            *GLOB_EX_TRIGGERED = 0;
            if (key != 0) {
                SbxGekkoInput in;
                pvp_zero(&in, sizeof(in));
                in.kind   = SBX_IN_EX;
                in.seq    = g_ex_seq++;
                in.ex_key = key;
                gekko_enqueue_local(&in);
                if (g_log) {
                    char emsg[128];
                    int ep = 0;
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), "PvP: EX_SEND f=");
                    ep = pvp_append_int(emsg, ep, sizeof(emsg), g_gk_frame);
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), " side=");
                    ep = pvp_append_int(emsg, ep, sizeof(emsg), g_ex_side);
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), " key=");
                    ep = pvp_append_uint(emsg, ep, sizeof(emsg), key);
                    ep = pvp_append_str(emsg, ep, sizeof(emsg), "\r\n");
                    g_log(emsg);
                }
            }
        } else {
            *GLOB_EX_TRIGGERED = 0;
        }
        {
            int res = orig_upd(ex_win, NULL, delta);
            if (*((BYTE *)ex_win + 0x24) != 0 || *((BYTE *)ex_win + 0x25) == 0) {
                g_ex_active = FALSE;
            }
            return res;
        }
    }

    if (g_ex_side == g_local_side) {
        int res = orig_upd(ex_win, NULL, delta);
        BYTE triggered = *((BYTE *)ex_win + 0x24);
        BYTE still_open = *((BYTE *)ex_win + 0x25);
        if (!g_ex_sent && (triggered || !still_open)) {
            DWORD key = triggered ? *GLOB_EX_KEY : 0;
            int fr = triggered ? *(int *)((BYTE *)ex_win + 0x04) : 0;
            rec_emit_ex(g_ex_side, key, fr);
            if (g_gk_active) {
                SbxGekkoInput in;
                pvp_zero(&in, sizeof(in));
                in.kind     = SBX_IN_EX;
                in.seq      = g_ex_seq;
                in.ex_key   = key;
                in.ex_frame = (INT32)fr;
                gekko_enqueue_local(&in);
            } else {
                char buf[128];
                int pos = 0;
                pos = pvp_append_str(buf, pos, sizeof(buf), "LOCAL_EX ");
                pos = pvp_append_uint(buf, pos, sizeof(buf), g_ex_seq);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_int(buf, pos, sizeof(buf), g_ex_side);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_uint(buf, pos, sizeof(buf), key);
                pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                pos = pvp_append_int(buf, pos, sizeof(buf), fr);
                ipc_send_line(buf);
            }
            g_ex_sent = TRUE;
            ++g_ex_seq;
            g_ex_active = FALSE;
        }
        return res;
    } else {
        /* Remote side is attacking: wait for NET_EX before advancing window */
        BOOL have = FALSE;
        DWORD r_key = 0;
        int r_fr = 0;
        EnterCriticalSection(&g_lock);
        if (g_net_ex.valid && g_net_ex.seq == g_ex_seq) {
            have = TRUE;
            r_key = g_net_ex.ex_key;
            r_fr = g_net_ex.trigger_frame;
        }
        LeaveCriticalSection(&g_lock);

        if (!have && !g_net_aborted) {
            return 0; /* pause EX countdown cleanly */
        }

        if (have && r_key != 0 && *((BYTE *)ex_win + 0x24) == 0) {
            int cur_fr = *(int *)((BYTE *)ex_win + 0x04);
            if (cur_fr >= r_fr) {
                *GLOB_EX_KEY = r_key;
                *GLOB_EX_TRIGGERED = 1;
                g_injecting_remote_ex = TRUE;
            }
        }

        {
            int res = orig_upd(ex_win, NULL, delta);
            if (*((BYTE *)ex_win + 0x24) != 0 || *((BYTE *)ex_win + 0x25) == 0) {
                rec_emit_ex(g_ex_side, r_key, r_fr);
                EnterCriticalSection(&g_lock);
                g_net_ex.valid = FALSE;
                LeaveCriticalSection(&g_lock);
                ++g_ex_seq;
                g_ex_active = FALSE;
            }
            return res;
        }
    }
}

/* ---------- Main Loop & Battle Lockstep Tick Hooks ---------- */

static BOOL launch_vscpu_battle_now(void) {
    BYTE ok;
    /* Close VS CPU Character Select / Stage Select if open */
    ((void (__cdecl *)(void))FN_CHAR_SELECT_FREE)();
    ((void (__cdecl *)(void))FN_STAGE_SELECT_FREE)();
    /* Clear ADV/menu text overlays just like script opcode 0x004166F4 */
    ((void (__cdecl *)(void))FN_PRE_BTL_CLEAR1)();
    ((void (__cdecl *)(void))FN_PRE_BTL_CLEAR2)();

    ok = ((BYTE (__cdecl *)(DWORD *))FN_START_VSCPU_BTL)(GLOB_VSCPU_OUTFLAG);
    if (ok) {
        *GLOB_MAIN_STATE = 0x63u;
        if (g_log) g_log("PvP: launched directly into battle (state 0x63, skipped char/stage select).\r\n");
        return TRUE;
    }
    if (g_log) g_log("PvP: StartVsCpuBattle failed during direct launch.\r\n");
    return FALSE;
}

static BYTE __cdecl detour_char_select_tick(int dt) {
    BOOL skip = FALSE;
    EnterCriticalSection(&g_lock);
    if (g_armed && g_cfg.mode != PVP_OFF &&
        g_cfg.roster_count[0] > 0 && g_cfg.roster_count[1] > 0) {
        skip = TRUE;
        g_pending_launch = FALSE;
    }
    LeaveCriticalSection(&g_lock);
    if (skip && launch_vscpu_battle_now()) {
        return 0; /* keep *GLOB_MAIN_STATE = 0x63 intact */
    }
    return ((BYTE (__cdecl *)(int))FN_CHAR_SELECT_TICK)(dt);
}

static BYTE __cdecl detour_stage_select_tick(int dt) {
    BOOL skip = FALSE;
    EnterCriticalSection(&g_lock);
    if (g_armed && g_cfg.mode != PVP_OFF &&
        g_cfg.roster_count[0] > 0 && g_cfg.roster_count[1] > 0) {
        skip = TRUE;
        g_pending_launch = FALSE;
    }
    LeaveCriticalSection(&g_lock);
    if (skip && launch_vscpu_battle_now()) {
        return 0;
    }
    return ((BYTE (__cdecl *)(int))FN_STAGE_SELECT_TICK)(dt);
}

static void load_user32_helpers(void) {
    HMODULE u32;
    if (g_u32.loaded) return;
    u32 = GetModuleHandleA("user32.dll");
    if (!u32) u32 = LoadLibraryA("user32.dll");
    if (!u32) return;
    if (!g_get_async_key_state) {
        g_get_async_key_state = (fn_get_async_key_state_t)(UINT_PTR)GetProcAddress(u32, "GetAsyncKeyState");
    }
    g_u32.GetForegroundWindow      = (fn_GetForegroundWindow_t)(UINT_PTR)GetProcAddress(u32, "GetForegroundWindow");
    g_u32.GetWindowThreadProcessId = (fn_GetWindowThreadProcessId_t)(UINT_PTR)GetProcAddress(u32, "GetWindowThreadProcessId");
    g_u32.GetCursorPos             = (fn_GetCursorPos_t)(UINT_PTR)GetProcAddress(u32, "GetCursorPos");
    g_u32.ScreenToClient           = (fn_ScreenToClient_t)(UINT_PTR)GetProcAddress(u32, "ScreenToClient");
    g_u32.GetClientRect            = (fn_GetClientRect_t)(UINT_PTR)GetProcAddress(u32, "GetClientRect");
    g_u32.PostMessageA             = (fn_PostMessageA_t)(UINT_PTR)GetProcAddress(u32, "PostMessageA");
    g_u32.loaded = TRUE;
}

static BOOL pm_key_down(int vk) {
    if (!g_get_async_key_state) return FALSE;
    return (g_get_async_key_state(vk) & 0x8000) != 0;
}

static void post_menu_open(int mode, int winner) {
    load_user32_helpers();
    g_last_battle_mode = mode;
    g_post_menu_active = TRUE;
    g_post_menu_frames = 0;
    g_hud.visible = FALSE;
    g_hud.post_menu_visible = TRUE;
    g_hud.post_menu_mode = mode;
    g_hud.post_menu_winner = winner;
    g_hud.post_menu_sel = 0;
    g_hud.post_rematch_waiting = FALSE;

    g_pm_up_prev   = pm_key_down(VK_UP) || pm_key_down('W');
    g_pm_down_prev = pm_key_down(VK_DOWN) || pm_key_down('S');
    g_pm_ok_prev   = pm_key_down(VK_RETURN) || pm_key_down(VK_SPACE) || pm_key_down('Z');
    g_pm_k1_prev   = pm_key_down('1');
    g_pm_k2_prev   = pm_key_down('2');
    g_pm_k3_prev   = pm_key_down('3');
    g_pm_esc_prev  = pm_key_down(VK_ESCAPE);
    g_pm_lmb_prev  = pm_key_down(VK_LBUTTON);
}

static void post_menu_execute(int choice, HWND fg_hwnd) {
    if (choice == 0) {
        /* Quick Rematch / Replay Again */
        if (g_last_battle_mode == PVP_NET_HOST || g_last_battle_mode == PVP_NET_GUEST) {
            if (!g_hud.post_rematch_waiting) {
                g_hud.post_rematch_waiting = TRUE;
                ipc_send_line("REMATCH_REQ");
                if (g_log) g_log("PvP: requested online rematch from post-match overlay.\r\n");
            }
            return;
        }
        g_post_menu_active = FALSE;
        g_hud.post_menu_visible = FALSE;
        EnterCriticalSection(&g_lock);
        g_cfg.mode = g_last_battle_mode;
        g_armed = TRUE;
        if (g_last_battle_mode != PVP_REPLAY) {
            g_cfg.seed = (GetTickCount() ^ (g_winmain_frames * 2654435761u)) | 1u;
        }
        g_rep_turn_pos = 0;
        g_rep_rumble_pos = 0;
        g_rep_ex_pos = 0;
        LeaveCriticalSection(&g_lock);
        ipc_send_line("REMATCH_LOCAL");
        if (g_log) g_log("PvP: quick rematch triggered from post-match overlay.\r\n");
        launch_vscpu_battle_now();
    } else if (choice == 1) {
        /* Return to Title Screen */
        g_post_menu_active = FALSE;
        g_hud.post_menu_visible = FALSE;
        if (g_log) g_log("PvP: returning to Title Screen from post-match overlay.\r\n");
    } else if (choice == 2) {
        /* Exit Game */
        g_post_menu_active = FALSE;
        g_hud.post_menu_visible = FALSE;
        if (g_bgm_stop_ok && *GLOB_BGM_READY != 0) {
            ((fn_bgm_stop_t)FN_BGM_STOP)();
        }
        ipc_send_line("EXIT_GAME");
        if (g_log) g_log("PvP: exiting game from post-match overlay.\r\n");
        if (fg_hwnd && g_u32.PostMessageA) {
            g_u32.PostMessageA(fg_hwnd, WM_CLOSE, 0, 0);
        } else {
            ExitProcess(0);
        }
    }
}

static void post_menu_tick(void) {
    HWND fg = NULL;
    DWORD pid = 0;
    BOOL focused = FALSE;
    BOOL k_up, k_down, k_ok, k_1, k_2, k_3, k_esc, k_lmb;

    ++g_post_menu_frames;
    load_user32_helpers();

    if (g_u32.GetForegroundWindow && g_u32.GetWindowThreadProcessId) {
        fg = g_u32.GetForegroundWindow();
        if (fg) {
            g_u32.GetWindowThreadProcessId(fg, &pid);
            focused = (pid == GetCurrentProcessId());
        }
    }

    k_up   = focused && (pm_key_down(VK_UP) || pm_key_down('W'));
    k_down = focused && (pm_key_down(VK_DOWN) || pm_key_down('S'));
    k_ok   = focused && (pm_key_down(VK_RETURN) || pm_key_down(VK_SPACE) || pm_key_down('Z'));
    k_1    = focused && pm_key_down('1');
    k_2    = focused && pm_key_down('2');
    k_3    = focused && pm_key_down('3');
    k_esc  = focused && pm_key_down(VK_ESCAPE);
    k_lmb  = focused && pm_key_down(VK_LBUTTON);

    if (focused && g_post_menu_frames >= 18) {
        /* Mouse hover + left-click hit test */
        if (fg && g_u32.GetCursorPos && g_u32.ScreenToClient && g_u32.GetClientRect &&
            g_hud.post_vp_w > 0 && g_hud.post_vp_h > 0) {
            POINT pt;
            RECT rc;
            if (g_u32.GetCursorPos(&pt) && g_u32.ScreenToClient(fg, &pt) && g_u32.GetClientRect(fg, &rc)) {
                int cw = rc.right - rc.left;
                int ch = rc.bottom - rc.top;
                if (cw > 0 && ch > 0) {
                    int mx = (pt.x * g_hud.post_vp_w) / cw;
                    int my = (pt.y * g_hud.post_vp_h) / ch;
                    int i;
                    for (i = 0; i < 3; ++i) {
                        int bx = g_hud.post_btn_rect[i][0];
                        int by = g_hud.post_btn_rect[i][1];
                        int bw = g_hud.post_btn_rect[i][2];
                        int bh = g_hud.post_btn_rect[i][3];
                        if (bw > 0 && mx >= bx && mx < bx + bw && my >= by && my < by + bh) {
                            g_hud.post_menu_sel = i;
                            if (k_lmb && !g_pm_lmb_prev) {
                                g_pm_lmb_prev = k_lmb;
                                post_menu_execute(i, fg);
                                return;
                            }
                            break;
                        }
                    }
                }
            }
        }

        if (k_up && !g_pm_up_prev) {
            g_hud.post_menu_sel = (g_hud.post_menu_sel + 2) % 3;
        } else if (k_down && !g_pm_down_prev) {
            g_hud.post_menu_sel = (g_hud.post_menu_sel + 1) % 3;
        } else if (k_1 && !g_pm_k1_prev) {
            post_menu_execute(0, fg);
        } else if (k_2 && !g_pm_k2_prev) {
            post_menu_execute(1, fg);
        } else if ((k_3 && !g_pm_k3_prev) || (k_esc && !g_pm_esc_prev)) {
            post_menu_execute(2, fg);
        } else if (k_ok && !g_pm_ok_prev) {
            post_menu_execute(g_hud.post_menu_sel, fg);
        }
    }

    g_pm_up_prev   = k_up;
    g_pm_down_prev = k_down;
    g_pm_ok_prev   = k_ok;
    g_pm_k1_prev   = k_1;
    g_pm_k2_prev   = k_2;
    g_pm_k3_prev   = k_3;
    g_pm_esc_prev  = k_esc;
    g_pm_lmb_prev  = k_lmb;
}

/* Hook at 0x00461F57 (WinMain pause check 0x004056D0):
 * Vanilla SBXtream pauses both the main loop (0x004056DC) AND the frame clock
 * (WM_ACTIVATEAPP -> 0x00490970(1), which makes 0x00461FC3 skip Present()!)
 * whenever bit 0 of GLOB_PAUSE_INACTIVE (0x007F79C0) is set.
 * While PvP or 2-instance testing is active, keep bit 0 cleared and unpause the
 * clock/anim engine so both windows render at 60fps and sync GekkoNet cleanly
 * even when unfocused (while restoring the user's original bit when idle). */
static int __cdecl detour_check_win_pause(HWND hwnd) {
    BOOL keep_running = (g_allow_multi || g_armed || g_pvp_in_battle || g_pending_launch || g_post_menu_active);
    if (keep_running) {
        if (!g_pause_flag_saved) {
            g_orig_pause_bit = (BYTE)(*GLOB_PAUSE_INACTIVE & 1u);
            g_pause_flag_saved = TRUE;
        }
        *GLOB_PAUSE_INACTIVE = (BYTE)(*GLOB_PAUSE_INACTIVE & ~1u);
        if (g_unpause_fns_ok && (*GLOB_WIN_WAS_PAUSED != 0 || *GLOB_CLOCK_PAUSED != 0)) {
            ((void (__cdecl *)(int))FN_CLOCK_SET_PAUSED)(0);
            ((void (__cdecl *)(int))FN_ENGINE_PAUSE_ANIM)(0);
            *GLOB_WIN_WAS_PAUSED = 0;
        }
    } else if (g_pause_flag_saved) {
        *GLOB_PAUSE_INACTIVE = (BYTE)((*GLOB_PAUSE_INACTIVE & ~1u) | g_orig_pause_bit);
        g_pause_flag_saved = FALSE;
    }
    return ((fn_check_win_pause_t)FN_CHECK_WIN_PAUSE)(hwnd);
}

static DWORD __cdecl detour_winmain_tick(void) {
    if (!g_ipc_started) {
        g_ipc_started = TRUE;
        CreateThread(NULL, 0, ipc_server_thread, NULL, 0, NULL);
    }
    ++g_winmain_frames;

    if (g_hud.bgm_toast_frames > 0) {
        --g_hud.bgm_toast_frames;
    }

    /* Live BGM switch requested by Lobby (PLAY_BGM <key>) */
    if (g_pending_bgm_switch && g_bgm_fns_ok && *GLOB_BGM_READY != 0) {
        char req_key[MAX_BGM_KEY];
        pvp_zero(req_key, sizeof(req_key));
        EnterCriticalSection(&g_lock);
        if (g_pending_bgm_switch) {
            pvp_copy(req_key, g_pending_bgm_key, sizeof(req_key));
            g_pending_bgm_switch = FALSE;
        }
        LeaveCriticalSection(&g_lock);
        if (req_key[0]) {
            bgm_switch_now(req_key, NULL);
        }
    }

    /* Live in-game BGM cycling via F7 (Prev) / F8 (Next) */
    if (g_bgm_fns_ok && g_winmain_frames >= 30 && *GLOB_BGM_READY != 0) {
        if (!g_get_async_key_state) {
            HMODULE u32 = GetModuleHandleA("user32.dll");
            if (u32) g_get_async_key_state = (fn_get_async_key_state_t)(UINT_PTR)GetProcAddress(u32, "GetAsyncKeyState");
        }
        if (g_get_async_key_state) {
            BOOL f7 = (g_get_async_key_state(VK_F7) & 0x8000) != 0;
            BOOL f8 = (g_get_async_key_state(VK_F8) & 0x8000) != 0;
            if (f7 && !g_f7_prev) bgm_cycle_step(-1);
            if (f8 && !g_f8_prev) bgm_cycle_step(1);
            g_f7_prev = f7;
            g_f8_prev = f8;
        }
    }

    if (g_post_menu_active) {
        post_menu_tick();
    }

    /* Once boot/D3D9 has presented (~15 frames), honor direct LAUNCH requests
     * from the PvP Lobby by jumping straight into battle (state 0x63)! */
    if (g_pending_launch && g_winmain_frames >= 15 && (*GLOB_MAIN_STATE != 0x63u || g_post_menu_active)) {
        BOOL do_launch = FALSE;
        EnterCriticalSection(&g_lock);
        if (g_pending_launch && g_armed && g_cfg.mode != PVP_OFF &&
            g_cfg.roster_count[0] > 0 && g_cfg.roster_count[1] > 0) {
            g_pending_launch = FALSE;
            do_launch = TRUE;
        }
        LeaveCriticalSection(&g_lock);
        if (do_launch) {
            g_post_menu_active = FALSE;
            g_hud.post_menu_visible = FALSE;
            launch_vscpu_battle_now();
        }
    }
    return ((DWORD (__cdecl *)(void))FN_GET_FRAME_DT)();
}

static BYTE __cdecl detour_is_battle_active(void) {
    if (!g_ipc_started) {
        g_ipc_started = TRUE;
        CreateThread(NULL, 0, ipc_server_thread, NULL, 0, NULL);
    }
    if (g_pvp_in_battle && *GLOB_BATTLE_STATE == 0x14) {
        int finished_mode = g_pvp_mode;
        g_pvp_in_battle = FALSE;
        g_in_sim_step = FALSE;
        *GLOB_MANUAL_ENEMY = 0;
        sync_battle_options_end();
        gekko_session_stop();
        bgm_restore_after_battle();
        if (finished_mode != PVP_OFF) {
            post_menu_open(finished_mode, g_last_winner);
            return 1;
        }
    }
    if (g_post_menu_active) {
        return 1;
    }
    return ((fn_is_btl_active_t)FN_IS_BTL_ACTIVE)();
}

static void notify_battle_end(int winner) {
    fn_get_stage_param_t get_param = (fn_get_stage_param_t)FN_GET_STAGE_PARAM;
    char buf[160];
    int pos = 0;
    if (g_battle_end_sent) return;
    g_battle_end_sent = TRUE;
    g_last_winner = winner;
    pos = pvp_append_str(buf, pos, sizeof(buf), "BATTLE_END ");
    pos = pvp_append_int(buf, pos, sizeof(buf), winner);
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), get_param(0x05, 0));
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), get_param(0x06, 0));
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), get_param(0x0A, 0));
    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
    pos = pvp_append_uint(buf, pos, sizeof(buf), get_param(0x0B, 0));
    ipc_send_line(buf);
}

static DWORD __cdecl detour_battle_update(int dt) {
    DWORD st = *GLOB_BATTLE_STATE;

    /* Hold battle frame cleanly while Post-Match Menu (Quick Rematch / Title / Exit) is open */
    if (g_post_menu_active) {
        return 0;
    }

    /* Deterministic 1-frame step across Hotseat, Netplay, and Replay so local
     * recordings play back frame-accurately in-engine (leave VS CPU at native dt). */
    if (g_pvp_in_battle && g_pvp_mode != PVP_OFF && g_pvp_mode != PVP_VS_CPU) {
        dt = 0;
    }

    /* Local Hotseat 2P: observe Rumble picks in state 0x0B -> emit REC_RUMBLE on exit */
    if (g_pvp_in_battle && g_pvp_mode == PVP_LOCAL_HOTSEAT) {
        if (st == 0x0B) {
            void *ui = *GLOB_CMD_UI;
            if (ui) {
                g_hotseat_rmb_p1 = *(int *)((BYTE *)ui + 0x4E8);
                g_hotseat_rmb_p2 = *(int *)((BYTE *)ui + 0x4EC);
            }
        } else if (g_hotseat_prev_st == 0x0B && st == 0x0D) {
            rec_emit_rumble(g_hotseat_rmb_p1, g_hotseat_rmb_p2);
        }
        g_hotseat_prev_st = st;
    }

    /* Local Replay Playback (mode = PVP_REPLAY): auto-commit turns & rumbles */
    if (g_pvp_in_battle && g_pvp_mode == PVP_REPLAY) {
        if (st == 0x0A) {
            int side = ((fn_get_active_side_t)FN_GET_ACTIVE_SIDE)();
            g_in_sim_step = TRUE;
            if (g_rep_turn_pos < g_rep_turn_count) {
                RepTurn rt = g_rep_turns[g_rep_turn_pos++];
                g_hud.replay_turn = g_rep_turn_pos;
                commit_remote_turn(side, rt.cmd, rt.leader_idx, rt.target_idx);
            } else {
                commit_remote_turn(side, 3, 0, 0); /* end of recorded turns -> Guard */
            }
            g_in_sim_step = FALSE;
            return 0;
        }
        if (st == 0x0B) {
            int p1 = 0, p2 = 0;
            if (g_rep_rumble_pos < g_rep_rumble_count) {
                p1 = g_rep_rumbles[g_rep_rumble_pos].p1_leader;
                p2 = g_rep_rumbles[g_rep_rumble_pos].p2_leader;
                ++g_rep_rumble_pos;
            }
            g_in_sim_step = TRUE;
            commit_rumble_picks(p1, p2);
            g_in_sim_step = FALSE;
            return 0;
        }
    }

    if (g_pvp_in_battle && (g_pvp_mode == PVP_NET_HOST || g_pvp_mode == PVP_NET_GUEST)) {
        BOOL gk_adv = TRUE;

        /* Lockstep deterministic 1-frame step (dt=0 -> dt+1 = 1 frame) */
        dt = 0;

        /* Phase A: Pre-battle asset loading (BattleState 0x00..0x04).
         * Background disk loader thread [0x0083C118] finishes at different
         * frame counts on each PC, so run loading locally (suppressing click
         * skips and keeping g_in_sim_step=FALSE) until BattleState reaches
         * >= 0x05, then handshake GekkoNet at that synchronized barrier! */
        if (st < 0x05u) {
            *GLOB_EX_TRIGGERED = 0;
            *GLOB_BTL_CLICK_SKIP = 0;
            g_in_sim_step = FALSE;
            return ((fn_btl_update_t)FN_BTL_UPDATE)(dt);
        }

        if (g_gk_deferred_start) {
            g_gk_deferred_start = FALSE;
            g_load_rng_seeded = FALSE;
            g_rng_state = g_cfg.seed ? g_cfg.seed : 0x1337C0DEu;
            g_rng_calls = 0;
            g_rng_seeded = TRUE;
            if (g_log) {
                char bmsg[128];
                int bp = 0;
                bp = pvp_append_str(bmsg, bp, sizeof(bmsg), "PvP: post-load barrier st=");
                bp = pvp_append_uint(bmsg, bp, sizeof(bmsg), st);
                bp = pvp_append_str(bmsg, bp, sizeof(bmsg), " load_rng=");
                bp = pvp_append_uint(bmsg, bp, sizeof(bmsg), g_load_rng_calls);
                bp = pvp_append_str(bmsg, bp, sizeof(bmsg), "\r\n");
                g_log(bmsg);
            }
            gekko_session_start();
            return 0;
        }

        /* Phase B: Step GekkoNet UDP lockstep session every tick */
        if (g_gk_active) {
            gk_adv = gekko_step_frame();
            if (!g_gk_started && !g_net_aborted) {
                return 0; /* hold at BattleState 0x05/0x06 while GekkoNet handshakes */
            }
            if (g_log && st != g_trace_prev_st && g_trace_st_count < 60) {
                char smsg[160];
                int sp = 0;
                g_trace_prev_st = st;
                ++g_trace_st_count;
                sp = pvp_append_str(smsg, sp, sizeof(smsg), "PvP: ST f=");
                sp = pvp_append_int(smsg, sp, sizeof(smsg), g_gk_frame);
                sp = pvp_append_str(smsg, sp, sizeof(smsg), " st=");
                sp = pvp_append_uint(smsg, sp, sizeof(smsg), st);
                sp = pvp_append_str(smsg, sp, sizeof(smsg), " act0=");
                sp = pvp_append_hex(smsg, sp, sizeof(smsg), ((const DWORD *)0x00838B38u)[0]);
                sp = pvp_append_str(smsg, sp, sizeof(smsg), " act1=");
                sp = pvp_append_hex(smsg, sp, sizeof(smsg), ((const DWORD *)0x00838B38u)[1]);
                sp = pvp_append_str(smsg, sp, sizeof(smsg), " rng=");
                sp = pvp_append_uint(smsg, sp, sizeof(smsg), g_rng_calls);
                sp = pvp_append_str(smsg, sp, sizeof(smsg), "\r\n");
                g_log(smsg);
            }
        }

        /* Suppress local click/button skip during READY...GO! (State 0x06) so
         * focusing a window never triggers an unsynced Start Bonus minigame. */
        if (st == 0x06u) {
            *GLOB_EX_TRIGGERED = 0;
            *GLOB_BTL_CLICK_SKIP = 0;
        }

        /* State 0x0A: Command Selection */
        if (st == 0x0A) {
            int side = ((fn_get_active_side_t)FN_GET_ACTIVE_SIDE)();
            if (side != g_local_side) {
                BOOL have = FALSE;
                NetTurnPkt pkt;
                pvp_zero(&pkt, sizeof(pkt));

                /* Tick visual BattleAnim queue (e.g. GO fade-out) on confirmed frames
                 * identically to the active player so GO never freezes on screen. */
                if ((!g_gk_active || gk_adv) && g_btl_anim_tick_ok) {
                    g_in_sim_step = FALSE;
                    ((void (__cdecl *)(int))FN_BTL_ANIM_TICK)(dt);
                }

                if (!g_gk_active && !g_wait_turn_sent) {
                    char buf[128];
                    int pos = 0;
                    pos = pvp_append_str(buf, pos, sizeof(buf), "WAIT_TURN ");
                    pos = pvp_append_uint(buf, pos, sizeof(buf), g_turn_seq);
                    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                    pos = pvp_append_int(buf, pos, sizeof(buf), side);
                    pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                    pos = pvp_append_hex(buf, pos, sizeof(buf), compute_state_hash());
                    ipc_send_line(buf);
                    g_wait_turn_sent = TRUE;
                }

                EnterCriticalSection(&g_lock);
                if (g_net_turn.valid && g_net_turn.seq == g_turn_seq) {
                    pkt = g_net_turn;
                    g_net_turn.valid = FALSE;
                    have = TRUE;
                }
                LeaveCriticalSection(&g_lock);

                if (have) {
                    g_in_sim_step = TRUE;
                    commit_remote_turn(side, pkt.cmd, pkt.leader_idx, pkt.target_idx);
                    g_in_sim_step = FALSE;
                    g_wait_turn_sent = FALSE;
                    ++g_turn_seq;
                } else if (g_net_aborted) {
                    /* Fallback cleanly to Guard so game does not hang */
                    g_in_sim_step = TRUE;
                    commit_remote_turn(side, 3, 0, 0);
                    g_in_sim_step = FALSE;
                    g_wait_turn_sent = FALSE;
                    ++g_turn_seq;
                }
                return 0;
            }
        } else {
            g_wait_turn_sent = FALSE;
        }

        /* State 0x0B: Secret Simultaneous Rumble Leader Select */
        if (st == 0x0B) {
            if (g_gk_active && !g_net_aborted && !gk_adv) {
                return 0;
            }
            if (g_rumble_phase == 0) {
                void *ui = *GLOB_CMD_UI;
                /* Suppress the built-in sequential state 7->8 transition while local picks */
                *GLOB_MANUAL_ENEMY = 0;
                g_in_sim_step = FALSE;

                if (ui == NULL) {
                    DWORD r = ((fn_btl_update_t)FN_BTL_UPDATE)(dt);
                    ui = *GLOB_CMD_UI;
                    if (ui && g_local_side == 1 && !g_guest_rumble_switched) {
                        /* Switch Guest directly to Side 1 Rumble Leader Select (state 8).
                         * FN_CMD_UI_OPEN_LEADER(ui, is_friend, update_panel): 0 = Side 1 (Enemy),
                         * 1 = refresh BattleCommandPanel with Side 1's Rumble candidates. */
                        ((fn_cmd_ui_open_leader_t)FN_CMD_UI_OPEN_LEADER)(ui, NULL, 0, 1);
                        ((fn_cmd_ui_set_state_t)FN_CMD_UI_SET_STATE)(ui, NULL, 8);
                        g_guest_rumble_switched = TRUE;
                    }
                    if (!ui || ((fn_cmd_ui_get_state_t)FN_CMD_UI_GET_STATE)(ui, NULL) != 0) {
                        return r;
                    }
                    /* Fall through if single-unit side auto-picked (state == 0 immediately) */
                } else if (g_cmd_ui_fns_ok) {
                    /* Drive CommandUI directly (matches 0x004C67D4..0x004C67E9) WITHOUT
                     * letting FN_BTL_UPDATE fall through 0x004C6801 and commit Rumble
                     * prematurely before both peers' SBX_IN_RUMBLE arrive! */
                    if (g_btl_anim_tick_ok) {
                        ((void (__cdecl *)(int))FN_BTL_ANIM_TICK)(dt);
                    }
                    if (*GLOB_BTL_CLICK_SKIP != 0) {
                        ((fn_cmd_ui_on_click_t)FN_CMD_UI_ON_CLICK)(ui, NULL);
                        *GLOB_BTL_CLICK_SKIP = 0;
                    }
                    ((fn_cmd_ui_update_t)FN_CMD_UI_UPDATE)(ui, NULL, dt);
                    *GLOB_EX_TRIGGERED = 0;
                    ui = *GLOB_CMD_UI;
                }

                if (ui && ((fn_cmd_ui_get_state_t)FN_CMD_UI_GET_STATE)(ui, NULL) == 0) {
                    /* Local pick finished! Capture and hold until BOTH picks are confirmed */
                    g_local_rumble_pick = (g_local_side == 0)
                        ? *(int *)((BYTE *)ui + 0x4E8)
                        : *(int *)((BYTE *)ui + 0x4EC);
                    ((fn_cmd_ui_dtor_t)FN_CMD_UI_DTOR)(ui, NULL);
                    ((fn_op_delete_t)FN_OP_DELETE)(ui);
                    *GLOB_CMD_UI = NULL;

                    if (g_log) {
                        char rmsg[128];
                        int rp = 0;
                        rp = pvp_append_str(rmsg, rp, sizeof(rmsg), "PvP: LOCAL_RUMBLE f=");
                        rp = pvp_append_int(rmsg, rp, sizeof(rmsg), g_gk_frame);
                        rp = pvp_append_str(rmsg, rp, sizeof(rmsg), " seq=");
                        rp = pvp_append_uint(rmsg, rp, sizeof(rmsg), g_rumble_seq);
                        rp = pvp_append_str(rmsg, rp, sizeof(rmsg), " pick=");
                        rp = pvp_append_int(rmsg, rp, sizeof(rmsg), g_local_rumble_pick);
                        rp = pvp_append_str(rmsg, rp, sizeof(rmsg), "\r\n");
                        g_log(rmsg);
                    }

                    if (g_gk_active) {
                        SbxGekkoInput in;
                        pvp_zero(&in, sizeof(in));
                        in.kind       = SBX_IN_RUMBLE;
                        in.leader_idx = (INT8)g_local_rumble_pick;
                        in.seq        = g_rumble_seq;
                        gekko_enqueue_local(&in);
                        g_gk_hold_local_rumble = TRUE;
                    } else {
                        char buf[128];
                        int pos = 0;
                        pos = pvp_append_str(buf, pos, sizeof(buf), "LOCAL_RUMBLE ");
                        pos = pvp_append_uint(buf, pos, sizeof(buf), g_rumble_seq);
                        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                        pos = pvp_append_int(buf, pos, sizeof(buf), g_local_side);
                        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                        pos = pvp_append_int(buf, pos, sizeof(buf), g_local_rumble_pick);
                        pos = pvp_append_str(buf, pos, sizeof(buf), " ");
                        pos = pvp_append_hex(buf, pos, sizeof(buf), compute_state_hash());
                        ipc_send_line(buf);
                    }

                    g_rumble_phase = 1;
                    g_guest_rumble_switched = FALSE;
                }
                return 0;
            } else {
                /* Phase 1: waiting for BOTH local & remote Rumble picks to be confirmed */
                BOOL have = FALSE;
                int remote_pick = 0;

                if (g_btl_anim_tick_ok) {
                    g_in_sim_step = FALSE;
                    ((void (__cdecl *)(int))FN_BTL_ANIM_TICK)(dt);
                }

                EnterCriticalSection(&g_lock);
                if (g_net_rumble.valid && g_net_rumble.seq == g_rumble_seq) {
                    remote_pick = g_net_rumble.leader_idx;
                    have = TRUE;
                }
                LeaveCriticalSection(&g_lock);

                if ((have && (!g_gk_active || !g_gk_hold_local_rumble)) || g_net_aborted) {
                    int p1_pick = (g_local_side == 0) ? g_local_rumble_pick : remote_pick;
                    int p2_pick = (g_local_side == 1) ? g_local_rumble_pick : remote_pick;
                    EnterCriticalSection(&g_lock);
                    g_net_rumble.valid = FALSE;
                    LeaveCriticalSection(&g_lock);
                    *GLOB_MANUAL_ENEMY = 1;
                    g_in_sim_step = TRUE;
                    commit_rumble_picks(p1_pick, p2_pick);
                    g_in_sim_step = FALSE;
                    g_rumble_phase = 0;
                    g_gk_hold_local_rumble = FALSE;
                    ++g_rumble_seq;
                }
                return 0;
            }
        }

        /* Non-menu frames under GekkoNet: hold until confirmed advance + local turn delay match */
        if (g_gk_active && !g_net_aborted) {
            if (g_gk_release_skip_tick) {
                g_gk_release_skip_tick = FALSE;
                return 0;
            }
            if (g_gk_hold_local_turn || !gk_adv) {
                return 0;
            }
        }
    }

    /* Suppress click-skip during intro/READY..GO in Replay too for frame accuracy */
    if (g_pvp_in_battle && g_pvp_mode == PVP_REPLAY && (st < 0x05u || st == 0x06u)) {
        *GLOB_EX_TRIGGERED = 0;
        *GLOB_BTL_CLICK_SKIP = 0;
    }

    /* Report battle outcomes and show each player their own Win/Lose screen:
     * - Online PvP: winner gets Victory Result & Ranking (0x0F) with their own
     *   team & stats; loser gets Defeat (0x10).
     * - Local Hotseat / Replay: redirect 2P win (0x10) to Result & Ranking (0x0F)
     *   with Side 1's team & stats. */
    if (g_pvp_in_battle) {
        if (st == 0x0E) {
            /* Match is already decided at KO transition (0x0E): stop GekkoNet
             * cleanly before 0x0F/0x10 so neither peer sees a false disconnect. */
            if (g_gk_active) gekko_session_stop();
        } else if (st == 0x0F && !g_p2_win_result) {
            notify_battle_end(0); /* Side 0 (Host/P1) wins */
            if (g_gk_active) gekko_session_stop();
            if (g_pvp_mode == PVP_NET_GUEST) {
                /* Guest (P2) lost -> push Defeat queue (0x27, 0x28, 0x29) and
                 * enter BattleState 0x10 (matches 0x004C8A66..0x004C8A83). */
                fn_btl_push_queue_t push_q = (fn_btl_push_queue_t)FN_BTL_PUSH_QUEUE;
                g_p1_win_defeat = TRUE;
                ((fn_btl_clear_queue_t)FN_BTL_CLEAR_QUEUE)();
                push_q(0x27u);
                push_q(0x28u);
                push_q(0x29u);
                *GLOB_BATTLE_STATE = 0x10u;
                return 0;
            }
        } else if (st == 0x10 && !g_p1_win_defeat) {
            notify_battle_end(1); /* Side 1 (Guest/P2) wins */
            if (g_gk_active) gekko_session_stop();
            if (g_pvp_mode == PVP_NET_GUEST ||
                g_pvp_mode == PVP_LOCAL_HOTSEAT ||
                g_pvp_mode == PVP_REPLAY) {
                /* Winner (P2 on Guest, or 2P in Hotseat/Replay) -> show Victory
                 * Result & Ranking (0x0F) with Side 1's characters & stats. */
                g_p2_win_result = TRUE;
                ((fn_btl_clear_queue_t)FN_BTL_CLEAR_QUEUE)();
                *GLOB_BATTLE_STATE = 0x0Fu;
                return 0;
            }
        } else if (st == 0x11) {
            notify_battle_end(2); /* Draw / Time-up */
            if (g_gk_active) gekko_session_stop();
        }
    }

    /* Isolate deterministic battle simulation RNG from cosmetic RenderFrame /
     * BattleEffectTick / BattleCommandUI RNG! */
    {
        DWORD res;
        BOOL use_det_rng = (g_pvp_in_battle && g_pvp_mode != PVP_OFF &&
                            st >= 0x05u && st != 0x0Au && st != 0x0Bu);
        g_in_sim_step = use_det_rng;
        res = ((fn_btl_update_t)FN_BTL_UPDATE)(dt);
        g_in_sim_step = FALSE;
        return res;
    }
}

/* ---------- Crash / Exit Diagnostics ---------- */

static volatile LONG g_crash_logs = 0;

static void diag_log_kv_hex(char *buf, int *pos, int cap, const char *k, DWORD v) {
    *pos = pvp_append_str(buf, *pos, cap, k);
    *pos = pvp_append_hex(buf, *pos, cap, v);
}

static LONG CALLBACK pvp_vectored_crash_logger(EXCEPTION_POINTERS *ep) {
    DWORD code;
    if (!ep || !ep->ExceptionRecord || !ep->ContextRecord || !g_log) return EXCEPTION_CONTINUE_SEARCH;
    code = ep->ExceptionRecord->ExceptionCode;
    if (code != 0xC0000005u && code != 0xC000001Du && code != 0xC0000094u &&
        code != 0xC00000FDu && code != 0xC0000096u && code != 0xC0000409u &&
        code != 0xC0000374u && code != 0xC000008Cu) {
        return EXCEPTION_CONTINUE_SEARCH;
    }
    if (InterlockedIncrement(&g_crash_logs) > 6) return EXCEPTION_CONTINUE_SEARCH;
    {
        CONTEXT *c = ep->ContextRecord;
        char buf[512];
        char mod_name[MAX_PATH];
        HMODULE mod = NULL;
        int pos = 0;
        DWORD i, found = 0;
        DWORD *sp = (DWORD *)(UINT_PTR)c->Esp;

        mod_name[0] = 0;
        if (GetModuleHandleExA(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                               (LPCSTR)(UINT_PTR)c->Eip, &mod) && mod) {
            GetModuleFileNameA(mod, mod_name, MAX_PATH);
        }

        pos = pvp_append_str(buf, pos, sizeof(buf), "PvP: CRASH code=");
        pos = pvp_append_hex(buf, pos, sizeof(buf), code);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " eip=", c->Eip);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " mod_base=", (DWORD)(UINT_PTR)mod);
        if (code == 0xC0000005u && ep->ExceptionRecord->NumberParameters >= 2) {
            diag_log_kv_hex(buf, &pos, sizeof(buf), " rw=", (DWORD)ep->ExceptionRecord->ExceptionInformation[0]);
            diag_log_kv_hex(buf, &pos, sizeof(buf), " addr=", (DWORD)ep->ExceptionRecord->ExceptionInformation[1]);
        }
        pos = pvp_append_str(buf, pos, sizeof(buf), " tid=");
        pos = pvp_append_uint(buf, pos, sizeof(buf), GetCurrentThreadId());
        pos = pvp_append_str(buf, pos, sizeof(buf), (GetCurrentThreadId() == g_main_tid) ? "(main)" : "(other)");
        pos = pvp_append_str(buf, pos, sizeof(buf), " f=");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_gk_frame);
        pos = pvp_append_str(buf, pos, sizeof(buf), " st=");
        pos = pvp_append_uint(buf, pos, sizeof(buf), *GLOB_BATTLE_STATE);
        pos = pvp_append_str(buf, pos, sizeof(buf), " mode=");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_pvp_mode);
        pos = pvp_append_str(buf, pos, sizeof(buf), " mod=");
        pos = pvp_append_str(buf, pos, sizeof(buf), mod_name);
        pos = pvp_append_str(buf, pos, sizeof(buf), "\r\n");
        g_log(buf);

        pos = 0;
        diag_log_kv_hex(buf, &pos, sizeof(buf), "PvP: CRASH regs eax=", c->Eax);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " ebx=", c->Ebx);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " ecx=", c->Ecx);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " edx=", c->Edx);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " esi=", c->Esi);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " edi=", c->Edi);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " ebp=", c->Ebp);
        diag_log_kv_hex(buf, &pos, sizeof(buf), " esp=", c->Esp);
        pos = pvp_append_str(buf, pos, sizeof(buf), "\r\n");
        g_log(buf);

        /* Scan the top of the stack for return addresses inside SBXtream.exe .text */
        if (code != 0xC00000FDu && sp) {
            pos = pvp_append_str(buf, 0, sizeof(buf), "PvP: CRASH stack");
            for (i = 0; i < 96 && found < 16; ++i) {
                DWORD v = sp[i];
                if (v >= 0x00401000u && v < 0x00521000u) {
                    diag_log_kv_hex(buf, &pos, sizeof(buf), " ", v);
                    ++found;
                }
            }
            pos = pvp_append_str(buf, pos, sizeof(buf), "\r\n");
            g_log(buf);
        }
    }
    return EXCEPTION_CONTINUE_SEARCH;
}

void pvp_on_process_detach(BOOL process_exiting) {
    if (!g_log) return;
    {
        char buf[192];
        int pos = 0;
        pos = pvp_append_str(buf, pos, sizeof(buf), "PvP: PROCESS_DETACH exiting=");
        pos = pvp_append_int(buf, pos, sizeof(buf), process_exiting ? 1 : 0);
        pos = pvp_append_str(buf, pos, sizeof(buf), " f=");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_gk_frame);
        pos = pvp_append_str(buf, pos, sizeof(buf), " st=");
        pos = pvp_append_uint(buf, pos, sizeof(buf), *GLOB_BATTLE_STATE);
        pos = pvp_append_str(buf, pos, sizeof(buf), " mode=");
        pos = pvp_append_int(buf, pos, sizeof(buf), g_pvp_mode);
        pos = pvp_append_str(buf, pos, sizeof(buf), " crashes=");
        pos = pvp_append_int(buf, pos, sizeof(buf), (INT32)g_crash_logs);
        pos = pvp_append_str(buf, pos, sizeof(buf), "\r\n");
        g_log(buf);
    }
}

/* ---------- Installation (Signature-Verified) ---------- */

BOOL install_pvp_mod(void (*log_fn)(const char *), void (*log_hex_fn)(const char *, DWORD)) {
    static const BYTE sig_mutex_jne[8]   = { 0x3D, 0xB7, 0x00, 0x00, 0x00, 0x75, 0x23, 0x6A };
    static const BYTE sig_win_pause[5]   = { 0xE8, 0x74, 0x37, 0xFA, 0xFF };
    static const BYTE sig_winmain_tick[5]= { 0xE8, 0x9A, 0xE9, 0x02, 0x00 };
    static const BYTE sig_rng_mod[7]     = { 0x56, 0xFF, 0x15, 0x50, 0x13, 0x52, 0x00 };
    static const BYTE sig_direct_rand[5] = { 0xE8, 0x7E, 0x43, 0x06, 0x00 };
    static const BYTE sig_is_btl[5]      = { 0xE8, 0xBC, 0xB4, 0x0A, 0x00 };
    static const BYTE sig_btl_upd[5]     = { 0xE8, 0x11, 0xC5, 0x0A, 0x00 };
    static const BYTE sig_char_sel[5]    = { 0xE8, 0x75, 0xDE, 0x0C, 0x00 };
    static const BYTE sig_stage_sel[5]   = { 0xE8, 0x4F, 0xFC, 0x0C, 0x00 };
    static const BYTE sig_vscpu_setup[5] = { 0xE8, 0x2F, 0x08, 0xFF, 0xFF };
    static const BYTE sig_vscpu_init[5]  = { 0xE8, 0x3F, 0x7F, 0x00, 0x00 };
    static const BYTE sig_cmd_dtor[5]    = { 0xE8, 0x1B, 0x27, 0x01, 0x00 };
    static const BYTE sig_ex_gate1[5]    = { 0xE8, 0x5F, 0x5A, 0x01, 0x00 };
    static const BYTE sig_ex_upd[5]      = { 0xE8, 0x60, 0x82, 0xFD, 0xFF };
    static const BYTE sig_ex_gate2[5]    = { 0xE8, 0x1E, 0x59, 0x01, 0x00 };
    static const BYTE sig_unit_load_t[5] = { 0xE8, 0x0C, 0x29, 0x02, 0x00 };
    static const BYTE sig_bg_art_crt[5]  = { 0xE8, 0x8D, 0x3F, 0xFF, 0xFF };
    static const BYTE sig_bg_lay_ld[5]   = { 0xE8, 0x8B, 0x42, 0xFF, 0xFF };
    static const BYTE sig_bg_lay_tk[5]   = { 0xE8, 0xFD, 0x3C, 0xFF, 0xFF };
    static const BYTE sig_load_scr[5]    = { 0xE8, 0x35, 0xCF, 0xFD, 0xFF };
    static const BYTE sig_hp0_init[5]    = { 0xE8, 0xDE, 0x7E, 0x00, 0x00 };
    static const BYTE sig_hp1_init[5]    = { 0xE8, 0x8E, 0x7E, 0x00, 0x00 };
    static const BYTE sig_stun0_init[5]  = { 0xE8, 0x05, 0xC8, 0x00, 0x00 };
    static const BYTE sig_stun1_init[5]  = { 0xE8, 0xBB, 0xC7, 0x00, 0x00 };
    static const BYTE sig_ex_init[5]     = { 0xE8, 0x0D, 0x71, 0x00, 0x00 };
    static const BYTE sig_chip_init[5]   = { 0xE8, 0x33, 0x25, 0xFE, 0xFF };
    static const BYTE sig_load_done[5]   = { 0xE8, 0xAE, 0xF1, 0xFF, 0xFF };
    static const BYTE sig_rmb_ban1[5]    = { 0xE8, 0x69, 0xCF, 0xFD, 0xFF };
    static const BYTE sig_rmb_ban2[5]    = { 0xE8, 0xEB, 0xCE, 0xFD, 0xFF };
    static const BYTE sig_rmb_ban3[5]    = { 0xE8, 0xD6, 0xCE, 0xFD, 0xFF };
    static const BYTE sig_rmb_ban4[5]    = { 0xE8, 0xAD, 0xCE, 0xFD, 0xFF };
    static const BYTE sig_res_chara[5]   = { 0xE8, 0x21, 0xBC, 0xFF, 0xFF };
    static const BYTE sig_res_init[5]    = { 0xE8, 0x32, 0x20, 0x00, 0x00 };
    static const BYTE sig_tgt_sel_ini[5] = { 0xE8, 0x45, 0xE7, 0xFF, 0xFF };
    static const BYTE sig_endscene_hk[5] = { 0xE8, 0xAB, 0x0E, 0xFE, 0xFF };
    static const BYTE sig_bgm_fn[8]      = { 0xA1, 0x0C, 0xE1, 0x7E, 0x00, 0x85, 0xC0, 0x74 };
    static const BYTE sig_bgm_name_fn[8] = { 0x8B, 0x44, 0x24, 0x04, 0x85, 0xC0, 0x7F, 0x03 };
    static const BYTE sig_clock_pause[8] = { 0x80, 0x7C, 0x24, 0x04, 0x00, 0x74, 0x1C, 0x80 };
    static const BYTE sig_anim_pause[8]  = { 0x56, 0x8B, 0x35, 0x94, 0x6E, 0x6B, 0x00, 0x85 };
    static const BYTE sig_btl_anim_tk[8] = { 0x51, 0xA1, 0xA0, 0x20, 0x84, 0x00, 0x53, 0x33 };
    static const BYTE sig_cmd_onclick[8] = { 0x53, 0x56, 0x8B, 0xF1, 0x8B, 0x96, 0xDC, 0x04 };
    static const BYTE sig_cmd_update[8]  = { 0x83, 0xEC, 0x38, 0x53, 0x55, 0x8B, 0x6C, 0x24 };

    char env_buf[32];
    DWORD env_len;
    BOOL allow_multi = FALSE;

    g_log = log_fn;
    g_log_hex = log_hex_fn;

    AddVectoredExceptionHandler(0, pvp_vectored_crash_logger);
    InitializeCriticalSection(&g_lock);
    g_lock_init = TRUE;

    pvp_zero(&g_cfg, sizeof(g_cfg));
    g_cfg.stage = -1;
    g_cfg.bgm = -1;
    g_cfg.time_val = -1;
    g_cfg.p1_ep = -1;
    g_cfg.p2_ep = -1;
    g_cfg.damage_area = -1;
    g_cfg.god_border = -1;

    /* Check optional SBX_PVP_PORT & SBX_PVP_MULTI env vars */
    env_len = GetEnvironmentVariableA("SBX_PVP_PORT", env_buf, sizeof(env_buf));
    if (env_len > 0 && env_len < sizeof(env_buf)) {
        DWORD p = pvp_parse_uint(env_buf);
        if (p >= 1024 && p <= 65535) g_ipc_port = (WORD)p;
        allow_multi = TRUE;
    }
    if (GetEnvironmentVariableA("SBX_PVP_MULTI", env_buf, sizeof(env_buf)) > 0) {
        allow_multi = TRUE;
    }
    g_allow_multi = allow_multi;

    /* Optional single-instance mutex bypass for 2-instance local testing:
     * 0x461b66: 75 23 (jne 0x461b8b) -> EB 62 (jmp 0x461bca), skipping both
     * ERROR_ALREADY_EXISTS and null-mutex checks cleanly. */
    if (allow_multi && pvp_match_bytes((const BYTE *)(ADDR_MUTEX_JNE - 5), sig_mutex_jne, sizeof(sig_mutex_jne))) {
        BYTE jmp_skip[2] = { 0xEB, 0x62 };
        pvp_write_mem((void *)ADDR_MUTEX_JNE, jmp_skip, 2);
        if (g_log) g_log("PvP: multi-instance mutex bypass enabled.\r\n");
    }

    /* Verify all battle hook signatures before patching */
    if (!pvp_match_bytes((const BYTE *)ADDR_WINMAIN_PAUSE, sig_win_pause, sizeof(sig_win_pause)) ||
        !pvp_match_bytes((const BYTE *)ADDR_WINMAIN_TICK, sig_winmain_tick, sizeof(sig_winmain_tick)) ||
        !pvp_match_bytes((const BYTE *)ADDR_RNG_MOD, sig_rng_mod, sizeof(sig_rng_mod)) ||
        !pvp_match_bytes((const BYTE *)ADDR_DIRECT_RAND_CALL, sig_direct_rand, sizeof(sig_direct_rand)) ||
        !pvp_match_bytes((const BYTE *)ADDR_MAIN_IS_BTL_CALL, sig_is_btl, sizeof(sig_is_btl)) ||
        !pvp_match_bytes((const BYTE *)ADDR_MAIN_BTL_CALL, sig_btl_upd, sizeof(sig_btl_upd)) ||
        !pvp_match_bytes((const BYTE *)ADDR_CHAR_SELECT_CALL, sig_char_sel, sizeof(sig_char_sel)) ||
        !pvp_match_bytes((const BYTE *)ADDR_STAGE_SELECT_CALL, sig_stage_sel, sizeof(sig_stage_sel)) ||
        !pvp_match_bytes((const BYTE *)ADDR_VSCPU_SETUP_CALL, sig_vscpu_setup, sizeof(sig_vscpu_setup)) ||
        !pvp_match_bytes((const BYTE *)ADDR_VSCPU_INIT_CALL, sig_vscpu_init, sizeof(sig_vscpu_init)) ||
        !pvp_match_bytes((const BYTE *)ADDR_CMD_UI_DTOR_CALL, sig_cmd_dtor, sizeof(sig_cmd_dtor)) ||
        !pvp_match_bytes((const BYTE *)ADDR_EX_GATE1_CALL, sig_ex_gate1, sizeof(sig_ex_gate1)) ||
        !pvp_match_bytes((const BYTE *)ADDR_EX_UPDATE_CALL, sig_ex_upd, sizeof(sig_ex_upd)) ||
        !pvp_match_bytes((const BYTE *)ADDR_EX_GATE2_CALL, sig_ex_gate2, sizeof(sig_ex_gate2)) ||
        !pvp_match_bytes((const BYTE *)ADDR_UNIT_LOAD_TGT, sig_unit_load_t, sizeof(sig_unit_load_t)) ||
        !pvp_match_bytes((const BYTE *)ADDR_TGT_SEL_INIT, sig_tgt_sel_ini, sizeof(sig_tgt_sel_ini)) ||
        !pvp_match_bytes((const BYTE *)ADDR_ENDSCENE_HOOK, sig_endscene_hk, sizeof(sig_endscene_hk))) {
        if (g_log) g_log("PvP: signature verification failed; PvP hooks skipped.\r\n");
        return FALSE;
    }

    g_orig_rng_mod = (fn_rng_mod_t)(UINT_PTR)pvp_hook_fn((BYTE *)ADDR_RNG_MOD, (void *)(UINT_PTR)detour_rng_mod, 7);
    if (!g_orig_rng_mod) return FALSE;

    if (!pvp_patch_rel32_call((BYTE *)ADDR_WINMAIN_PAUSE, (void *)(UINT_PTR)detour_check_win_pause)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_WINMAIN_TICK, (void *)(UINT_PTR)detour_winmain_tick)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_DIRECT_RAND_CALL, (void *)(UINT_PTR)detour_battle_rand)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_MAIN_IS_BTL_CALL, (void *)(UINT_PTR)detour_is_battle_active)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_MAIN_BTL_CALL, (void *)(UINT_PTR)detour_battle_update)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_CHAR_SELECT_CALL, (void *)(UINT_PTR)detour_char_select_tick)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_STAGE_SELECT_CALL, (void *)(UINT_PTR)detour_stage_select_tick)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_VSCPU_SETUP_CALL, (void *)(UINT_PTR)detour_vscpu_battle_setup)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_VSCPU_INIT_CALL, (void *)(UINT_PTR)detour_vscpu_battle_init)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_CMD_UI_DTOR_CALL, (void *)(UINT_PTR)detour_cmd_ui_dtor)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_EX_GATE1_CALL, (void *)(UINT_PTR)detour_ex_gate1)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_EX_UPDATE_CALL, (void *)(UINT_PTR)detour_ex_win_update)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_EX_GATE2_CALL, (void *)(UINT_PTR)detour_ex_gate2)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_UNIT_LOAD_TGT, (void *)(UINT_PTR)detour_unit_load_target_tex)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_TGT_SEL_INIT, (void *)(UINT_PTR)detour_tgt_sel_init)) return FALSE;
    if (!pvp_patch_rel32_call((BYTE *)ADDR_ENDSCENE_HOOK, (void *)(UINT_PTR)detour_endscene_hud)) return FALSE;

    if (pvp_match_bytes((const BYTE *)FN_CLOCK_SET_PAUSED, sig_clock_pause, sizeof(sig_clock_pause)) &&
        pvp_match_bytes((const BYTE *)FN_ENGINE_PAUSE_ANIM, sig_anim_pause, sizeof(sig_anim_pause))) {
        g_unpause_fns_ok = TRUE;
    }
    if (pvp_match_bytes((const BYTE *)FN_BTL_ANIM_TICK, sig_btl_anim_tk, sizeof(sig_btl_anim_tk))) {
        g_btl_anim_tick_ok = TRUE;
    }
    if (pvp_match_bytes((const BYTE *)FN_CMD_UI_ON_CLICK, sig_cmd_onclick, sizeof(sig_cmd_onclick)) &&
        pvp_match_bytes((const BYTE *)FN_CMD_UI_UPDATE, sig_cmd_update, sizeof(sig_cmd_update))) {
        g_cmd_ui_fns_ok = TRUE;
    }
    if (pvp_match_bytes((const BYTE *)ADDR_LOAD_SCREEN_CALL, sig_load_scr, sizeof(sig_load_scr))) {
        pvp_patch_rel32_call((BYTE *)ADDR_LOAD_SCREEN_CALL, (void *)(UINT_PTR)detour_load_screen_init);
    }
    if (pvp_match_bytes((const BYTE *)ADDR_BG_ART_CREATE, sig_bg_art_crt, sizeof(sig_bg_art_crt)) &&
        pvp_match_bytes((const BYTE *)ADDR_BG_LAYOUT_LOAD, sig_bg_lay_ld, sizeof(sig_bg_lay_ld)) &&
        pvp_match_bytes((const BYTE *)ADDR_BG_LAYOUT_TICK, sig_bg_lay_tk, sizeof(sig_bg_lay_tk))) {
        pvp_patch_rel32_call((BYTE *)ADDR_BG_ART_CREATE, (void *)(UINT_PTR)detour_bg_art_create);
        pvp_patch_rel32_call((BYTE *)ADDR_BG_LAYOUT_LOAD, (void *)(UINT_PTR)detour_bg_layout);
        pvp_patch_rel32_call((BYTE *)ADDR_BG_LAYOUT_TICK, (void *)(UINT_PTR)detour_bg_layout);
    }
    if (pvp_match_bytes((const BYTE *)ADDR_HP0_INIT_CALL, sig_hp0_init, sizeof(sig_hp0_init)) &&
        pvp_match_bytes((const BYTE *)ADDR_HP1_INIT_CALL, sig_hp1_init, sizeof(sig_hp1_init)) &&
        pvp_match_bytes((const BYTE *)ADDR_STUN0_INIT_CALL, sig_stun0_init, sizeof(sig_stun0_init)) &&
        pvp_match_bytes((const BYTE *)ADDR_STUN1_INIT_CALL, sig_stun1_init, sizeof(sig_stun1_init)) &&
        pvp_match_bytes((const BYTE *)ADDR_EX_INIT_CALL, sig_ex_init, sizeof(sig_ex_init)) &&
        pvp_match_bytes((const BYTE *)ADDR_CHIP_INIT_CALL, sig_chip_init, sizeof(sig_chip_init))) {
        pvp_patch_rel32_call((BYTE *)ADDR_HP0_INIT_CALL, (void *)(UINT_PTR)detour_hud_hp_init);
        pvp_patch_rel32_call((BYTE *)ADDR_HP1_INIT_CALL, (void *)(UINT_PTR)detour_hud_hp_init);
        pvp_patch_rel32_call((BYTE *)ADDR_STUN0_INIT_CALL, (void *)(UINT_PTR)detour_hud_stun_init);
        pvp_patch_rel32_call((BYTE *)ADDR_STUN1_INIT_CALL, (void *)(UINT_PTR)detour_hud_stun_init);
        pvp_patch_rel32_call((BYTE *)ADDR_EX_INIT_CALL, (void *)(UINT_PTR)detour_hud_ex_init);
        pvp_patch_rel32_call((BYTE *)ADDR_CHIP_INIT_CALL, (void *)(UINT_PTR)detour_hud_chip_init);
    }
    if (pvp_match_bytes((const BYTE *)ADDR_LOAD_DONE_CALL, sig_load_done, sizeof(sig_load_done))) {
        pvp_patch_rel32_call((BYTE *)ADDR_LOAD_DONE_CALL, (void *)(UINT_PTR)detour_is_load_done);
    }
    if (pvp_match_bytes((const BYTE *)ADDR_RMB_BANNER1, sig_rmb_ban1, sizeof(sig_rmb_ban1)) &&
        pvp_match_bytes((const BYTE *)ADDR_RMB_BANNER2, sig_rmb_ban2, sizeof(sig_rmb_ban2)) &&
        pvp_match_bytes((const BYTE *)ADDR_RMB_BANNER3, sig_rmb_ban3, sizeof(sig_rmb_ban3)) &&
        pvp_match_bytes((const BYTE *)ADDR_RMB_BANNER4, sig_rmb_ban4, sizeof(sig_rmb_ban4))) {
        pvp_patch_rel32_call((BYTE *)ADDR_RMB_BANNER1, (void *)(UINT_PTR)detour_rumble_banner);
        pvp_patch_rel32_call((BYTE *)ADDR_RMB_BANNER2, (void *)(UINT_PTR)detour_rumble_banner);
        pvp_patch_rel32_call((BYTE *)ADDR_RMB_BANNER3, (void *)(UINT_PTR)detour_rumble_banner);
        pvp_patch_rel32_call((BYTE *)ADDR_RMB_BANNER4, (void *)(UINT_PTR)detour_rumble_banner);
    }
    if (pvp_match_bytes((const BYTE *)ADDR_RESULT_CHARA_CALL, sig_res_chara, sizeof(sig_res_chara))) {
        pvp_patch_rel32_call((BYTE *)ADDR_RESULT_CHARA_CALL, (void *)(UINT_PTR)detour_result_chara_init);
    }
    if (pvp_match_bytes((const BYTE *)ADDR_RESULT_INIT_CALL, sig_res_init, sizeof(sig_res_init))) {
        pvp_patch_rel32_call((BYTE *)ADDR_RESULT_INIT_CALL, (void *)(UINT_PTR)detour_result_screen_init);
    }

    if (pvp_match_bytes((const BYTE *)FN_BGM_LOAD, sig_bgm_fn, sizeof(sig_bgm_fn)) &&
        pvp_match_bytes((const BYTE *)FN_BGM_START, sig_bgm_fn, sizeof(sig_bgm_fn))) {
        g_bgm_fns_ok = TRUE;
        if (pvp_match_bytes((const BYTE *)FN_BGM_STOP, sig_bgm_fn, sizeof(sig_bgm_fn))) {
            g_bgm_stop_ok = TRUE;
        }
        if (pvp_match_bytes((const BYTE *)FN_GET_BGM_NAME_BY_ID, sig_bgm_name_fn, sizeof(sig_bgm_name_fn))) {
            g_bgm_name_fn_ok = TRUE;
        }
        if (g_log) g_log("PvP: BGM live switcher & F7/F8 custom BGM cycling enabled.\r\n");
    }

    if (g_log) g_log("PvP: all 17 battle/rules/GekkoNet/UI/HUD hooks installed cleanly.\r\n");
    return TRUE;
}
