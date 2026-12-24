//go:build !windows

package main

import (
	"os/exec"
	"path/filepath"
)

func openFolder(path string) error { return exec.Command("xdg-open", path).Start() }

func showFile(path string) error { return openFolder(filepath.Dir(path)) }
