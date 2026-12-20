//go:build !android && !ios && !mobile

package ui

import "github.com/metal3d/xoboard/internal/ui/widgets"

func (a *App) toggleConsoleFullscreen(*widgets.ConsolePanel) {}

func (a *App) exitConsoleFullscreen() {}
