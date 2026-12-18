//go:build !windows

package ui

import (
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
)

func defaultDocumentsDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cand := filepath.Join(home, "Documents")
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand
		}
		return home
	}
	return "."
}

func showNativeSavePNGDialog(win fyne.Window, defaultFileName string, onChosen func(path string)) {
	if !strings.HasSuffix(strings.ToLower(defaultFileName), ".png") {
		defaultFileName += ".png"
	}
	d := dialog.NewFileSave(func(uc fyne.URIWriteCloser, err error) {
		if err != nil || uc == nil {
			return
		}
		p := uc.URI().Path()
		_ = uc.Close()
		if onChosen != nil && p != "" {
			onChosen(p)
		}
	}, win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".png"}))
	d.SetFileName(defaultFileName)
	if dir := defaultDocumentsDir(); dir != "" {
		if lister, err := storage.ListerForURI(storage.NewFileURI(dir)); err == nil {
			d.SetLocation(lister)
		}
	}
	d.Show()
}

func showNativeSaveMP4Dialog(win fyne.Window, defaultFileName string, onChosen func(path string), onCancel func()) {
	if !strings.HasSuffix(strings.ToLower(defaultFileName), ".mp4") {
		defaultFileName += ".mp4"
	}
	d := dialog.NewFileSave(func(uc fyne.URIWriteCloser, err error) {
		if err != nil || uc == nil {
			if onCancel != nil {
				onCancel()
			}
			return
		}
		p := uc.URI().Path()
		_ = uc.Close()
		if onChosen != nil && p != "" {
			onChosen(p)
		} else if onCancel != nil {
			onCancel()
		}
	}, win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".mp4"}))
	d.SetFileName(defaultFileName)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dir := filepath.Join(home, "Downloads")
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			dir = home
		}
		if lister, err := storage.ListerForURI(storage.NewFileURI(dir)); err == nil {
			d.SetLocation(lister)
		}
	}
	d.Show()
}
