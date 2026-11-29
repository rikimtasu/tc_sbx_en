#pragma once
#define WIN32_LEAN_AND_MEAN
#include <windows.h>

/* Install SBXtream PC PvP (Local Hotseat + Networked Lockstep) & Custom Rules
 * hooks into the live game image. Safe to call during DllMain; Winsock IPC
 * thread starts lazily on the first main-loop tick. */
BOOL install_pvp_mod(void (*log_fn)(const char *), void (*log_hex_fn)(const char *, DWORD));
