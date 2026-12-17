package xo

import (
	"testing"
	"time"
)

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{0, "—"},
		{512, "512B"},
		{1536, "1.5 KiB"},
		{1 << 30, "1 GiB"},
		{1.5 * (1 << 30), "1.5 GiB"},
		{2 << 40, "2 TiB"},
	}
	for _, test := range tests {
		if got := FormatBytes(test.value); got != test.want {
			t.Errorf("FormatBytes(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestFormatPercent(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{0, "0%"},
		{0.4, "<1%"},
		{42.4, "42%"},
		{99.6, "100%"},
	}
	for _, test := range tests {
		if got := FormatPercent(test.value); got != test.want {
			t.Errorf("FormatPercent(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestHumanDuration(t *testing.T) {
	tests := []struct {
		value time.Duration
		want  string
	}{
		{30 * time.Second, "30s"},
		{5 * time.Minute, "5m"},
		{3 * time.Hour, "3h"},
		{50 * time.Hour, "2d"},
		{400 * 24 * time.Hour, "1y"},
	}
	for _, test := range tests {
		if got := HumanDuration(test.value); got != test.want {
			t.Errorf("HumanDuration(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestFormatUnix(t *testing.T) {
	if got := FormatUnix(0); got != "—" {
		t.Errorf("zero timestamp = %q", got)
	}
	if got := FormatUnix(1700000000); got == "—" || len(got) != len("2023-11-14 22:13") {
		t.Errorf("timestamp = %q", got)
	}
}

func TestCompactList(t *testing.T) {
	if got := CompactList(nil); got != "—" {
		t.Errorf("empty list = %q", got)
	}
	if got := CompactList([]string{"prod", " ", "web"}); got != "prod, web" {
		t.Errorf("list = %q", got)
	}
}

func TestTones(t *testing.T) {
	tests := []struct {
		name string
		got  Tone
		want Tone
	}{
		{"power running", PowerTone("Running"), ToneOK},
		{"power paused", PowerTone("Paused"), ToneWarn},
		{"power halted", PowerTone("Halted"), ToneMuted},
		{"task success", TaskTone("success"), ToneOK},
		{"task failure", TaskTone("failure"), ToneBad},
		{"usage low", UsageTone(40), ToneInfo},
		{"usage high", UsageTone(80), ToneWarn},
		{"usage critical", UsageTone(95), ToneBad},
	}
	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}
}
