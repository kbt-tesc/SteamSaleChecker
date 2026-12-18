//go:build windows

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

var (
	modComdlg32              = syscall.NewLazyDLL("comdlg32.dll")
	procGetSaveFileNameW     = modComdlg32.NewProc("GetSaveFileNameW")
	modShell32               = syscall.NewLazyDLL("shell32.dll")
	procSHGetKnownFolderPath = modShell32.NewProc("SHGetKnownFolderPath")
	modOle32                 = syscall.NewLazyDLL("ole32.dll")
	procCoTaskMemFree        = modOle32.NewProc("CoTaskMemFree")
)

const (
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnExplorer        = 0x00080000
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// FOLDERID_Documents = {FDD39AD0-238F-46F9-ADB4-6C85480369C7}
var folderIDDocuments = winGUID{
	Data1: 0xFDD39AD0,
	Data2: 0x238F,
	Data3: 0x46F9,
	Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7},
}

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

// defaultDocumentsDir returns the user's Windows "Documents" (マイドキュメント) folder.
func defaultDocumentsDir() string {
	var pPath *uint16
	r1, _, _ := procSHGetKnownFolderPath.Call(
		uintptr(unsafe.Pointer(&folderIDDocuments)),
		0,
		0,
		uintptr(unsafe.Pointer(&pPath)),
	)
	if r1 == 0 && pPath != nil {
		defer func() {
			procCoTaskMemFree.Call(uintptr(unsafe.Pointer(pPath)))
		}()
		dir := utf16PtrToString(pPath)
		if dir != "" {
			return dir
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cand := filepath.Join(home, "Documents")
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand
		}
		return home
	}
	return "."
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	const maxChars = 32768
	s := unsafe.Slice(p, maxChars)
	for i, v := range s {
		if v == 0 {
			return syscall.UTF16ToString(s[:i])
		}
	}
	return ""
}

// showNativeSavePNGDialog opens the standard Windows Explorer Save As dialog
// with "Documents" (マイドキュメント) as the default folder.
func showNativeSavePNGDialog(win fyne.Window, defaultFileName string, onChosen func(path string)) {
	var hwnd uintptr
	if nw, ok := win.(driver.NativeWindow); ok {
		nw.RunNative(func(ctx any) {
			if wctx, ok := ctx.(driver.WindowsWindowContext); ok {
				hwnd = wctx.HWND
			}
		})
	}

	initDir := defaultDocumentsDir()
	if !strings.HasSuffix(strings.ToLower(defaultFileName), ".png") {
		defaultFileName += ".png"
	}

	go func() {
		buf := make([]uint16, 4096)
		initName, _ := syscall.UTF16FromString(defaultFileName)
		copy(buf, initName)

		// Double-null-terminated Win32 filter string.
		filter := utf16DoubleNull("PNG 画像 (*.png)", "*.png", "すべてのファイル (*.*)", "*.*")
		titlePtr, _ := syscall.UTF16PtrFromString("PNG として保存")
		initDirPtr, _ := syscall.UTF16PtrFromString(initDir)
		defExtPtr, _ := syscall.UTF16PtrFromString("png")

		ofn := openFileNameW{
			lStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
			hwndOwner:       hwnd,
			lpstrFilter:     &filter[0],
			nFilterIndex:    1,
			lpstrFile:       &buf[0],
			nMaxFile:        uint32(len(buf)),
			lpstrInitialDir: initDirPtr,
			lpstrTitle:      titlePtr,
			flags:           ofnExplorer | ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir,
			lpstrDefExt:     defExtPtr,
		}

		ret, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
		if ret == 0 {
			return // User cancelled
		}
		chosen := syscall.UTF16ToString(buf)
		if chosen == "" {
			return
		}
		if filepath.Ext(chosen) == "" {
			chosen += ".png"
		}
		fyne.Do(func() {
			if onChosen != nil {
				onChosen(chosen)
			}
		})
	}()
}

func utf16DoubleNull(parts ...string) []uint16 {
	var out []uint16
	for _, p := range parts {
		u, _ := syscall.UTF16FromString(p)
		out = append(out, u...)
	}
	out = append(out, 0)
	return out
}
