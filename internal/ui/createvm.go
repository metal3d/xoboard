package ui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// This file implements the read-only New VM preview. It loads templates and
// template devices with GET requests and never posts a create request.

// showCreateVM opens a read-only preview of the Xen Orchestra VM creation
// flow. It loads templates with GET requests and never sends a create action.
func (a *App) showCreateVM() {
	if a.win == nil {
		return
	}
	if a.client == nil || a.inv == nil {
		a.status.SetMessage(tr("Connect to Xen Orchestra before creating a VM."), xo.ToneWarn)
		return
	}

	body := container.NewStack(container.NewCenter(widget.NewLabel(tr("Loading templates…"))))
	scroll := container.NewVScroll(container.New(layout.NewCustomPaddedLayout(12, 14, 14, 14), body))
	content := widgets.NewWheelScroll(scroll).Widget()
	d := dialog.NewCustom(tr("New virtual machine (preview)"), tr("Close"), content, a.win)
	d.Resize(fyne.NewSize(820, 760))
	d.Show()

	client := a.client
	a.status.SetMessage(tr("Loading VM templates…"), xo.ToneInfo)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var (
			isoVDIs []xo.VDI
			isoErr  error
			isoWG   sync.WaitGroup
		)
		isoWG.Go(func() {
			isoVDIs, isoErr = client.VDIs(ctx)
		})
		templates, err := client.VMTemplates(ctx)
		isoWG.Wait()
		fyne.Do(func() {
			a.status.SetMessage("", xo.ToneNeutral)
			var form fyne.CanvasObject
			switch {
			case err != nil:
				form = a.createVMError(err)
			case len(templates) == 0:
				form = a.createVMEmpty()
			default:
				form = a.newCreateVMBuilderWithISOs(templates, isoVDIs, isoErr).root
			}
			body.Objects = []fyne.CanvasObject{form}
			body.Refresh()
		})
	}()
}

func (a *App) createVMError(err error) fyne.CanvasObject {
	message := widget.NewLabel(xo.FriendlyError(err))
	message.Wrapping = fyne.TextWrapWord
	message.Importance = widget.DangerImportance
	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("VM templates")),
		message,
		mutedLabel(tr("XOboard only sends GET requests. Nothing was created.")),
	))
}

func (a *App) createVMEmpty() fyne.CanvasObject {
	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("VM templates")),
		widget.NewLabel(tr("No VM template is available to this account.")),
		mutedLabel(tr("A template is required to seed the creation preview.")),
	))
}

// isDiskTemplate reports whether the template already owns a disk. Those
// templates accept cloud-init install settings; diskless templates are
// installed from the network or an ISO.
func isDiskTemplate(template xo.VM) bool {
	return len(template.VBDs) > 0 && template.Name != "Other install media"
}

func templateOption(template xo.VM) string {
	parts := make([]string, 0, 4)
	if template.CPUs.Number > 0 {
		parts = append(parts, xo.FormatVCPUs(template.CPUs.Number)+" vCPU")
	}
	if template.Memory.Size > 0 {
		parts = append(parts, xo.FormatBytes(template.Memory.Size))
	}
	if template.OSVersion.Name != "" {
		parts = append(parts, template.OSVersion.Name)
	}
	if len(parts) == 0 {
		return template.Name
	}
	return template.Name + " — " + strings.Join(parts, " · ")
}

func templateDescription(template xo.VM) string {
	parts := make([]string, 0, 2)
	if template.Description != "" {
		parts = append(parts, template.Description)
	}
	if template.OSVersion.Name != "" {
		parts = append(parts, trf("Guest: %s", template.OSVersion.Name))
	}
	if len(parts) == 0 {
		return tr("No template description.")
	}
	return strings.Join(parts, " · ")
}

// templateOptions builds unique labels. The source pool is part of every
// label, then a short identifier is added only when two templates in the same
// pool still have the same label.
func templateOptions(templates []xo.VM, poolName func(string) string) ([]string, map[string]xo.VM) {
	sorted := slices.Clone(templates)
	slices.SortStableFunc(sorted, func(a, b xo.VM) int {
		poolA, poolB := "", ""
		if poolName != nil {
			poolA, poolB = poolName(a.Pool), poolName(b.Pool)
		}
		if order := strings.Compare(strings.ToLower(poolA), strings.ToLower(poolB)); order != 0 {
			return order
		}
		return strings.Compare(strings.ToLower(templateOption(a)), strings.ToLower(templateOption(b)))
	})

	labels := make([]string, 0, len(sorted))
	byLabel := make(map[string]xo.VM, len(sorted))
	used := make(map[string]bool, len(sorted))
	for _, template := range sorted {
		base := templateOption(template)
		if poolName != nil {
			if pool := strings.TrimSpace(poolName(template.Pool)); pool != "" {
				base += " · " + pool
			}
		}
		label := uniqueChoiceLabel(base, template.ID, used)
		labels = append(labels, label)
		byLabel[label] = template
	}
	return labels, byLabel
}

func uniqueChoiceLabel(base, id string, used map[string]bool) string {
	if !used[base] {
		used[base] = true
		return base
	}
	candidate := base + " · " + xo.ShortID(id)
	if !used[candidate] {
		used[candidate] = true
		return candidate
	}
	for index := 2; ; index++ {
		candidate = fmt.Sprintf("%s · %s (%d)", base, xo.ShortID(id), index)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

// formatGiB renders a byte count as a compact GiB number.
func formatGiB(bytes float64) string {
	if bytes <= 0 {
		return "0"
	}
	value := bytes / (1 << 30)
	text := strconv.FormatFloat(value, 'f', 2, 64)
	text = strings.TrimRight(text, "0")
	return strings.TrimRight(text, ".")
}
