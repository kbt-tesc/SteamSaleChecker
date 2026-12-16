//go:build windows

package steam

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// OpenTrailerWindow launches the local HLS player in a frameless Edge/Chrome app-mode popup window
// (no address bar or browser tabs). If no Chromium browser is found, usedAppWindow is false so
// the caller can fall back to opening playerURL in the default browser.
func OpenTrailerWindow(m MovieItem, gameTitle, storeURL string) (usedAppWindow bool, playerURL string, err error) {
	playerURL, err = PlayerURL(m, gameTitle, storeURL)
	if err != nil {
		return false, "", err
	}

	exe := findChromiumBrowser()
	if exe == "" {
		return false, playerURL, nil
	}

	w, h := TrailerWindowSize()
	cmd := exec.Command(exe,
		"--app="+playerURL,
		fmt.Sprintf("--window-size=%d,%d", w, h),
		"--new-window",
	)
	if err := cmd.Start(); err != nil {
		return false, playerURL, nil
	}
	return true, playerURL, nil
}

func findChromiumBrowser() string {
	pf86 := os.Getenv("ProgramFiles(x86)")
	pf := os.Getenv("ProgramFiles")
	localApp := os.Getenv("LOCALAPPDATA")

	candidates := []string{
		filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(localApp, "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}
