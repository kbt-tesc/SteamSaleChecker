//go:build !windows

package ui

import "fyne.io/fyne/v2"

func setWindowIMEMode(_ fyne.Window, _ imeInputMode) {}

func setWindowIMEPosition(_ fyne.Window, _ fyne.Position, _ float32) {}
