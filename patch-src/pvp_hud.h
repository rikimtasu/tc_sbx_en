#ifndef SBX_PVP_HUD_H
#define SBX_PVP_HUD_H

#include <windows.h>

typedef struct PvpHudState {
    BOOL  visible;
    BOOL  is_netplay;
    BOOL  is_replay;
    BOOL  connected;
    BOOL  desynced;
    BOOL  disconnected;
    int   sync_cur;
    int   sync_max;
    int   last_ping_ms;
    int   avg_ping_x10;
    int   jitter_x10;
    int   delay_frames;
    int   ahead_x10;
    DWORD stalls;
    DWORD replay_turn;
    DWORD replay_total;
    char  bgm_toast[64];
    int   bgm_toast_frames;

    /* In-game Post-Match Menu (Quick Rematch / Title Screen / Exit Game) */
    BOOL  post_menu_visible;
    int   post_menu_mode;        /* PVP_LOCAL_HOTSEAT / NET_HOST / NET_GUEST / REPLAY / VS_CPU */
    int   post_menu_winner;      /* 0=P1 win, 1=P2/CPU win, 2=Draw, -1=Ended/Retire */
    int   post_menu_sel;         /* 0=Rematch, 1=Title Screen, 2=Exit Game */
    BOOL  post_rematch_waiting;  /* Online PvP: waiting for peer rematch ready */
    int   post_btn_rect[3][4];   /* [idx] = {x, y, w, h} in client/viewport px for mouse hit-test */
    int   post_vp_w;
    int   post_vp_h;
} PvpHudState;

void pvp_hud_render_d3d9(void *d3d9_device, PvpHudState *st);

#endif
