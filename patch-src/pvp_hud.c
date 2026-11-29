#include "pvp_hud.h"

#define CINTERFACE
#define COBJMACROS
#include <d3d9.h>

/* ============================================================================
 * Resource-Free Direct3D9 Ping & Input Delay HUD Overlay
 *
 * Draws a sleek translucent pill + crisp 5x7 bitmap font using untextured
 * screen-space triangle lists (D3DFVF_XYZRHW | D3DFVF_DIFFUSE). Because zero
 * GPU resources are allocated, it is 100% immune to Alt-Tab / device Reset()
 * and works identically in Windowed and Exclusive Fullscreen modes.
 * ============================================================================ */

typedef struct HudVertex {
    float x, y, z, rhw;
    DWORD color;
} HudVertex;

#define HUD_FVF (D3DFVF_XYZRHW | D3DFVF_DIFFUSE)
#define HUD_MAX_VERTS 16384

static HudVertex g_hud_verts[HUD_MAX_VERTS];
static int       g_hud_vcount = 0;

static void hud_push_quad(float x, float y, float w, float h, DWORD color) {
    HudVertex *v;
    if (g_hud_vcount + 6 > HUD_MAX_VERTS) return;
    v = &g_hud_verts[g_hud_vcount];
    v[0].x = x - 0.5f;     v[0].y = y - 0.5f;     v[0].z = 0.0f; v[0].rhw = 1.0f; v[0].color = color;
    v[1].x = x + w - 0.5f; v[1].y = y - 0.5f;     v[1].z = 0.0f; v[1].rhw = 1.0f; v[1].color = color;
    v[2].x = x - 0.5f;     v[2].y = y + h - 0.5f; v[2].z = 0.0f; v[2].rhw = 1.0f; v[2].color = color;
    v[3].x = x + w - 0.5f; v[3].y = y - 0.5f;     v[3].z = 0.0f; v[3].rhw = 1.0f; v[3].color = color;
    v[4].x = x + w - 0.5f; v[4].y = y + h - 0.5f; v[4].z = 0.0f; v[4].rhw = 1.0f; v[4].color = color;
    v[5].x = x - 0.5f;     v[5].y = y + h - 0.5f; v[5].z = 0.0f; v[5].rhw = 1.0f; v[5].color = color;
    g_hud_vcount += 6;
}

/* 5x7 uppercase ASCII glyph bitmaps (7 rows, 5 MSBs used: bit4=left .. bit0=right) */
static void hud_get_glyph(char c, BYTE rows[7]) {
    static const BYTE g_space[7] = { 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00 };
    static const BYTE g_digits[10][7] = {
        { 0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E }, /* 0 */
        { 0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E }, /* 1 */
        { 0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F }, /* 2 */
        { 0x0E, 0x11, 0x01, 0x06, 0x01, 0x11, 0x0E }, /* 3 */
        { 0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02 }, /* 4 */
        { 0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E }, /* 5 */
        { 0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E }, /* 6 */
        { 0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08 }, /* 7 */
        { 0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E }, /* 8 */
        { 0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C }, /* 9 */
    };
    static const BYTE g_alpha[26][7] = {
        { 0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11 }, /* A */
        { 0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E }, /* B */
        { 0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E }, /* C */
        { 0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C }, /* D */
        { 0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F }, /* E */
        { 0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10 }, /* F */
        { 0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F }, /* G */
        { 0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11 }, /* H */
        { 0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E }, /* I */
        { 0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0C }, /* J */
        { 0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11 }, /* K */
        { 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F }, /* L */
        { 0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11 }, /* M */
        { 0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11 }, /* N */
        { 0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E }, /* O */
        { 0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10 }, /* P */
        { 0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D }, /* Q */
        { 0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11 }, /* R */
        { 0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E }, /* S */
        { 0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04 }, /* T */
        { 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E }, /* U */
        { 0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04 }, /* V */
        { 0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11 }, /* W */
        { 0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11 }, /* X */
        { 0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04 }, /* Y */
        { 0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F }, /* Z */
    };
    static const BYTE g_dot[7]   = { 0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C };
    static const BYTE g_colon[7] = { 0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00 };
    static const BYTE g_slash[7] = { 0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10 };
    static const BYTE g_minus[7] = { 0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00 };
    static const BYTE g_plus[7]  = { 0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00 };
    static const BYTE g_excl[7]  = { 0x04, 0x04, 0x04, 0x04, 0x04, 0x00, 0x04 };
    static const BYTE g_pipe[7]  = { 0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04 };
    static const BYTE g_lpar[7]  = { 0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02 };
    static const BYTE g_rpar[7]  = { 0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08 };
    static const BYTE g_lbrk[7]  = { 0x0E, 0x08, 0x08, 0x08, 0x08, 0x08, 0x0E };
    static const BYTE g_rbrk[7]  = { 0x0E, 0x02, 0x02, 0x02, 0x02, 0x02, 0x0E };
    static const BYTE g_undr[7]  = { 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1F };
    static const BYTE g_gt[7]    = { 0x10, 0x08, 0x04, 0x02, 0x04, 0x08, 0x10 };

    const BYTE *src = g_space;
    int i;
    if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
    if (c >= '0' && c <= '9') src = g_digits[c - '0'];
    else if (c >= 'A' && c <= 'Z') src = g_alpha[c - 'A'];
    else if (c == '.') src = g_dot;
    else if (c == ':') src = g_colon;
    else if (c == '/') src = g_slash;
    else if (c == '-') src = g_minus;
    else if (c == '+') src = g_plus;
    else if (c == '!') src = g_excl;
    else if (c == '|') src = g_pipe;
    else if (c == '(') src = g_lpar;
    else if (c == ')') src = g_rpar;
    else if (c == '[') src = g_lbrk;
    else if (c == ']') src = g_rbrk;
    else if (c == '_') src = g_undr;
    else if (c == '>') src = g_gt;

    for (i = 0; i < 7; ++i) rows[i] = src[i];
}

static void hud_draw_text(float x, float y, float scale, DWORD color, const char *s) {
    float cx = x;
    while (*s) {
        BYTE rows[7];
        int r, b;
        hud_get_glyph(*s, rows);
        for (r = 0; r < 7; ++r) {
            BYTE bits = rows[r];
            if (!bits) continue;
            for (b = 0; b < 5; ++b) {
                if (bits & (1 << (4 - b))) {
                    hud_push_quad(cx + (float)b * scale, y + (float)r * scale, scale, scale, color);
                }
            }
        }
        cx += 6.0f * scale;
        ++s;
    }
}

static int hud_append_str(char *dst, int pos, int cap, const char *s) {
    while (*s && pos < cap - 1) dst[pos++] = *s++;
    dst[pos] = 0;
    return pos;
}

static int hud_append_uint(char *dst, int pos, int cap, DWORD u) {
    char tmp[16];
    int n = 0;
    if (u == 0) {
        tmp[n++] = '0';
    } else {
        while (u > 0 && n < 15) {
            tmp[n++] = (char)('0' + (u % 10));
            u /= 10;
        }
    }
    while (n > 0 && pos < cap - 1) dst[pos++] = tmp[--n];
    dst[pos] = 0;
    return pos;
}

static int hud_append_tenths(char *dst, int pos, int cap, int x10) {
    DWORD a;
    if (x10 < 0) {
        pos = hud_append_str(dst, pos, cap, "-");
        a = (DWORD)(-x10);
    } else {
        a = (DWORD)x10;
    }
    pos = hud_append_uint(dst, pos, cap, a / 10);
    pos = hud_append_str(dst, pos, cap, ".");
    pos = hud_append_uint(dst, pos, cap, a % 10);
    return pos;
}

void pvp_hud_render_d3d9(void *d3d9_device, PvpHudState *st) {
    IDirect3DDevice9 *dev = (IDirect3DDevice9 *)d3d9_device;
    D3DVIEWPORT9 vp;
    char text[96];
    int pos = 0;
    int len = 0;
    DWORD dot_col;
    DWORD border_col;
    float scale;
    float text_w, pill_w, pill_h, px, py;

    /* Saved D3D9 states */
    DWORD old_fvf = 0;
    DWORD old_alpha_en = 0, old_src_blend = 0, old_dst_blend = 0, old_blend_op = 0;
    DWORD old_alpha_test = 0, old_fog = 0, old_stencil = 0, old_cwrite = 0, old_clip = 0;
    DWORD old_zen = 0, old_cull = 0, old_lighting = 0, old_scis = 0;
    DWORD old_color_op = 0, old_color_a1 = 0, old_alpha_op = 0, old_alpha_a1 = 0;
    DWORD old_color_op1 = 0, old_alpha_op1 = 0;
    IDirect3DBaseTexture9 *old_tex0 = NULL;
    IDirect3DBaseTexture9 *old_tex1 = NULL;
    IDirect3DPixelShader9 *old_ps = NULL;
    IDirect3DVertexShader9 *old_vs = NULL;

    BOOL has_toast = (st && st->bgm_toast_frames > 0 && st->bgm_toast[0] != 0);
    BOOL has_post  = (st && st->post_menu_visible);
    if (!dev || !st || (!st->visible && !has_toast && !has_post)) return;
    if (FAILED(IDirect3DDevice9_GetViewport(dev, &vp))) return;
    if (vp.Width < 320 || vp.Height < 240) return;

    st->post_vp_w = (int)vp.Width;
    st->post_vp_h = (int)vp.Height;

    scale = (vp.Width >= 800) ? 2.0f : 1.5f;
    pill_h = 7.0f * scale + 10.0f;
    py = 4.0f;
    g_hud_vcount = 0;

    if (st->visible) {
        if (st->is_replay) {
            pos = hud_append_str(text, pos, sizeof(text), "REPLAY | TURN ");
            pos = hud_append_uint(text, pos, sizeof(text), st->replay_turn);
            pos = hud_append_str(text, pos, sizeof(text), "/");
            pos = hud_append_uint(text, pos, sizeof(text), st->replay_total);
            dot_col = 0xFFA855F7u;
            border_col = 0xCC9333EAu;
        } else if (!st->is_netplay) {
            pos = hud_append_str(text, pos, sizeof(text), "HOTSEAT 2P | DLY ");
            pos = hud_append_uint(text, pos, sizeof(text), (DWORD)(st->delay_frames > 0 ? st->delay_frames : 0));
            pos = hud_append_str(text, pos, sizeof(text), "F");
            dot_col = 0xFF60A5FAu;
            border_col = 0xCC3B82F6u;
        } else if (st->desynced) {
            pos = hud_append_str(text, pos, sizeof(text), "GEKKONET DESYNC DETECTED!");
            dot_col = 0xFFF87171u;
            border_col = 0xEEEF4444u;
        } else if (st->disconnected) {
            pos = hud_append_str(text, pos, sizeof(text), "GEKKONET PEER DISCONNECTED");
            dot_col = 0xFFF87171u;
            border_col = 0xEEEF4444u;
        } else if (!st->connected) {
            pos = hud_append_str(text, pos, sizeof(text), "GEKKONET SYNCING ");
            pos = hud_append_uint(text, pos, sizeof(text), (DWORD)(st->sync_cur > 0 ? st->sync_cur : 0));
            pos = hud_append_str(text, pos, sizeof(text), "/");
            pos = hud_append_uint(text, pos, sizeof(text), (DWORD)(st->sync_max > 0 ? st->sync_max : 5));
            pos = hud_append_str(text, pos, sizeof(text), " | DLY ");
            pos = hud_append_uint(text, pos, sizeof(text), (DWORD)(st->delay_frames > 0 ? st->delay_frames : 0));
            pos = hud_append_str(text, pos, sizeof(text), "F");
            dot_col = 0xFF38BDF8u;
            border_col = 0xCC0EA5E9u;
        } else {
            int ping = st->last_ping_ms;
            pos = hud_append_str(text, pos, sizeof(text), "PING ");
            pos = hud_append_uint(text, pos, sizeof(text), (DWORD)(ping > 0 ? ping : 0));
            pos = hud_append_str(text, pos, sizeof(text), "MS");
            if (st->avg_ping_x10 > 0) {
                pos = hud_append_str(text, pos, sizeof(text), "(");
                pos = hud_append_uint(text, pos, sizeof(text), (DWORD)((st->avg_ping_x10 + 5) / 10));
                pos = hud_append_str(text, pos, sizeof(text), ")");
            }
            pos = hud_append_str(text, pos, sizeof(text), " | JIT ");
            pos = hud_append_tenths(text, pos, sizeof(text), st->jitter_x10);
            pos = hud_append_str(text, pos, sizeof(text), " | DLY ");
            pos = hud_append_uint(text, pos, sizeof(text), (DWORD)(st->delay_frames > 0 ? st->delay_frames : 0));
            pos = hud_append_str(text, pos, sizeof(text), "F");
            if (st->stalls > 0) {
                pos = hud_append_str(text, pos, sizeof(text), " | ST ");
                pos = hud_append_uint(text, pos, sizeof(text), st->stalls);
            }
            if (ping < 60) {
                dot_col = 0xFF4ADE80u;
                border_col = 0xCC22C55Eu;
            } else if (ping < 120) {
                dot_col = 0xFFFACC15u;
                border_col = 0xCCEAB308u;
            } else {
                dot_col = 0xFFF87171u;
                border_col = 0xCCEF4444u;
            }
        }

        while (text[len]) ++len;
        text_w = (float)len * 6.0f * scale;
        pill_w = text_w + 26.0f;
        px = ((float)vp.Width - pill_w) * 0.5f;

        /* Translucent dark glass background */
        hud_push_quad(px, py, pill_w, pill_h, 0xD80F172Au);
        /* Crisp 1px top/bottom/left/right border */
        hud_push_quad(px, py, pill_w, 1.0f, border_col);
        hud_push_quad(px, py + pill_h - 1.0f, pill_w, 1.0f, border_col);
        hud_push_quad(px, py, 1.0f, pill_h, border_col);
        hud_push_quad(px + pill_w - 1.0f, py, 1.0f, pill_h, border_col);
        /* Live status dot */
        hud_push_quad(px + 7.0f, py + (pill_h - 6.0f) * 0.5f, 6.0f, 6.0f, dot_col);
        /* Drop shadow + bright foreground text */
        hud_draw_text(px + 19.0f, py + 6.0f, scale, 0xEE000000u, text);
        hud_draw_text(px + 18.0f, py + 5.0f, scale, 0xFFF8FAFCu, text);
        py += pill_h + 4.0f;
    }

    if (has_toast) {
        int tlen = 0;
        float tw, tp_w, tp_x;
        while (st->bgm_toast[tlen]) ++tlen;
        tw = (float)tlen * 6.0f * scale;
        tp_w = tw + 26.0f;
        tp_x = ((float)vp.Width - tp_w) * 0.5f;
        hud_push_quad(tp_x, py, tp_w, pill_h, 0xD80F172Au);
        hud_push_quad(tp_x, py, tp_w, 1.0f, 0xCC38BDF8u);
        hud_push_quad(tp_x, py + pill_h - 1.0f, tp_w, 1.0f, 0xCC38BDF8u);
        hud_push_quad(tp_x, py, 1.0f, pill_h, 0xCC38BDF8u);
        hud_push_quad(tp_x + tp_w - 1.0f, py, 1.0f, pill_h, 0xCC38BDF8u);
        hud_push_quad(tp_x + 7.0f, py + (pill_h - 6.0f) * 0.5f, 6.0f, 6.0f, 0xFF38BDF8u);
        hud_draw_text(tp_x + 19.0f, py + 6.0f, scale, 0xEE000000u, st->bgm_toast);
        hud_draw_text(tp_x + 18.0f, py + 5.0f, scale, 0xFFF8FAFCu, st->bgm_toast);
    }

    if (has_post) {
        int vw = (int)vp.Width;
        int vh = (int)vp.Height;
        int card_w = (vw >= 960) ? 460 : 390;
        int card_h = 248;
        int cx = (vw - card_w) / 2;
        int cy = (vh - card_h) / 2;
        int btn_w = card_w - 48;
        int btn_h = 38;
        int btn_x = cx + 24;
        int i;
        const char *title = "MATCH COMPLETE";
        DWORD accent = 0xFF38BDF8u;
        const char *labels[3];
        const char *hint = "UP/DOWN + ENTER  |  CLICK  |  1/2/3  |  ESC: EXIT";

        if (st->post_menu_mode == 4) {
            title = "REPLAY FINISHED";
            accent = 0xFFA855F7u;
        } else if (st->post_menu_winner == 0) {
            title = (st->post_menu_mode == 5) ? "VICTORY - YOU WIN!" : "MATCH END - P1 WINS!";
            accent = 0xFF4ADE80u;
        } else if (st->post_menu_winner == 1) {
            title = (st->post_menu_mode == 5) ? "DEFEAT - CPU WINS!" : "MATCH END - P2 WINS!";
            accent = 0xFFF87171u;
        } else if (st->post_menu_winner == 2) {
            title = "MATCH END - DRAW!";
            accent = 0xFFFACC15u;
        }

        if (st->post_menu_mode == 4) {
            labels[0] = "1. REPLAY AGAIN";
        } else if (st->post_menu_mode == 2 || st->post_menu_mode == 3) {
            labels[0] = st->post_rematch_waiting ? "1. WAITING FOR OPPONENT..." : "1. QUICK REMATCH (ONLINE)";
        } else {
            labels[0] = "1. QUICK REMATCH";
        }
        labels[1] = "2. RETURN TO TITLE SCREEN";
        labels[2] = "3. EXIT GAME";

        /* Dimmed full-screen backdrop */
        hud_push_quad(0.0f, 0.0f, (float)vw, (float)vh, 0xB8020617u);
        /* Modal card glass + border + top accent bar */
        hud_push_quad((float)cx, (float)cy, (float)card_w, (float)card_h, 0xF00F172Au);
        hud_push_quad((float)cx, (float)cy, (float)card_w, 3.0f, accent);
        hud_push_quad((float)cx, (float)(cy + card_h - 2), (float)card_w, 2.0f, accent);
        hud_push_quad((float)cx, (float)cy, 2.0f, (float)card_h, accent);
        hud_push_quad((float)(cx + card_w - 2), (float)cy, 2.0f, (float)card_h, accent);

        /* Centered header title */
        {
            int tlen = 0;
            float tscale = 2.0f;
            float tx;
            while (title[tlen]) ++tlen;
            tx = (float)cx + ((float)card_w - (float)tlen * 6.0f * tscale) * 0.5f;
            hud_draw_text(tx + 1.0f, (float)(cy + 20) + 1.0f, tscale, 0xEE000000u, title);
            hud_draw_text(tx, (float)(cy + 20), tscale, accent, title);
        }

        /* 3 selectable buttons */
        for (i = 0; i < 3; ++i) {
            int by = cy + 62 + i * 48;
            BOOL sel = (st->post_menu_sel == i);
            DWORD bbg = sel ? 0xEE1D4ED8u : 0xCC1E293Bu;
            DWORD bbd = sel ? 0xFF60A5FAu : 0xAA475569u;
            DWORD bfg = sel ? 0xFFFFFFFFu : 0xFFCBD5E1u;
            if (i == 2 && sel) {
                bbg = 0xEE991B1Bu;
                bbd = 0xFFF87171u;
            }
            st->post_btn_rect[i][0] = btn_x;
            st->post_btn_rect[i][1] = by;
            st->post_btn_rect[i][2] = btn_w;
            st->post_btn_rect[i][3] = btn_h;

            hud_push_quad((float)btn_x, (float)by, (float)btn_w, (float)btn_h, bbg);
            hud_push_quad((float)btn_x, (float)by, (float)btn_w, 1.0f, bbd);
            hud_push_quad((float)btn_x, (float)(by + btn_h - 1), (float)btn_w, 1.0f, bbd);
            hud_push_quad((float)btn_x, (float)by, 1.0f, (float)btn_h, bbd);
            hud_push_quad((float)(btn_x + btn_w - 1), (float)by, 1.0f, (float)btn_h, bbd);

            if (sel) {
                hud_draw_text((float)(btn_x + 12), (float)(by + 12), 2.0f, 0xFFFACC15u, ">");
            }
            hud_draw_text((float)(btn_x + 30) + 1.0f, (float)(by + 12) + 1.0f, 2.0f, 0xEE000000u, labels[i]);
            hud_draw_text((float)(btn_x + 30), (float)(by + 12), 2.0f, bfg, labels[i]);
        }

        /* Centered footer controls hint */
        {
            int hlen = 0;
            float hscale = 1.0f;
            float hx;
            while (hint[hlen]) ++hlen;
            hx = (float)cx + ((float)card_w - (float)hlen * 6.0f * hscale) * 0.5f;
            hud_draw_text(hx, (float)(cy + card_h - 24), hscale, 0xFF94A3B8u, hint);
        }
    }

    if (g_hud_vcount < 3) return;

    /* Save minimal D3D9 pipeline state */
    IDirect3DDevice9_GetFVF(dev, &old_fvf);
    IDirect3DDevice9_GetTexture(dev, 0, &old_tex0);
    IDirect3DDevice9_GetTexture(dev, 1, &old_tex1);
    IDirect3DDevice9_GetPixelShader(dev, &old_ps);
    IDirect3DDevice9_GetVertexShader(dev, &old_vs);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_ALPHABLENDENABLE, &old_alpha_en);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_SRCBLEND, &old_src_blend);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_DESTBLEND, &old_dst_blend);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_BLENDOP, &old_blend_op);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_ALPHATESTENABLE, &old_alpha_test);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_FOGENABLE, &old_fog);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_STENCILENABLE, &old_stencil);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_COLORWRITEENABLE, &old_cwrite);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_CLIPPING, &old_clip);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_ZENABLE, &old_zen);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_CULLMODE, &old_cull);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_LIGHTING, &old_lighting);
    IDirect3DDevice9_GetRenderState(dev, D3DRS_SCISSORTESTENABLE, &old_scis);
    IDirect3DDevice9_GetTextureStageState(dev, 0, D3DTSS_COLOROP, &old_color_op);
    IDirect3DDevice9_GetTextureStageState(dev, 0, D3DTSS_COLORARG1, &old_color_a1);
    IDirect3DDevice9_GetTextureStageState(dev, 0, D3DTSS_ALPHAOP, &old_alpha_op);
    IDirect3DDevice9_GetTextureStageState(dev, 0, D3DTSS_ALPHAARG1, &old_alpha_a1);
    IDirect3DDevice9_GetTextureStageState(dev, 1, D3DTSS_COLOROP, &old_color_op1);
    IDirect3DDevice9_GetTextureStageState(dev, 1, D3DTSS_ALPHAOP, &old_alpha_op1);

    /* Configure screen-space translucent overlay state */
    IDirect3DDevice9_SetPixelShader(dev, NULL);
    IDirect3DDevice9_SetVertexShader(dev, NULL);
    IDirect3DDevice9_SetTexture(dev, 0, NULL);
    IDirect3DDevice9_SetTexture(dev, 1, NULL);
    IDirect3DDevice9_SetFVF(dev, HUD_FVF);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_ALPHABLENDENABLE, TRUE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_SRCBLEND, D3DBLEND_SRCALPHA);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_DESTBLEND, D3DBLEND_INVSRCALPHA);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_BLENDOP, D3DBLENDOP_ADD);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_ALPHATESTENABLE, FALSE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_FOGENABLE, FALSE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_STENCILENABLE, FALSE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_COLORWRITEENABLE, 0x0Fu);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_CLIPPING, FALSE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_ZENABLE, D3DZB_FALSE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_CULLMODE, D3DCULL_NONE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_LIGHTING, FALSE);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_SCISSORTESTENABLE, FALSE);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_COLOROP, D3DTOP_SELECTARG1);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_COLORARG1, D3DTA_DIFFUSE);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_ALPHAOP, D3DTOP_SELECTARG1);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_ALPHAARG1, D3DTA_DIFFUSE);
    IDirect3DDevice9_SetTextureStageState(dev, 1, D3DTSS_COLOROP, D3DTOP_DISABLE);
    IDirect3DDevice9_SetTextureStageState(dev, 1, D3DTSS_ALPHAOP, D3DTOP_DISABLE);

    IDirect3DDevice9_DrawPrimitiveUP(dev, D3DPT_TRIANGLELIST, (UINT)(g_hud_vcount / 3), g_hud_verts, sizeof(HudVertex));

    /* Restore D3D9 pipeline state */
    IDirect3DDevice9_SetTextureStageState(dev, 1, D3DTSS_COLOROP, old_color_op1);
    IDirect3DDevice9_SetTextureStageState(dev, 1, D3DTSS_ALPHAOP, old_alpha_op1);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_COLOROP, old_color_op);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_COLORARG1, old_color_a1);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_ALPHAOP, old_alpha_op);
    IDirect3DDevice9_SetTextureStageState(dev, 0, D3DTSS_ALPHAARG1, old_alpha_a1);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_ALPHABLENDENABLE, old_alpha_en);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_SRCBLEND, old_src_blend);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_DESTBLEND, old_dst_blend);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_BLENDOP, old_blend_op);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_ALPHATESTENABLE, old_alpha_test);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_FOGENABLE, old_fog);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_STENCILENABLE, old_stencil);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_COLORWRITEENABLE, old_cwrite);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_CLIPPING, old_clip);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_ZENABLE, old_zen);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_CULLMODE, old_cull);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_LIGHTING, old_lighting);
    IDirect3DDevice9_SetRenderState(dev, D3DRS_SCISSORTESTENABLE, old_scis);
    IDirect3DDevice9_SetPixelShader(dev, old_ps);
    IDirect3DDevice9_SetVertexShader(dev, old_vs);
    IDirect3DDevice9_SetTexture(dev, 0, old_tex0);
    IDirect3DDevice9_SetTexture(dev, 1, old_tex1);
    IDirect3DDevice9_SetFVF(dev, old_fvf);
    if (old_tex0) IDirect3DBaseTexture9_Release(old_tex0);
    if (old_tex1) IDirect3DBaseTexture9_Release(old_tex1);
    if (old_ps) IDirect3DPixelShader9_Release(old_ps);
    if (old_vs) IDirect3DVertexShader9_Release(old_vs);
}
