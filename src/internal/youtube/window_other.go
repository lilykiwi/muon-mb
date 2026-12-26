//go:build !windows

package youtube

import "os/exec"

func hideWindow(*exec.Cmd) {}
