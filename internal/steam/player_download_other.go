//go:build !windows

package steam

import (
	"context"
	"fmt"
	"os/exec"
)

func hideCmdWindow(_ *exec.Cmd) {}

func CanAutoInstallFFmpeg() bool { return false }

func InstallFFmpeg(_ context.Context) error {
	return fmt.Errorf("自動インストールは Windows (winget) のみ対応しています")
}

func findFFmpeg() string {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}
