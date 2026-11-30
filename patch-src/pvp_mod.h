#pragma once
#define WIN32_LEAN_AND_MEAN
#include <windows.h>

/* Install SBXtream PC PvP (Local Hotseat + Networked Lockstep) & Custom Rules
 * hooks into the live game image. Safe to call during DllMain; Winsock IPC
 * thread starts lazily on the first main-loop tick. */
BOOL install_pvp_mod(void (*log_fn)(const char *), void (*log_hex_fn)(const char *, DWORD));

/* Logs a final PROCESS_DETACH line (frame / battle state) so normal exits can be
 * told apart from crashes or hard kills (which never reach DLL_PROCESS_DETACH). */
void pvp_on_process_detach(BOOL process_exiting);
