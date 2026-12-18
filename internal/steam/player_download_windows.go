//go:build windows

package steam

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func hideCmdWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// CanAutoInstallFFmpeg reports whether winget is available for one-click ffmpeg installation.
func CanAutoInstallFFmpeg() bool {
	_, err := exec.LookPath("winget.exe")
	return err == nil
}

// InstallFFmpeg installs ffmpeg via winget on Windows without opening a console window.
func InstallFFmpeg(ctx context.Context) error {
	wingetPath, err := exec.LookPath("winget.exe")
	if err != nil {
		return fmt.Errorf("winget が見つからないため自動インストールできません")
	}
	cmd := exec.CommandContext(ctx, wingetPath,
		"install", "--id", "Gyan.FFmpeg", "-e",
		"--accept-package-agreements", "--accept-source-agreements",
		"--disable-interactivity",
	)
	hideCmdWindow(cmd)

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(out.String())
		if len(detail) > 220 {
			detail = detail[len(detail)-220:]
		}
		if detail != "" {
			return fmt.Errorf("winget による ffmpeg インストールに失敗しました: %s", detail)
		}
		return fmt.Errorf("winget による ffmpeg インストールに失敗しました: %w", err)
	}
	if findFFmpeg() == "" {
		return fmt.Errorf("ffmpeg のインストール処理は終了しましたが実行ファイルを検出できませんでした（アプリ再起動をお試しください）")
	}
	return nil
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
