package xo

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
)

// FormatBytes renders a byte count in binary units.
func FormatBytes(bytes float64) string {
	if bytes <= 0 {
		return "—"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	value := bytes
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return strconv.FormatInt(int64(value), 10) + "B"
	}
	return trimFloat(value) + " " + units[unit]
}

// FormatPercent renders a 0..100 percentage.
func FormatPercent(value float64) string {
	if value < 0 {
		value = 0
	}
	if value > 0 && value < 1 {
		return i18n.T("<1%")
	}
	return strconv.FormatInt(int64(math.Round(value)), 10) + "%"
}

// FormatVCPUs renders a vCPU count without a trailing decimal.
func FormatVCPUs(value float64) string {
	return trimFloat(value)
}

// FormatAge renders a timestamp as a short age.
func FormatAge(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return HumanDuration(time.Since(t))
}

// FormatSince renders the time elapsed since t.
func FormatSince(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return HumanDuration(time.Since(t))
}

// FormatUnix renders a Unix timestamp in seconds as a short local time.
func FormatUnix(seconds float64) string {
	if seconds <= 0 {
		return "—"
	}
	return time.Unix(int64(seconds), 0).Format("2006-01-02 15:04")
}

// FormatUnixMilli renders a Unix timestamp in milliseconds as a short time.
func FormatUnixMilli(milliseconds float64) string {
	if milliseconds <= 0 {
		return "—"
	}
	return time.UnixMilli(int64(milliseconds)).Format("2006-01-02 15:04:05")
}

// HumanDuration renders a duration the way kubectl renders ages.
func HumanDuration(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	switch {
	case d < time.Minute:
		return strconv.FormatInt(int64(d.Seconds()), 10) + "s"
	case d < time.Hour:
		return strconv.FormatInt(int64(d.Minutes()), 10) + "m"
	case d < 24*time.Hour:
		return strconv.FormatInt(int64(d.Hours()), 10) + "h"
	case d < 365*24*time.Hour:
		return strconv.FormatInt(int64(d.Hours()/24), 10) + "d"
	default:
		return strconv.FormatInt(int64(d.Hours()/24/365), 10) + "y"
	}
}

// CompactList joins non-empty values, or returns an em dash.
func CompactList(values []string) string {
	clean := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			clean = append(clean, value)
		}
	}
	if len(clean) == 0 {
		return "—"
	}
	return strings.Join(clean, ", ")
}

// PowerTone maps a VM power state to a tone. Halted is neutral because a
// stopped VM is often intentional; only transitional states are warnings.
func PowerTone(state string) Tone {
	switch strings.ToLower(state) {
	case "running":
		return ToneOK
	case "paused", "suspended":
		return ToneWarn
	case "halted":
		return ToneMuted
	default:
		return ToneNeutral
	}
}

// HostTone maps a host state to a tone.
func HostTone(host Host) Tone {
	switch {
	case !host.Enabled:
		return ToneWarn
	case strings.EqualFold(host.PowerState, "Running"):
		return ToneOK
	default:
		return ToneBad
	}
}

// TaskTone maps a task status to a tone.
func TaskTone(status string) Tone {
	switch strings.ToLower(status) {
	case "success":
		return ToneOK
	case "failure":
		return ToneBad
	case "interrupted":
		return ToneWarn
	case "pending":
		return ToneInfo
	default:
		return ToneNeutral
	}
}

// UsagePercent returns used/total as a 0..100 percentage, or 0 when total is
// unknown.
func UsagePercent(used, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return used / total * 100
}

// UsageTone maps a utilisation percentage to a tone.
func UsageTone(percent float64) Tone {
	switch {
	case percent >= 90:
		return ToneBad
	case percent >= 75:
		return ToneWarn
	default:
		return ToneInfo
	}
}

// ShortID returns the first eight characters of an identifier.
func ShortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func trimFloat(value float64) string {
	if value >= 100 {
		return strconv.FormatInt(int64(math.Round(value)), 10)
	}
	text := strconv.FormatFloat(value, 'f', 1, 64)
	return strings.TrimSuffix(text, ".0")
}
