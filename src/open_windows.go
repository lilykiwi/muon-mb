package main

import (
	"os/exec"
	"syscall"
)

// explorer wants the whole path quoted, or commas split it
func openFolder(path string) error { return explorer(`"` + path + `"`) }

// showFile opens the folder with the file highlighted.
func showFile(path string) error { return explorer(`/select,"` + path + `"`) }

func explorer(args string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "explorer.exe " + args}
	return cmd.Start()
}
