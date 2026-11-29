//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	flagsEx           uint32
}

const (
	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnNoChangeDir   = 0x00000008
	ofnExplorer      = 0x00080000
)

var (
	modComdlg32          = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNameW = modComdlg32.NewProc("GetOpenFileNameW")
)

// PickAudioFileDialog opens the native Windows file picker for custom BGM audio files.
// Returns ("", nil) if the user cancelled.
func PickAudioFileDialog(title string) (string, error) {
	if title == "" {
		title = "Import Custom BGM Audio"
	}
	filterStr := "Audio Files (*.ogg;*.wav;*.mp3;*.flac;*.m4a;*.opus;*.aac)\x00*.ogg;*.wav;*.mp3;*.flac;*.m4a;*.opus;*.aac\x00Ogg Vorbis / WAV (*.ogg;*.wav)\x00*.ogg;*.wav\x00All Files (*.*)\x00*.*\x00\x00"
	filterUTF16 := utf16.Encode([]rune(filterStr))
	titleUTF16, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 4096)

	ofn := openFileNameW{
		lStructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter:  &filterUTF16[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   titleUTF16,
		flags:        ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
	}

	r, _, callErr := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		// 0 means cancelled (or CommDlgExtendedError == 0)
		return "", nil
	}
	_ = callErr
	path := syscall.UTF16ToString(buf)
	if path == "" {
		return "", fmt.Errorf("no file selected")
	}
	return path, nil
}
