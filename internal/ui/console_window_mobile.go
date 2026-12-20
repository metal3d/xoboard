//go:build android || ios || mobile

package ui

import "github.com/metal3d/xoboard/internal/xo"

type consoleWindow struct{}

func (a *App) hasConsoleWindow(string) bool { return false }

func (a *App) openConsoleWindow(*xo.Client, string, string) {}

func (a *App) focusConsoleWindow(*consoleWindow) {}

func (a *App) closeConsoleWindows() {}

func (a *App) shutdownConsoleWindows() {}
