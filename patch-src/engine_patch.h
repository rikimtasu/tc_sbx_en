#pragma once
#define WIN32_LEAN_AND_MEAN
#include <windows.h>

/* Install in-memory PJADV text engine patches (font, proportional widths,
 * word wrap, slot expansion, save/load fix) once the game .text is unpacked. */
BOOL install_engine_patches(void (*log_fn)(const char *), void (*log_hex_fn)(const char *, DWORD));
