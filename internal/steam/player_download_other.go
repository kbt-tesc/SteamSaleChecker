//go:build !windows

package steam

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}

func findFFmpeg() string {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}
