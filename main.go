package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"steam-sale-checker/internal/ui"
)

//go:embed assets/icon.png
var embeddedIconPNG []byte

func resolveDataDir() string {
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidate := filepath.Join(exeDir, "data")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		if _, err := os.Stat(filepath.Join(exeDir, "go.mod")); err == nil {
			return candidate
		}
	}
	return "data"
}

func main() {
	// Tune Go GC for lower desktop resident memory footprint unless user overrides via env vars.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(256 << 20) // Soft 256 MiB heap limit
	}

	dataDir := resolveDataDir()

	defer func() {
		if r := recover(); r != nil {
			_ = os.MkdirAll(dataDir, 0o755)
			msg := fmt.Sprintf("[%s] PANIC: %v\n%s\n", time.Now().Format(time.RFC3339), r, string(debug.Stack()))
			_ = os.WriteFile(filepath.Join(dataDir, "crash.log"), []byte(msg), 0o644)
		}
	}()

	a := app.NewWithID("dev.local.steamsalechecker")
	th := ui.NewJapaneseTheme()
	a.Settings().SetTheme(th)

	iconRes := fyne.NewStaticResource("icon.png", embeddedIconPNG)
	a.SetIcon(iconRes)

	appUI := ui.NewAppUI(a, dataDir, th)
	appUI.Window().SetIcon(iconRes)
	appUI.Window().ShowAndRun()
}
