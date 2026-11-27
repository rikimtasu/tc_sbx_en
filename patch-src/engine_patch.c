#include "engine_patch.h"
#include "barlow_font_data.h"

/* ---------- Minimal CRT-free helpers ---------- */

static void (*g_log)(const char *);
static void (*g_log_hex)(const char *, DWORD);

static void copy_mem(void *dst, const void *src, DWORD n) {
    BYTE *d = (BYTE *)dst;
    const BYTE *s = (const BYTE *)src;
    DWORD i;
    for (i = 0; i < n; ++i) d[i] = s[i];
}

static BOOL write_mem(void *addr, const void *bytes, DWORD count) {
    DWORD old_prot, ignored;
    if (!VirtualProtect(addr, count, PAGE_EXECUTE_READWRITE, &old_prot)) return FALSE;
    copy_mem(addr, bytes, count);
    FlushInstructionCache(GetCurrentProcess(), addr, count);
    VirtualProtect(addr, count, old_prot, &ignored);
    return TRUE;
}

static BYTE *find_sig(BYTE *start, DWORD len, const BYTE *sig, DWORD sig_len) {
    DWORD i, j;
    if (len < sig_len) return NULL;
    for (i = 0; i <= len - sig_len; ++i) {
        BOOL ok = TRUE;
        for (j = 0; j < sig_len; ++j) {
            if (start[i + j] != sig[j]) { ok = FALSE; break; }
        }
        if (ok) return start + i;
    }
    return NULL;
}

static BYTE *find_sig_mask(BYTE *start, DWORD len, const BYTE *sig, const char *mask, DWORD sig_len) {
    DWORD i, j;
    if (len < sig_len) return NULL;
    for (i = 0; i <= len - sig_len; ++i) {
        BOOL ok = TRUE;
        for (j = 0; j < sig_len; ++j) {
            if (mask[j] != '?' && start[i + j] != sig[j]) { ok = FALSE; break; }
        }
        if (ok) return start + i;
    }
    return NULL;
}

static BYTE *decode_rel32_call(BYTE *call_insn) {
    INT32 rel = *(INT32 *)(call_insn + 1);
    return call_insn + 5 + rel;
}

static void *hook_fn(BYTE *target, void *detour, DWORD stolen_len) {
    BYTE *tramp = (BYTE *)VirtualAlloc(NULL, stolen_len + 5, MEM_RESERVE | MEM_COMMIT, PAGE_EXECUTE_READWRITE);
    BYTE jmp_patch[16];
    DWORD i;
    if (!tramp || stolen_len < 5 || stolen_len > 16) return NULL;
    copy_mem(tramp, target, stolen_len);
    tramp[stolen_len] = 0xE9;
    *(INT32 *)(tramp + stolen_len + 1) = (INT32)((target + stolen_len) - (tramp + stolen_len + 5));
    FlushInstructionCache(GetCurrentProcess(), tramp, stolen_len + 5);

    jmp_patch[0] = 0xE9;
    *(INT32 *)(jmp_patch + 1) = (INT32)((BYTE *)detour - (target + 5));
    for (i = 5; i < stolen_len; ++i) jmp_patch[i] = 0x90;
    if (!write_mem(target, jmp_patch, stolen_len)) return NULL;
    return tramp;
}

/* ---------- Font & Proportional Metrics ---------- */

static const BarlowFont *find_barlow_font(int h) {
    int i;
    int best_idx = 0;
    int best_diff = 0x7FFFFFFF;
    for (i = 0; i < BARLOW_FONT_COUNT; ++i) {
        int diff = (int)barlow_fonts[i].h - h;
        if (diff < 0) diff = -diff;
        if (diff == 0) return &barlow_fonts[i];
        if (diff < best_diff) {
            best_diff = diff;
            best_idx = i;
        }
    }
    return &barlow_fonts[best_idx];
}

static int prop_advance(int font_size, unsigned char ch) {
    const BarlowFont *bf;
    int adv;
    if (font_size <= 0) font_size = 26;
    if (ch < BARLOW_CHAR_FIRST || ch > BARLOW_CHAR_LAST) {
        return (font_size + 1) / 2;
    }
    bf = find_barlow_font(font_size);
    adv = (int)bf->adv[ch - BARLOW_CHAR_FIRST];
    if ((int)bf->h != font_size) {
        adv = (adv * font_size + (int)bf->h / 2) / (int)bf->h;
        if (adv < 1) adv = 1;
    }
    return adv;
}

static const BYTE *get_barlow_bitmap(DWORD font_h, WORD code) {
    int i;
    if (code < BARLOW_CHAR_FIRST || code > BARLOW_CHAR_LAST) return NULL;
    for (i = 0; i < BARLOW_FONT_COUNT; ++i) {
        if (barlow_fonts[i].h == font_h) {
            DWORD stride = barlow_fonts[i].h * barlow_fonts[i].hw;
            return barlow_fonts[i].bitmaps + (code - BARLOW_CHAR_FIRST) * stride;
        }
    }
    return NULL;
}

/* ---------- TextContext Pen-X Side Table ---------- */

#define MAX_CTX_TRACK 256
typedef struct {
    void *ctx;
    int pen_x;
} CtxPenEntry;

static CtxPenEntry g_ctx_pens[MAX_CTX_TRACK];
static CRITICAL_SECTION g_ctx_lock;
static BOOL g_lock_init = FALSE;

static int get_pen_x(void *ctx) {
    int i, val = 0;
    EnterCriticalSection(&g_ctx_lock);
    for (i = 0; i < MAX_CTX_TRACK; ++i) {
        if (g_ctx_pens[i].ctx == ctx) { val = g_ctx_pens[i].pen_x; break; }
    }
    LeaveCriticalSection(&g_ctx_lock);
    return val;
}

static void set_pen_x(void *ctx, int pen_x) {
    int i, free_idx = -1;
    EnterCriticalSection(&g_ctx_lock);
    for (i = 0; i < MAX_CTX_TRACK; ++i) {
        if (g_ctx_pens[i].ctx == ctx) {
            g_ctx_pens[i].pen_x = pen_x;
            LeaveCriticalSection(&g_ctx_lock);
            return;
        }
        if (g_ctx_pens[i].ctx == NULL && free_idx == -1) free_idx = i;
    }
    if (free_idx != -1) {
        g_ctx_pens[free_idx].ctx = ctx;
        g_ctx_pens[free_idx].pen_x = pen_x;
    }
    LeaveCriticalSection(&g_ctx_lock);
}

/* ---------- Engine Function Typedefs & Originals ---------- */

typedef BYTE *(__fastcall *FIND_GLYPH_FN)(void *font_node, void *unused_edx, DWORD code);
typedef int (__cdecl *EMIT_FN)(void *ctx, int ch, DWORD *colors);
typedef int (__cdecl *TYPEWRITER_FN)(void *ctx, const char *str, int a3, int a4, int a5, int a6);
typedef int (__cdecl *CTX_FN)(void *ctx);
typedef int (__cdecl *SET_CURSOR_FN)(void *ctx, int col, int row);
typedef void (__cdecl *SET_SPRITE_POS_FN)(void *sprite, int x, int y);
typedef int (__cdecl *IS_SJIS_FN)(int word);
typedef int (__cdecl *BACKLOG_RENDER_FN)(void *bl_ctx, int spk_count, const char *spk_buf, int body_count, const char *body_buf, int a6);

static FIND_GLYPH_FN orig_find_glyph = NULL;
static EMIT_FN orig_emit_wide = NULL;
static EMIT_FN orig_emit_ascii = NULL;
static CTX_FN orig_backspace = NULL;
static TYPEWRITER_FN orig_typewriter = NULL;
static CTX_FN orig_clear_ctx = NULL;
static CTX_FN orig_newline = NULL;
static SET_CURSOR_FN orig_set_cursor = NULL;
static SET_SPRITE_POS_FN fn_set_sprite_pos = NULL;
static IS_SJIS_FN fn_is_sjis = NULL;
static BACKLOG_RENDER_FN orig_backlog_render = NULL;

/* TextContext field accessors */
#define CTX_FLAGS(c)      (*(DWORD *)((BYTE *)(c) + 0x10))
#define CTX_FONT_SIZE(c)  (*(int *)((BYTE *)(c) + 0x64))
#define CTX_COLS(c)       (*(int *)((BYTE *)(c) + 0x18))
#define CTX_ROWS(c)       (*(int *)((BYTE *)(c) + 0x1c))
#define CTX_TEXT_BUF(c)   (*(BYTE **)((BYTE *)(c) + 0x44))
#define CTX_SLOT_IDX(c)   (*(int *)((BYTE *)(c) + 0x48))
#define CTX_HALF_W(c)     (*(float *)((BYTE *)(c) + 0x4c))
#define CTX_LINE_H(c)     (*(int *)((BYTE *)(c) + 0x50))
#define CTX_X_BASE(c)     (*(int *)((BYTE *)(c) + 0x54))
#define CTX_Y_BASE(c)     (*(int *)((BYTE *)(c) + 0x58))
#define CTX_BOX_W(c)      (*(int *)((BYTE *)(c) + 0x5c))
#define CTX_SPRITES(c)    (*(void ***)((BYTE *)(c) + 0x78))

/* ---------- Hook Implementations ---------- */

static BYTE *__fastcall hook_find_glyph(void *font_node, void *unused_edx, DWORD code) {
    DWORD font_h;
    const BYTE *bmp;
    (void)unused_edx;
    font_h = *(DWORD *)((BYTE *)font_node + 0x20);
    bmp = get_barlow_bitmap(font_h, (WORD)(code & 0xFFFF));
    if (bmp) return (BYTE *)bmp;
    return orig_find_glyph(font_node, NULL, (WORD)(code & 0xFFFF));
}

static int __cdecl hook_clear_ctx(void *ctx) {
    if (ctx) set_pen_x(ctx, 0);
    return orig_clear_ctx(ctx);
}

static int __cdecl hook_newline(void *ctx) {
    if (ctx) set_pen_x(ctx, 0);
    return orig_newline(ctx);
}

static int __cdecl hook_set_cursor(void *ctx, int col, int row) {
    if (ctx && col == 0) set_pen_x(ctx, 0);
    return orig_set_cursor(ctx, col, row);
}

static int __cdecl hook_backspace(void *ctx) {
    int slot, pen;
    if (!ctx) return orig_backspace(ctx);
    slot = CTX_SLOT_IDX(ctx);
    pen = get_pen_x(ctx);
    if (slot > 0 && pen > 0) {
        BYTE *buf = CTX_TEXT_BUF(ctx);
        void **sprites = CTX_SPRITES(ctx);
        int fsz = CTX_FONT_SIZE(ctx);
        if (sprites[slot - 1] != NULL) {
            int w = prop_advance(fsz, buf[slot - 1]);
            pen -= w;
        } else if (slot >= 2) {
            pen -= fsz;
        }
        if (pen < 0) pen = 0;
        set_pen_x(ctx, pen);
    }
    return orig_backspace(ctx);
}

static int __cdecl hook_emit_ascii(void *ctx, int ch, DWORD *colors) {
    int fsz, pen, adv, ret;
    if (!ctx) return orig_emit_ascii(ctx, ch, colors);
    fsz = CTX_FONT_SIZE(ctx);
    adv = prop_advance(fsz, (unsigned char)(ch & 0xFF));
    pen = get_pen_x(ctx);

    ret = orig_emit_ascii(ctx, ch, colors);
    if (ret && (ch & 0xFF) != 0) {
        int slot = CTX_SLOT_IDX(ctx) - 1;
        if (slot >= 0 && !(CTX_FLAGS(ctx) & 0x10000)) {
            void *sprite = CTX_SPRITES(ctx)[slot];
            if (sprite) {
                int cols = CTX_COLS(ctx);
                int row = (cols > 0) ? (slot / cols) : 0;
                int x = CTX_X_BASE(ctx) + pen;
                int y = CTX_Y_BASE(ctx) + row * CTX_LINE_H(ctx);
                fn_set_sprite_pos(sprite, x, y);
            }
        }
        set_pen_x(ctx, pen + adv);
    }
    return ret;
}

static int __cdecl hook_emit_wide(void *ctx, int ch, DWORD *colors) {
    int full_w, pen, ret;
    if (!ctx) return orig_emit_wide(ctx, ch, colors);
    full_w = CTX_FONT_SIZE(ctx);
    pen = get_pen_x(ctx);

    ret = orig_emit_wide(ctx, ch, colors);
    if (ret && (ch & 0xFFFF) != 0) {
        int slot = CTX_SLOT_IDX(ctx) - 2;
        if (slot >= 0 && !(CTX_FLAGS(ctx) & 0x10000)) {
            void *sprite = CTX_SPRITES(ctx)[slot];
            if (sprite) {
                int cols = CTX_COLS(ctx);
                int row = (cols > 0) ? (slot / cols) : 0;
                int x = CTX_X_BASE(ctx) + pen;
                int y = CTX_Y_BASE(ctx) + row * CTX_LINE_H(ctx);
                fn_set_sprite_pos(sprite, x, y);
            }
        }
        set_pen_x(ctx, pen + full_w);
    }
    return ret;
}

/* ---------- Word-Wrap Preprocessor for typewriter ---------- */

static BOOL is_ascii_word_char(unsigned char c) {
    if (c == 0 || c == ' ' || c == '\\') return FALSE;
    if (c >= 0x80) return FALSE;
    return TRUE;
}

static int measure_word_px(const char *p, int fsz, const char **out_end) {
    int w = 0;
    while (*p) {
        unsigned char c = (unsigned char)*p;
        if (c == ' ' || c == '\0') break;
        if (c == '\\') {
            unsigned char n = (unsigned char)p[1];
            if (n == 'n' || n == 'r' || n == 'N' || n == 'R') break;
            if (n == 's' || n == 'S' || n == 'g' || n == 'G') {
                p += 2;
                while (*p >= '0' && *p <= '9') ++p;
                continue;
            }
            if (n == 'f' || n == 'F') {
                p += 2;
                while (*p >= '0' && *p <= '9') ++p;
                w += fsz;
                continue;
            }
            if (n == 'c' || n == 'C') {
                p += 2;
                while ((*p >= '0' && *p <= '9') || (*p >= 'A' && *p <= 'F') || (*p >= 'a' && *p <= 'f')) ++p;
                continue;
            }
            if (n == '{') {
                p += 2;
                while (*p && *p != '|') {
                    WORD wd = *(const WORD *)p;
                    if (fn_is_sjis && fn_is_sjis(wd)) { w += fsz; p += 2; }
                    else { w += prop_advance(fsz, (unsigned char)*p); ++p; }
                }
                if (*p == '|') {
                    ++p;
                    while (*p && *p != '}') {
                        WORD wd = *(const WORD *)p;
                        if (fn_is_sjis && fn_is_sjis(wd)) p += 2;
                        else ++p;
                    }
                    if (*p == '}') ++p;
                }
                continue;
            }
            if (n == '\\') { w += fsz; p += 2; continue; }
            break;
        }
        if (fn_is_sjis && fn_is_sjis(*(const WORD *)p)) {
            /* Stop before a 2-byte char unless it's trailing punctuation */
            break;
        }
        w += prop_advance(fsz, c);
        ++p;
    }
    if (out_end) *out_end = p;
    return w;
}

static int __cdecl hook_typewriter(void *ctx, const char *str, int a3, int a4, int a5, int a6) {
    char buf[2048];
    int out_i = 0;
    int cur_x, max_w, fsz;
    const char *p;

    if (!ctx || !str || (CTX_FLAGS(ctx) & 4)) {
        return orig_typewriter(ctx, str, a3, a4, a5, a6);
    }

    fsz = CTX_FONT_SIZE(ctx);
    max_w = CTX_BOX_W(ctx);
    cur_x = get_pen_x(ctx);
    p = str;

    while (*p && out_i < (int)sizeof(buf) - 16) {
        unsigned char c = (unsigned char)*p;

        if (c == '\\') {
            unsigned char n = (unsigned char)p[1];
            if (n == 'n' || n == 'r' || n == 'N' || n == 'R') {
                buf[out_i++] = *p++;
                buf[out_i++] = *p++;
                cur_x = 0;
                continue;
            }
            if (n == 's' || n == 'S' || n == 'g' || n == 'G') {
                buf[out_i++] = *p++;
                buf[out_i++] = *p++;
                while (*p >= '0' && *p <= '9' && out_i < (int)sizeof(buf) - 8) buf[out_i++] = *p++;
                continue;
            }
            if (n == 'f' || n == 'F') {
                if (cur_x > 0 && cur_x + fsz > max_w) {
                    buf[out_i++] = '\\';
                    buf[out_i++] = 'n';
                    cur_x = 0;
                }
                buf[out_i++] = *p++;
                buf[out_i++] = *p++;
                while (*p >= '0' && *p <= '9' && out_i < (int)sizeof(buf) - 8) buf[out_i++] = *p++;
                cur_x += fsz;
                continue;
            }
            if (n == 'c' || n == 'C') {
                buf[out_i++] = *p++;
                buf[out_i++] = *p++;
                while (((*p >= '0' && *p <= '9') || (*p >= 'A' && *p <= 'F') || (*p >= 'a' && *p <= 'f')) && out_i < (int)sizeof(buf) - 8) {
                    buf[out_i++] = *p++;
                }
                continue;
            }
            if (n == '{') {
                const char *wend = NULL;
                int ww = measure_word_px(p, fsz, &wend);
                if (cur_x > 0 && cur_x + ww > max_w) {
                    buf[out_i++] = '\\';
                    buf[out_i++] = 'n';
                    cur_x = 0;
                }
                while (p < wend && out_i < (int)sizeof(buf) - 8) buf[out_i++] = *p++;
                cur_x += ww;
                continue;
            }
        }

        if (c == ' ') {
            if (cur_x == 0) {
                /* Skip leading space at start of wrapped line if previous char was wrapped */
                if (out_i >= 2 && buf[out_i - 2] == '\\' && buf[out_i - 1] == 'n') {
                    ++p;
                    continue;
                }
            }
            buf[out_i++] = *p++;
            cur_x += prop_advance(fsz, ' ');
            continue;
        }

        if (fn_is_sjis && fn_is_sjis(*(const WORD *)p)) {
            int full_w = fsz;
            if (cur_x > 0 && cur_x + full_w > max_w) {
                buf[out_i++] = '\\';
                buf[out_i++] = 'n';
                cur_x = 0;
            }
            buf[out_i++] = *p++;
            if (*p) buf[out_i++] = *p++;
            cur_x += full_w;
            continue;
        }

        if (is_ascii_word_char(c)) {
            const char *wend = NULL;
            int ww = measure_word_px(p, fsz, &wend);
            if (cur_x > 0 && cur_x + ww > max_w) {
                if (out_i > 0 && buf[out_i - 1] == ' ') --out_i;
                buf[out_i++] = '\\';
                buf[out_i++] = 'n';
                cur_x = 0;
            }
            while (p < wend && out_i < (int)sizeof(buf) - 8) {
                buf[out_i++] = *p++;
            }
            cur_x += ww;
            continue;
        }

        buf[out_i++] = *p++;
        cur_x += prop_advance(fsz, c);
    }

    if (*p) {
        /* Fallback if message exceeded 4KB buffer */
        return orig_typewriter(ctx, str, a3, a4, a5, a6);
    }
    buf[out_i] = '\0';
    return orig_typewriter(ctx, buf, a3, a4, a5, a6);
}

/* ---------- Center Alignment Hook ---------- */

static int __cdecl hook_align_center(void *ctx) {
    int rows, cols, r, c, fsz, full_w;
    BYTE *buf;
    void **sprites;
    if (!ctx || !(CTX_FLAGS(ctx) & 1)) return 1;
    rows = CTX_ROWS(ctx);
    cols = CTX_COLS(ctx);
    buf = CTX_TEXT_BUF(ctx);
    sprites = CTX_SPRITES(ctx);
    fsz = CTX_FONT_SIZE(ctx);
    full_w = fsz;

    for (r = 0; r < rows; ++r) {
        int base = r * cols;
        int line_w = 0;
        int pen = 0;
        int start_x;
        for (c = 0; c < cols; ++c) {
            int idx = base + c;
            if (buf[idx] == 0) continue;
            if (sprites[idx]) {
                if (fn_is_sjis && (c + 1 < cols) && buf[idx + 1] != 0 && sprites[idx + 1] == NULL && fn_is_sjis(*(WORD *)(buf + idx))) {
                    line_w += full_w;
                    ++c;
                } else {
                    line_w += prop_advance(fsz, buf[idx]);
                }
            }
        }
        if (line_w == 0) continue;
        start_x = CTX_X_BASE(ctx) + (CTX_BOX_W(ctx) - line_w) / 2;
        for (c = 0; c < cols; ++c) {
            int idx = base + c;
            if (sprites[idx]) {
                int y = CTX_Y_BASE(ctx) + r * CTX_LINE_H(ctx);
                fn_set_sprite_pos(sprites[idx], start_x + pen, y);
                if (fn_is_sjis && (c + 1 < cols) && buf[idx + 1] != 0 && sprites[idx + 1] == NULL && fn_is_sjis(*(WORD *)(buf + idx))) {
                    pen += full_w;
                    ++c;
                } else {
                    pen += prop_advance(fsz, buf[idx]);
                }
            }
        }
    }
    return 1;
}

/* ---------- Backlog Word-Wrap Preprocessor ---------- */

static int preprocess_backlog_buf(const char *src, int src_len, char *dst, int dst_cap, int fsz, int wide_w, int box_w, int start_x) {
    int in_i = 0, out_i = 0;
    int sp_w = prop_advance(fsz, ' ');
    int cur_x = start_x;

    while (in_i < src_len && out_i < dst_cap) {
        unsigned char c = (unsigned char)src[in_i];
        if (c == 0) {
            while (in_i < src_len && src[in_i] == 0) ++in_i;
            if (in_i < src_len && out_i > 0 && dst[out_i - 1] != ' ') {
                if (!(out_i >= 2 && (unsigned char)dst[out_i - 2] == 0x81 && (unsigned char)dst[out_i - 1] == 0x75)) {
                    if (cur_x + sp_w > box_w) {
                        dst[out_i++] = ' ';
                        cur_x = 0;
                    } else {
                        dst[out_i++] = ' ';
                        cur_x += sp_w;
                    }
                }
            }
            continue;
        }

        if (fn_is_sjis && in_i + 1 < src_len && fn_is_sjis(*(const WORD *)(src + in_i))) {
            if (cur_x > 0 && cur_x + wide_w > box_w) {
                while (cur_x + sp_w <= box_w && out_i < dst_cap) {
                    dst[out_i++] = ' ';
                    cur_x += sp_w;
                }
                if (out_i < dst_cap) {
                    dst[out_i++] = ' ';
                    cur_x = 0;
                }
            }
            if (out_i + 2 <= dst_cap) {
                dst[out_i++] = src[in_i++];
                dst[out_i++] = src[in_i++];
                cur_x += wide_w;
            } else {
                break;
            }
            continue;
        }

        if (c == ' ') {
            if (cur_x + sp_w > box_w) {
                dst[out_i++] = ' ';
                cur_x = 0;
            } else {
                dst[out_i++] = ' ';
                cur_x += sp_w;
            }
            ++in_i;
            continue;
        }

        {
            int w_start = in_i;
            int ww = 0;
            while (in_i < src_len) {
                unsigned char wc = (unsigned char)src[in_i];
                if (wc == 0 || wc == ' ') break;
                if (fn_is_sjis && in_i + 1 < src_len && fn_is_sjis(*(const WORD *)(src + in_i))) break;
                ww += prop_advance(fsz, wc);
                ++in_i;
            }
            if (cur_x > 0 && cur_x + ww > box_w) {
                if (out_i > 0 && dst[out_i - 1] == ' ') {
                    --out_i;
                    cur_x -= sp_w;
                }
                while (cur_x + sp_w <= box_w && out_i < dst_cap) {
                    dst[out_i++] = ' ';
                    cur_x += sp_w;
                }
                if (out_i < dst_cap) {
                    dst[out_i++] = ' ';
                    cur_x = 0;
                }
            }
            while (w_start < in_i && out_i < dst_cap) {
                dst[out_i++] = src[w_start++];
            }
            cur_x += ww;
        }
    }
    return out_i;
}

static int float_mul2_to_int(const void *fptr) {
    int res = 0;
    __asm {
        mov eax, fptr
        fld dword ptr [eax]
        fadd st(0), st(0)
        fistp dword ptr [res]
    }
    return res;
}

static int __cdecl hook_backlog_render(void *bl_ctx, int spk_count, const char *spk_buf, int body_count, const char *body_buf, int a6) {
    char w_body[2048];
    int out_body = body_count;
    const char *use_body = body_buf;

    if (bl_ctx && body_buf && body_count > 0 && body_count <= (int)sizeof(w_body)) {
        int body_fsz = *(int *)((BYTE *)bl_ctx + 0x5c);
        int body_indent = (int)(*(DWORD *)((BYTE *)bl_ctx + 0x14) & 0xFFFF);
        int body_box_w = *(int *)((BYTE *)bl_ctx + 0x48) - body_fsz - body_indent;
        int wide_w = float_mul2_to_int((BYTE *)bl_ctx + 0x34);
        int start_x = 0;
        if (wide_w <= 0) wide_w = body_fsz;
        if (body_fsz > 0 && body_box_w > body_fsz) {
            out_body = preprocess_backlog_buf(body_buf, body_count, w_body, body_count, body_fsz, wide_w, body_box_w, start_x);
            use_body = w_body;
        }
    }

    return orig_backlog_render(bl_ctx, spk_count, spk_buf, out_body, use_body, a6);
}

/* ---------- Surface Renderer Proportional Advance ---------- */

static int __cdecl surf_prop_advance(int font_size, unsigned char ch) {
    return prop_advance(font_size, ch);
}

/* ---------- Naked Stubs for Mid-Function Patches ---------- */

/* 0x00463E94: replace `lea eax, [eax+eax+2]; imul ebx, eax` (7 bytes)
 * Double `cols` so proportional English lines fit without hitting slot cap. */
__declspec(naked) static void stub_double_cols(void) {
    __asm {
        lea eax, [eax + eax + 2]
        add eax, eax
        imul ebx, eax
        ret
    }
}

/* 0x0044EA56: replace `mov eax,[esp+0x60]; cdq; sub eax,edx; sar eax,1` (9 bytes)
 * At that point, [esp+0x60] is font_size and [edi] is the current ASCII byte. */
__declspec(naked) static void stub_surf_ascii_adv(void) {
    __asm {
        movzx eax, byte ptr [edi]
        push eax
        mov eax, dword ptr [esp + 0x64]
        push eax
        call surf_prop_advance
        add esp, 8
        ret
    }
}

static void *fn_create_glyph;

/* 0x0048D431: replace `push edx; call 0x48fbf0` (6 bytes) in backlog speaker ASCII branch.
 * Original PJADV code read 16-bit word into edx at 0x48d35e and forgot `and edx, 0xFF`
 * (unlike the body loop at 0x48d75a which does `movzx dx, dl`), corrupting ASCII speaker names. */
__declspec(naked) static void stub_bl_spk_ascii_glyph(void) {
    __asm {
        pop eax
        and edx, 0xFF
        push edx
        push eax
        jmp dword ptr [fn_create_glyph]
    }
}

/* 0x0048D469: replace `call 0x4fedc0` (5 bytes) in backlog speaker renderer.
 * In SBXtream.exe, cur_ptr is [esp+0x1c] before call -> [esp+0x20] inside stub. */
__declspec(naked) static void stub_backlog_render_adv(void) {
    __asm {
        fstp st(0)
        mov eax, dword ptr [esp + 0x20]
        movzx eax, byte ptr [eax]
        push eax
        mov eax, dword ptr [esi + 0x58]
        push eax
        call surf_prop_advance
        add esp, 8
        ret
    }
}

/* 0x0048D7A1: replace `call 0x4fedc0` (5 bytes) in backlog body renderer.
 * In SBXtream.exe, cur_ptr is [esp+0x1c] before call -> [esp+0x20] inside stub. */
__declspec(naked) static void stub_backlog_body_adv(void) {
    __asm {
        fstp st(0)
        mov eax, dword ptr [esp + 0x20]
        movzx eax, byte ptr [eax]
        push eax
        mov eax, dword ptr [esi + 0x5c]
        push eax
        call surf_prop_advance
        add esp, 8
        ret
    }
}

/* 0x0044EF9A: replace `shr eax, 1; add esi, eax; test ecx, ecx` (6 bytes) in backlog line calc */
__declspec(naked) static void stub_backlog_calc_adv(void) {
    __asm {
        push ecx
        mov ecx, dword ptr [esp + 0x20]
        movzx ecx, byte ptr [ecx]
        push ecx
        push eax
        call surf_prop_advance
        add esp, 8
        pop ecx
        add esi, eax
        test ecx, ecx
        ret
    }
}

/* ---------- Installer ---------- */

BOOL install_engine_patches(void (*log_fn)(const char *), void (*log_hex_fn)(const char *, DWORD)) {
    BYTE *image = (BYTE *)GetModuleHandleW(NULL);
    BYTE *text = (BYTE *)0x00401000;
    DWORD text_len = 0x120000;
    BYTE *p_find_glyph, *p_cols_calc, *p_typewriter, *p_clear, *p_backspace;
    BYTE *p_align, *p_load_bug, *p_surf_adv;
    BYTE *p_bl_render_adv, *p_bl_body_adv, *p_bl_calc_adv, *p_bl_render;
    BYTE *p_emit_wide, *p_emit_ascii, *p_newline, *p_set_cursor, *p_set_sprite_pos, *p_is_sjis;

    const BYTE sig_find_glyph[] = {0x8b, 0x51, 0x10, 0x8b, 0x49, 0x14, 0x33, 0xc0, 0x85, 0xc9, 0x56, 0x7e, 0x14, 0x66, 0x8b, 0x74};
    const BYTE sig_cols_calc[]  = {0x8d, 0x44, 0x00, 0x02, 0x0f, 0xaf, 0xd8, 0x89, 0x44, 0x24, 0x10, 0x8d};
    const BYTE sig_typewriter[] = {0x83, 0xec, 0x14, 0x56, 0x57, 0x8b, 0x7c, 0x24, 0x20, 0x85, 0xff, 0x0f, 0x84, 0x8c, 0x03, 0x00, 0x00, 0x8b};
    /* KURU2PSS clear_ctx (0x48daa0): cmp [0x8036a0],0; jnz; xor eax,eax; ret; push esi; mov esi,[esp+8]; test esi,esi; jnz; xor eax,eax; pop esi; ret; push edi; xor edi,edi; test dword [esi+0x10],0x20000 */
    const BYTE sig_clear[]      = {0x83, 0x3d, 0x00, 0x00, 0x00, 0x00, 0x00, 0x75, 0x03, 0x33, 0xc0, 0xc3, 0x56, 0x8b, 0x74, 0x24, 0x08, 0x85, 0xf6, 0x75, 0x04, 0x33, 0xc0, 0x5e, 0xc3, 0x57, 0x33, 0xff, 0xf7, 0x46, 0x10, 0x00, 0x00, 0x02, 0x00};
    const char mask_clear[]     = "xx????xxxxxxxxxxxxxxxxxxxxxxxxxxxxx";
    const BYTE sig_backspace[]  = {0x56, 0x8b, 0x74, 0x24, 0x08, 0x85, 0xf6, 0x75, 0x04, 0x33, 0xc0, 0x5e, 0xc3, 0x8b, 0x46, 0x48, 0x85, 0xc0};
    const BYTE sig_align[]      = {0x83, 0xec, 0x10, 0x53, 0x55, 0x56, 0x8b, 0x74, 0x24, 0x20, 0xf6, 0x46, 0x10, 0x01, 0x8b, 0x46};
    const BYTE sig_load_bug[]   = {0x66, 0x0f, 0xb6, 0x03, 0x8b, 0x4c, 0x24, 0x78, 0x50, 0x51, 0xe8};
    const BYTE sig_surf_adv[]   = {0x8b, 0x44, 0x24, 0x60, 0x99, 0x2b, 0xc2, 0xd1, 0xf8, 0x83, 0xc4, 0x20, 0x83, 0xc7, 0x01, 0x03, 0xf0};
    const BYTE sig_set_cursor[] = {0x83, 0x3d, 0x00, 0x00, 0x00, 0x00, 0x00, 0x75, 0x03, 0x33, 0xc0, 0xc3, 0x8b, 0x44, 0x24, 0x04, 0x85, 0xc0, 0x74, 0xf5, 0x8b, 0x54, 0x24, 0x08};
    const char mask_set_cur[]   = "xx????xxxxxxxxxxxxxxxxxx";
    /* KURU2PSS backlog speaker (0x48d45c) & body (0x48d794) ASCII advance */
    const BYTE sig_bl_render[]  = {0xd9, 0x46, 0x30, 0x83, 0xc0, 0x01, 0x83, 0xc4, 0x10, 0x89, 0x44, 0x24, 0x18, 0xe8, 0x00, 0x00, 0x00, 0x00, 0x03, 0xf8};
    const BYTE sig_bl_body[]    = {0xd9, 0x46, 0x34, 0x83, 0xc0, 0x01, 0x83, 0xc4, 0x10, 0x89, 0x44, 0x24, 0x18, 0xe8, 0x00, 0x00, 0x00, 0x00, 0x03, 0xf8};
    const char mask_bl_adv[]    = "xxxxxxxxxxxxxx????xx";
    const BYTE sig_bl_calc[]    = {0x02, 0x83, 0xc3, 0x01, 0xeb, 0x46, 0xd1, 0xe8, 0x03, 0xf0, 0x85, 0xc9, 0x74, 0x04, 0x01, 0x44};
    const BYTE sig_bl_entry[]   = {0x83, 0xec, 0x4c, 0x53, 0x55, 0x56, 0x8b, 0x74, 0x24, 0x5c, 0x33, 0xed, 0x39, 0x2e, 0x57};

    g_log = log_fn;
    g_log_hex = log_hex_fn;

    if (image) {
        IMAGE_DOS_HEADER *dos = (IMAGE_DOS_HEADER *)image;
        if (dos->e_magic == IMAGE_DOS_SIGNATURE) {
            IMAGE_NT_HEADERS32 *nt = (IMAGE_NT_HEADERS32 *)(image + dos->e_lfanew);
            if (nt->Signature == IMAGE_NT_SIGNATURE && nt->FileHeader.NumberOfSections > 0) {
                IMAGE_SECTION_HEADER *sec = IMAGE_FIRST_SECTION(nt);
                text = image + sec[0].VirtualAddress;
                text_len = sec[0].Misc.VirtualSize;
            }
        }
    }

    if (!g_lock_init) {
        InitializeCriticalSection(&g_ctx_lock);
        g_lock_init = TRUE;
    }

    p_find_glyph = find_sig(text, text_len, sig_find_glyph, sizeof(sig_find_glyph));
    p_cols_calc  = find_sig(text, text_len, sig_cols_calc, sizeof(sig_cols_calc));
    p_typewriter = find_sig(text, text_len, sig_typewriter, sizeof(sig_typewriter));
    p_clear      = find_sig_mask(text, text_len, sig_clear, mask_clear, sizeof(sig_clear));
    p_backspace  = find_sig(text, text_len, sig_backspace, sizeof(sig_backspace));
    p_align      = find_sig(text, text_len, sig_align, sizeof(sig_align));
    p_load_bug   = find_sig(text, text_len, sig_load_bug, sizeof(sig_load_bug));
    p_surf_adv   = find_sig(text, text_len, sig_surf_adv, sizeof(sig_surf_adv));
    p_set_cursor = find_sig_mask(text, text_len, sig_set_cursor, mask_set_cur, sizeof(sig_set_cursor));
    p_bl_render_adv = find_sig_mask(text, text_len, sig_bl_render, mask_bl_adv, sizeof(sig_bl_render));
    p_bl_body_adv   = find_sig_mask(text, text_len, sig_bl_body, mask_bl_adv, sizeof(sig_bl_body));
    p_bl_calc_adv   = find_sig(text, text_len, sig_bl_calc, sizeof(sig_bl_calc));
    p_bl_render     = find_sig(text, text_len, sig_bl_entry, sizeof(sig_bl_entry));

    if (!p_find_glyph || !p_cols_calc || !p_typewriter || !p_clear || !p_backspace || !p_align || !p_load_bug || !p_set_cursor) {
        if (g_log) g_log("Missing required signature in SBXtream.exe!\r\n");
        return FALSE;
    }

    /* Adjust p_backspace back 12 bytes to its function start */
    p_backspace -= 12;

    /* Extract internal targets from typewriter body:
     * +0x2CB: call is_sjis
     * +0x2DE: call emit_wide
     * +0x2FD: call emit_ascii
     * +0x34D: call newline_helper
     * emit_ascii + 0x1A4: call set_sprite_pos (0x00489f20 in SBXtream.exe) */
    p_is_sjis    = decode_rel32_call(p_typewriter + 0x2CB);
    p_emit_wide  = decode_rel32_call(p_typewriter + 0x2DE);
    p_emit_ascii = decode_rel32_call(p_typewriter + 0x2FD);
    p_newline    = decode_rel32_call(p_typewriter + 0x34D);
    p_set_sprite_pos = decode_rel32_call(p_emit_ascii + 0x1A4);

    fn_is_sjis = (IS_SJIS_FN)p_is_sjis;
    fn_set_sprite_pos = (SET_SPRITE_POS_FN)p_set_sprite_pos;

    /* 1. Fix load_text_state ASCII restore bug (call emit_wide -> call emit_ascii) */
    {
        INT32 new_rel = (INT32)(p_emit_ascii - (p_load_bug + 15));
        write_mem(p_load_bug + 11, &new_rel, 4);
    }

    /* 2. Disable old mid-word slot-count wrap in emit_wide (+0x5C) and emit_ascii (+0x56) */
    {
        const BYTE jmp6[6] = {0x90, 0xE9, 0xDF, 0x00, 0x00, 0x00}; /* nop; jmp +0xDF */
        const BYTE jmp2[2] = {0xEB, 0x38};                         /* jmp +0x38 */
        if (p_emit_wide[0x5C] == 0x0F && p_emit_wide[0x5D] == 0x85) {
            write_mem(p_emit_wide + 0x5C, jmp6, 6);
        }
        if (p_emit_ascii[0x56] == 0x75 && p_emit_ascii[0x57] == 0x38) {
            write_mem(p_emit_ascii + 0x56, jmp2, 2);
        }
    }

    /* 3. Expand cols 2x in init_text_context */
    {
        BYTE patch[7] = {0xE8, 0, 0, 0, 0, 0x90, 0x90};
        *(INT32 *)(patch + 1) = (INT32)((BYTE *)stub_double_cols - (p_cols_calc + 5));
        write_mem(p_cols_calc, patch, 7);
    }

    /* 4. Surface renderer & backlog proportional ASCII advance */
    if (p_surf_adv) {
        BYTE patch[9] = {0xE8, 0, 0, 0, 0, 0x90, 0x90, 0x90, 0x90};
        *(INT32 *)(patch + 1) = (INT32)((BYTE *)stub_surf_ascii_adv - (p_surf_adv + 5));
        write_mem(p_surf_adv, patch, 9);
    }
    if (p_bl_render_adv) {
        BYTE patch[5] = {0xE8, 0, 0, 0, 0};
        *(INT32 *)(patch + 1) = (INT32)((BYTE *)stub_backlog_render_adv - (p_bl_render_adv + 13 + 5));
        write_mem(p_bl_render_adv + 13, patch, 5);

        /* Fix PJADV backlog speaker ASCII bug at p_bl_render_adv - 0x2B (`52 E8 rel32`) */
        if (p_bl_render_adv[-0x2B] == 0x52 && p_bl_render_adv[-0x2A] == 0xE8) {
            BYTE gpatch[6] = {0xE8, 0, 0, 0, 0, 0x90};
            fn_create_glyph = (void *)decode_rel32_call(p_bl_render_adv - 0x2A);
            *(INT32 *)(gpatch + 1) = (INT32)((BYTE *)stub_bl_spk_ascii_glyph - ((p_bl_render_adv - 0x2B) + 5));
            write_mem(p_bl_render_adv - 0x2B, gpatch, 6);
        }
    }
    if (p_bl_body_adv) {
        BYTE patch[5] = {0xE8, 0, 0, 0, 0};
        *(INT32 *)(patch + 1) = (INT32)((BYTE *)stub_backlog_body_adv - (p_bl_body_adv + 13 + 5));
        write_mem(p_bl_body_adv + 13, patch, 5);
    }
    if (p_bl_calc_adv) {
        BYTE patch[6] = {0xE8, 0, 0, 0, 0, 0x90};
        *(INT32 *)(patch + 1) = (INT32)((BYTE *)stub_backlog_calc_adv - (p_bl_calc_adv + 6 + 5));
        write_mem(p_bl_calc_adv + 6, patch, 6);
    }

    /* 5. Install function detours (KURU2PSS clear_ctx prologue is 7 bytes: cmp [0x8036a0], 0) */
    orig_find_glyph = (FIND_GLYPH_FN)hook_fn(p_find_glyph, (void *)hook_find_glyph, 6);
    orig_emit_wide  = (EMIT_FN)hook_fn(p_emit_wide, (void *)hook_emit_wide, 8);
    orig_emit_ascii = (EMIT_FN)hook_fn(p_emit_ascii, (void *)hook_emit_ascii, 8);
    orig_backspace  = (CTX_FN)hook_fn(p_backspace, (void *)hook_backspace, 7);
    orig_typewriter = (TYPEWRITER_FN)hook_fn(p_typewriter, (void *)hook_typewriter, 5);
    orig_clear_ctx  = (CTX_FN)hook_fn(p_clear, (void *)hook_clear_ctx, 7);
    orig_newline    = (CTX_FN)hook_fn(p_newline, (void *)hook_newline, 7);
    orig_set_cursor = (SET_CURSOR_FN)hook_fn(p_set_cursor, (void *)hook_set_cursor, 7);
    hook_fn(p_align, (void *)hook_align_center, 5);
    if (p_bl_render) {
        orig_backlog_render = (BACKLOG_RENDER_FN)hook_fn(p_bl_render, (void *)hook_backlog_render, 6);
    }

    if (g_log) g_log("Installed SBXtream English text engine patches (Barlow font, proportional widths, word wrap, 2x slots, backlog, save-load fix).\r\n");
    if (g_log_hex) {
        g_log_hex("  find_glyph:     ", (DWORD)p_find_glyph);
        g_log_hex("  typewriter:     ", (DWORD)p_typewriter);
        g_log_hex("  clear_ctx:      ", (DWORD)p_clear);
        g_log_hex("  set_sprite_pos: ", (DWORD)p_set_sprite_pos);
        g_log_hex("  bl_render:      ", (DWORD)p_bl_render);
        g_log_hex("  bl_render_adv:  ", (DWORD)p_bl_render_adv);
        g_log_hex("  bl_spk_glyph:   ", (DWORD)fn_create_glyph);
        g_log_hex("  bl_body_adv:    ", (DWORD)p_bl_body_adv);
    }
    return TRUE;
}
