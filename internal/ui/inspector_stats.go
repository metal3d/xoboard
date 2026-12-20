package ui

import (
	"context"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"fyne.io/x/fyne/widget/charts"
	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// This file owns the Live usage card, XAPI history charts and the 20-second
// refresh loop used while the inspector is visible.

func (i *inspector) usageCard() fyne.CanvasObject {
	i.statsMeters = container.NewVBox(mutedLabel(tr("Loading live statistics…")))

	i.cpuChart = charts.NewLineChart(
		charts.WithLineWidth(2),
		charts.WithFill(true),
		charts.WithLabels(false),
		charts.WithLegend(false),
		charts.WithGrid(true),
		charts.WithLineColor(ToneColor(xo.ToneInfo)),
		charts.WithYFormat(func(value float64) string { return xo.FormatPercent(value) }),
		charts.WithTooltipFormatter(func(info charts.HoverInfo) string {
			return xo.FormatPercent(info.Value)
		}),
	)
	i.memChart = charts.NewLineChart(
		charts.WithLineWidth(2),
		charts.WithFill(true),
		charts.WithLabels(false),
		charts.WithLegend(false),
		charts.WithGrid(true),
		charts.WithLineColor(ToneColor(xo.ToneOK)),
		charts.WithYFormat(func(value float64) string { return xo.FormatBytes(value) }),
		charts.WithTooltipFormatter(func(info charts.HoverInfo) string {
			return xo.FormatBytes(info.Value)
		}),
	)
	i.memChartNote = mutedLabel(tr("Guest memory usage is not reported by Xen Orchestra."))
	i.memChartNote.Wrapping = fyne.TextWrapWord
	i.memChartNote.Hide()
	i.statsCharts = container.NewVBox(
		mutedLabel(tr("XAPI samples · 1 min · refreshed every 20 s")),
		mutedLabel(tr("CPU · last 2 h")),
		widgets.FitWidth(i.cpuChart),
		mutedLabel(tr("Memory used · last 2 h")),
		widgets.FitWidth(i.memChart),
		i.memChartNote,
	)
	i.statsCharts.Hide()
	i.statsSlot = container.NewVBox(i.statsMeters, i.statsCharts)

	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Live usage"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		i.statsSlot,
	))
}

func (i *inspector) loadStats() {
	if i.statsSlot == nil || i.client == nil {
		return
	}
	seq := i.seq
	client := i.client
	kind := i.kind
	id := i.row.ID

	// A halted or suspended VM and a stopped host have no live counters. Show
	// the memory record from the object instead of provoking a 422 from XAPI.
	if (kind == "vms" && i.vm != nil && !strings.EqualFold(i.vm.PowerState, "Running")) ||
		(kind == "hosts" && i.host != nil && !strings.EqualFold(i.host.PowerState, "Running")) {
		rows := make([]fyne.CanvasObject, 0, 2)
		if i.vm != nil {
			rows = append(rows,
				usageRow(tr("CPU"), 0, false),
				usageRow(tr("Memory"), xo.UsagePercent(i.vm.Memory.Usage, i.vm.Memory.Size), i.vm.Memory.Size > 0,
					trf("%s of %s", xo.FormatBytes(i.vm.Memory.Usage), xo.FormatBytes(i.vm.Memory.Size))),
				mutedLabel(tr("Live counters are only available while the VM is running.")),
			)
		} else if i.host != nil {
			rows = append(rows,
				usageRow(tr("CPU"), 0, false),
				usageRow(tr("Memory"), xo.UsagePercent(i.host.Memory.Usage, i.host.Memory.Size), i.host.Memory.Size > 0,
					trf("%s of %s", xo.FormatBytes(i.host.Memory.Usage), xo.FormatBytes(i.host.Memory.Size))),
				mutedLabel(tr("Live counters are only available while the host is running.")),
			)
		}
		i.setStatsMeters(rows)
		i.statsCharts.Hide()
		i.scheduleStatsRefresh(seq)
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var stats xo.Stats
		var err error
		switch kind {
		case "vms":
			stats, err = client.VMStats(ctx, id)
		case "hosts":
			stats, err = client.HostStats(ctx, id)
		default:
			return
		}
		fyne.Do(func() {
			if i.seq != seq || i.statsSlot == nil {
				return
			}
			if err != nil {
				message := trf("Live statistics unavailable: %s", xo.FriendlyError(err))
				if xo.IsUnprocessable(err) {
					message = tr("Live statistics are not available in this power state.")
				}
				messageLabel := mutedLabel(message)
				messageLabel.Wrapping = fyne.TextWrapWord
				i.setStatsMeters([]fyne.CanvasObject{messageLabel})
				i.statsCharts.Hide()
				i.scheduleStatsRefresh(seq)
				return
			}
			var rows []fyne.CanvasObject
			if kind == "vms" && i.vm != nil {
				memUsed, memTotal := stats.MemUsed, stats.MemTotal
				memAvailable := len(stats.Memory) > 0
				if !memAvailable && i.vm.Memory.Usage > 0 && i.vm.Memory.Size > 0 {
					memUsed, memTotal = i.vm.Memory.Usage, i.vm.Memory.Size
					memAvailable = true
				}
				detail := ""
				switch {
				case memAvailable:
					detail = trf("%s of %s", xo.FormatBytes(memUsed), xo.FormatBytes(memTotal))
				case memTotal > 0:
					detail = trf("%s allocated · guest memory usage is not reported", xo.FormatBytes(memTotal))
				default:
					detail = tr("Guest memory usage is not reported by Xen Orchestra.")
				}
				rows = append(rows, usageRow(tr("CPU"), stats.CPUPercent, len(stats.CPU) > 0))
				rows = append(rows, usageRow(tr("Memory"), xo.UsagePercent(memUsed, memTotal), memAvailable, detail))
			} else if kind == "hosts" && i.host != nil {
				memPct := xo.UsagePercent(i.host.Memory.Usage, i.host.Memory.Size)
				rows = append(rows, usageRow(tr("CPU"), stats.CPUPercent, len(stats.CPU) > 0))
				rows = append(rows, usageRow(tr("Memory"), memPct, i.host.Memory.Size > 0,
					trf("%s of %s", xo.FormatBytes(i.host.Memory.Usage), xo.FormatBytes(i.host.Memory.Size))))
			}
			if len(rows) == 0 {
				rows = append(rows, mutedLabel(tr("No live statistics available.")))
			}
			i.setStatsMeters(rows)
			i.setStatsCharts(stats)
			i.scheduleStatsRefresh(seq)
		})
	}()
}

func (i *inspector) setStatsMeters(rows []fyne.CanvasObject) {
	if i.statsMeters == nil {
		return
	}
	i.statsMeters.Objects = rows
	i.statsMeters.Refresh()
}

func (i *inspector) setStatsCharts(stats xo.Stats) {
	if i.statsCharts == nil || i.cpuChart == nil || i.memChart == nil {
		return
	}
	cpu := chartSamples(stats.CPU)
	memory := chartSamples(stats.Memory)
	if len(cpu) == 0 && len(memory) == 0 {
		i.statsCharts.Hide()
		return
	}
	if len(cpu) > 0 {
		i.cpuChart.SetSeries(charts.Series{Name: tr("CPU"), Samples: cpu})
	}
	if len(memory) > 0 {
		i.memChart.SetSeries(charts.Series{Name: tr("Memory"), Samples: memory})
		i.memChart.Show()
		i.memChartNote.Hide()
	} else {
		if i.kind == "vms" {
			i.memChartNote.SetText(tr("Guest memory usage is not reported by Xen Orchestra."))
		} else {
			i.memChartNote.SetText(tr("Memory usage is not reported by Xen Orchestra."))
		}
		i.memChart.Hide()
		i.memChartNote.Show()
	}
	i.statsCharts.Show()
	i.statsCharts.Refresh()
}

func chartSamples(samples []xo.Sample) []charts.Sample {
	out := make([]charts.Sample, 0, len(samples))
	for _, sample := range samples {
		out = append(out, charts.Sample{X: float64(sample.T.Unix()), Y: sample.V})
	}
	return out
}

func (i *inspector) scheduleStatsRefresh(seq int) {
	if i.statsTimer != nil {
		i.statsTimer.Stop()
	}
	i.statsTimer = time.AfterFunc(20*time.Second, func() {
		fyne.Do(func() {
			if i.seq == seq && i.root != nil && i.root.Visible() {
				i.loadStats()
			}
		})
	})
}

func usageRow(label string, percent float64, available bool, details ...string) fyne.CanvasObject {
	value := "—"
	if available {
		value = xo.FormatPercent(percent)
	}
	title := widget.NewLabelWithStyle(label, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	meter := widgets.NewMeter(0)
	if available {
		meter.SetValue(percent / 100)
		meter.Color = ToneColor(xo.UsageTone(percent))
	}
	detail := ""
	if len(details) > 0 {
		detail = details[0]
	}
	detailLabel := mutedLabel(detail)
	detailLabel.Wrapping = fyne.TextWrapWord
	return container.NewVBox(
		container.NewHBox(title, layout.NewSpacer(), widget.NewLabel(value)),
		meter,
		detailLabel,
	)
}
