//go:build windows

package ui

import (
	"math"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

const (
	cfsPoint         = 0x0002
	cfsForcePosition = 0x0020
	cfsCandidatePos  = 0x0040
	cfsExclude       = 0x0080

	imeCModeNative    = 0x0001
	imeCModeFullShape = 0x0008
	imeSModePhrase    = 0x0008
)

var (
	modImm32                     = syscall.NewLazyDLL("imm32.dll")
	procImmGetContext            = modImm32.NewProc("ImmGetContext")
	procImmSetOpenStatus         = modImm32.NewProc("ImmSetOpenStatus")
	procImmSetConversionStatus   = modImm32.NewProc("ImmSetConversionStatus")
	procImmSetCompositionWin     = modImm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWin       = modImm32.NewProc("ImmSetCandidateWindow")
	procImmReleaseContext        = modImm32.NewProc("ImmReleaseContext")

	modUser32         = syscall.NewLazyDLL("user32.dll")
	procGetClientRect = modUser32.NewProc("GetClientRect")
)

type winPoint struct {
	X int32
	Y int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type compositionForm struct {
	Style      uint32
	CurrentPos winPoint
	Area       winRect
}

type candidateForm struct {
	Index      uint32
	Style      uint32
	CurrentPos winPoint
	Area       winRect
}

// setWindowIMEMode toggles Windows IME between direct half-width ASCII and Japanese Hiragana input.
func setWindowIMEMode(w fyne.Window, mode imeInputMode) {
	if w == nil || mode == imeModeAuto {
		return
	}
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return
	}
	nw.RunNative(func(ctx any) {
		winCtx, ok := ctx.(driver.WindowsWindowContext)
		if !ok || winCtx.HWND == 0 {
			return
		}
		himc, _, _ := procImmGetContext.Call(winCtx.HWND)
		if himc == 0 {
			return
		}
		defer procImmReleaseContext.Call(winCtx.HWND, himc)

		switch mode {
		case imeModeASCII:
			_, _, _ = procImmSetOpenStatus.Call(himc, 0)
		case imeModeJapanese:
			_, _, _ = procImmSetOpenStatus.Call(himc, 1)
			_, _, _ = procImmSetConversionStatus.Call(himc, uintptr(imeCModeNative|imeCModeFullShape), uintptr(imeSModePhrase))
		}
	})
}

// setWindowIMEPosition moves the Windows IME composition and candidate windows
// to match the focused Fyne Entry caret coordinates (DPI-aware).
func setWindowIMEPosition(w fyne.Window, caretTopLeft fyne.Position, lineHeight float32) {
	if w == nil || w.Canvas() == nil {
		return
	}
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return
	}

	canvasSize := w.Canvas().Size()
	fallbackScale := float64(w.Canvas().Scale())
	if fallbackScale <= 0 {
		fallbackScale = 1.0
	}

	nw.RunNative(func(ctx any) {
		winCtx, ok := ctx.(driver.WindowsWindowContext)
		if !ok || winCtx.HWND == 0 {
			return
		}
		hwnd := winCtx.HWND

		scaleX, scaleY := fallbackScale, fallbackScale
		var clientRC winRect
		r1, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&clientRC)))
		if r1 != 0 && canvasSize.Width > 0 && canvasSize.Height > 0 && clientRC.Right > 0 && clientRC.Bottom > 0 {
			scaleX = float64(clientRC.Right) / float64(canvasSize.Width)
			scaleY = float64(clientRC.Bottom) / float64(canvasSize.Height)
		}

		px := int32(math.Round(float64(caretTopLeft.X) * scaleX))
		pyTop := int32(math.Round(float64(caretTopLeft.Y) * scaleY))
		pyBottom := int32(math.Round(float64(caretTopLeft.Y+lineHeight) * scaleY))

		if clientRC.Right > 0 {
			if px < 0 {
				px = 0
			} else if px > clientRC.Right-16 {
				px = clientRC.Right - 16
			}
		}
		if clientRC.Bottom > 0 {
			if pyTop < 0 {
				pyTop = 0
			}
			if pyBottom > clientRC.Bottom {
				pyBottom = clientRC.Bottom
			}
		}

		himc, _, _ := procImmGetContext.Call(hwnd)
		if himc == 0 {
			return
		}
		defer procImmReleaseContext.Call(hwnd, himc)

		// Place the IME composition popup right at the caret position inside the Entry.
		cf := compositionForm{
			Style:      cfsForcePosition | cfsPoint,
			CurrentPos: winPoint{X: px, Y: pyTop},
		}
		_, _, _ = procImmSetCompositionWin.Call(himc, uintptr(unsafe.Pointer(&cf)))

		// Place the candidate dropdown cleanly beneath the input line without covering typed text.
		cand := candidateForm{
			Index:      0,
			Style:      cfsExclude,
			CurrentPos: winPoint{X: px, Y: pyTop},
			Area: winRect{
				Left:   px,
				Top:    pyTop,
				Right:  px + 4,
				Bottom: pyBottom + 4,
			},
		}
		ret, _, _ := procImmSetCandidateWin.Call(himc, uintptr(unsafe.Pointer(&cand)))
		if ret == 0 {
			// Fallback to direct candidate position if the active IME does not support CFS_EXCLUDE.
			candFallback := candidateForm{
				Index:      0,
				Style:      cfsCandidatePos,
				CurrentPos: winPoint{X: px, Y: pyBottom + 2},
			}
			_, _, _ = procImmSetCandidateWin.Call(himc, uintptr(unsafe.Pointer(&candFallback)))
		}
	})
}
