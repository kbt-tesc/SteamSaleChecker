//go:build windows

package steam

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func hideCmdWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func findFFmpeg() string {
	if p, err := exec.LookPath("ffmpeg.exe"); err == nil {
		return p
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}

	localApp := os.Getenv("LOCALAPPDATA")
	userProfile := os.Getenv("USERPROFILE")
	candidates := []string{
		filepath.Join(localApp, "Microsoft", "WinGet", "Links", "ffmpeg.exe"),
		filepath.Join(userProfile, "scoop", "shims", "ffmpeg.exe"),
		`C:\ProgramData\chocolatey\bin\ffmpeg.exe`,
		`C:\ffmpeg\bin\ffmpeg.exe`,
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}
