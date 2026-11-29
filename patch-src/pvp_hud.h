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
} PvpHudState;

void pvp_hud_render_d3d9(void *d3d9_device, const PvpHudState *st);

#endif
