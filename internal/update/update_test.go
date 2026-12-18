package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleFeed = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Release notes from xoboard</title>
  <entry>
    <title>XOboard v0.2.0-rc1</title>
    <link rel="alternate" type="text/html" href="https://github.com/metal3d/xoboard/releases/tag/v0.2.0-rc1"/>
  </entry>
  <entry>
    <title>XOboard v0.1.2</title>
    <link rel="alternate" type="text/html" href="https://github.com/metal3d/xoboard/releases/tag/v0.1.2"/>
  </entry>
  <entry>
    <title>XOboard v0.1.1</title>
    <link rel="alternate" type="text/html" href="https://github.com/metal3d/xoboard/releases/tag/v0.1.1"/>
  </entry>
</feed>`

func TestParseFeed(t *testing.T) {
	release, err := ParseFeed(strings.NewReader(sampleFeed))
	if err != nil {
		t.Fatalf("ParseFeed() error = %v", err)
	}
	if release.Version != "0.1.2" {
		t.Fatalf("Version = %q, want 0.1.2", release.Version)
	}
	if release.URL != "https://github.com/metal3d/xoboard/releases/tag/v0.1.2" {
		t.Fatalf("URL = %q", release.URL)
	}
}

func TestParseFeedErrors(t *testing.T) {
	tests := []struct {
		name string
		feed string
	}{
		{name: "invalid xml", feed: "<feed>"},
		{name: "empty feed", feed: `<feed xmlns="http://www.w3.org/2005/Atom"></feed>`},
		{name: "prerelease only", feed: `<feed><entry><title>v0.2.0-rc1</title><link href="https://github.com/metal3d/xoboard/releases/tag/v0.2.0-rc1"/></entry></feed>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseFeed(strings.NewReader(tt.feed)); err == nil {
				t.Fatal("ParseFeed() error = nil, want an error")
			}
		})
	}
}

func TestFetchLatest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "XOboard" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		_, _ = w.Write([]byte(sampleFeed))
	}))
	defer server.Close()

	release, err := FetchLatest(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("FetchLatest() error = %v", err)
	}
	if release.Version != "0.1.2" {
		t.Fatalf("Version = %q, want 0.1.2", release.Version)
	}
}

func TestFetchLatestHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	if _, err := FetchLatest(context.Background(), server.Client(), server.URL); err == nil {
		t.Fatal("FetchLatest() error = nil, want an error")
	}
}

func TestIsNewer(t *testing.T) {
	tests := []struct {
		name      string
		candidate string
		current   string
		want      bool
	}{
		{name: "patch update", candidate: "0.1.2", current: "0.1.1", want: true},
		{name: "tag prefix", candidate: "v0.2.0", current: "0.1.1", want: true},
		{name: "same", candidate: "0.1.1", current: "0.1.1", want: false},
		{name: "older", candidate: "0.1.0", current: "0.1.1", want: false},
		{name: "stable beats prerelease", candidate: "0.1.1", current: "0.1.1-rc1", want: true},
		{name: "invalid candidate", candidate: "latest", current: "0.1.1", want: false},
		{name: "invalid current", candidate: "0.1.2", current: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNewer(tt.candidate, tt.current); got != tt.want {
				t.Fatalf("IsNewer(%q, %q) = %v, want %v", tt.candidate, tt.current, got, tt.want)
			}
		})
	}
}
