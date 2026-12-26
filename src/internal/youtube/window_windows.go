package youtube

import (
	"os/exec"
	"syscall"
)

// muon has no console, so yt-dlp would flash one up
func hideWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
