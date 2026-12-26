//go:build !windows

package main

// SnapArea is for windows' tiling popup, there's nothing to do elsewhere.
func (a *App) SnapArea(x, y, w, h int) {}
