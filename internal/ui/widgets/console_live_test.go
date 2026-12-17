//go:build live

package widgets

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

// TestLiveConsoleRender is an opt-in test that opens a real console through
// XOBOARD_TEST_SERVER / XOBOARD_TEST_TOKEN_FILE, waits for a frame and captures
// the console panel. Set XOBOARD_RENDER to a prefix to keep the PNG.
func TestLiveConsoleRender(t *testing.T) {
	server := os.Getenv("XOBOARD_TEST_SERVER")
	tokenFile := os.Getenv("XOBOARD_TEST_TOKEN_FILE")
	vmSelector := os.Getenv("XOBOARD_TEST_VM")
	if server == "" || tokenFile == "" || vmSelector == "" {
		t.Skip("set XOBOARD_TEST_SERVER, XOBOARD_TEST_TOKEN_FILE and XOBOARD_TEST_VM")
	}
	data, err := os.ReadFile(tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	client, err := xo.NewClient(xo.Config{Server: server, Token: strings.TrimSpace(string(data)), Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	inv, err := client.Inventory(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var vm xo.VM
	for _, candidate := range inv.VMs {
		if candidate.ID == vmSelector || candidate.Name == vmSelector {
			vm = candidate
			break
		}
	}
	if vm.ID == "" {
		t.Fatalf("XOBOARD_TEST_VM=%q was not found", vmSelector)
	}

	console, err := client.OpenConsole(ctx, vm.ID)
	if err != nil {
		t.Fatalf("open console: %v", err)
	}
	defer console.Close()
	select {
	case <-console.Updates():
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for a console frame")
	}
	frame := console.Snapshot()
	if frame == nil {
		t.Fatal("empty console frame")
	}

	fyneApp := test.NewApp()
	defer fyneApp.Quit()
	panel := NewConsolePanel(client, vm.ID)
	width, height := console.Size()
	panel.view.Image = frame
	panel.view.Refresh()
	panel.setStatus(xo.ToneOK, fmt.Sprintf("%d×%d · connected", width, height))

	window := test.NewWindow(panel.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(900, 650))
	window.Canvas().Content().Refresh()
	capture(t, "console-live", window.Canvas().Capture())
}
