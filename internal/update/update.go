// Package update checks the public GitHub releases feed for newer XOboard
// versions.
package update

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// FeedURL is the public Atom feed of published XOboard releases.
const FeedURL = "https://github.com/metal3d/xoboard/releases.atom"

// Release is a published release parsed from the Atom feed.
type Release struct {
	Version string
	URL     string
}

// Version is a semantic version used for release comparisons.
type Version struct {
	Major int
	Minor int
	Patch int
	Pre   string
}

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title string `xml:"title"`
	Links []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"link"`
}

// FetchLatest downloads and parses the releases feed, returning the highest
// stable release. Prereleases are ignored so stable users are not prompted
// for a release candidate.
func FetchLatest(ctx context.Context, client *http.Client, feedURL string) (Release, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/atom+xml, application/xml;q=0.9, text/xml;q=0.8")
	req.Header.Set("User-Agent", "XOboard")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("release feed returned %s", resp.Status)
	}
	return ParseFeed(io.LimitReader(resp.Body, 1<<20))
}

// ParseFeed parses a GitHub releases Atom feed and returns its highest stable
// release.
func ParseFeed(r io.Reader) (Release, error) {
	var feed atomFeed
	if err := xml.NewDecoder(r).Decode(&feed); err != nil {
		return Release{}, fmt.Errorf("parse release feed: %w", err)
	}
	var latest Release
	var latestVersion Version
	found := false
	for _, entry := range feed.Entries {
		version, releaseURL, ok := releaseFromEntry(entry)
		if !ok || version.Pre != "" {
			continue
		}
		if !found || CompareVersions(version, latestVersion) > 0 {
			latest = Release{Version: version.String(), URL: releaseURL}
			latestVersion = version
			found = true
		}
	}
	if !found {
		return Release{}, errors.New("release feed contains no stable release")
	}
	return latest, nil
}

func releaseFromEntry(entry atomEntry) (Version, string, bool) {
	for _, link := range entry.Links {
		if !strings.Contains(link.Href, "/releases/tag/") {
			continue
		}
		parsed, err := url.Parse(link.Href)
		if err != nil {
			continue
		}
		tag := path.Base(parsed.Path)
		if version, ok := ParseVersion(tag); ok {
			return version, link.Href, true
		}
	}
	for _, field := range strings.Fields(entry.Title) {
		if version, ok := ParseVersion(field); ok {
			return version, "", true
		}
	}
	return Version{}, "", false
}

// ParseVersion parses a semver tag such as v0.1.2, 0.1.2-rc1 or 0.1.2+build.
func ParseVersion(raw string) (Version, bool) {
	value := strings.TrimSpace(raw)
	value = strings.TrimPrefix(value, "v")
	value = strings.TrimPrefix(value, "V")
	if value == "" {
		return Version{}, false
	}
	if i := strings.IndexByte(value, '+'); i >= 0 {
		value = value[:i]
	}
	pre := ""
	if i := strings.IndexByte(value, '-'); i >= 0 {
		pre = value[i+1:]
		value = value[:i]
	}
	parts := strings.Split(value, ".")
	if len(parts) < 3 {
		return Version{}, false
	}
	nums := [3]int{}
	for i := range nums {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return Version{}, false
		}
		nums[i] = n
	}
	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2], Pre: pre}, true
}

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

// CompareVersions returns -1, 0 or 1 when a is older, equal or newer than b.
func CompareVersions(a, b Version) int {
	for _, pair := range [][2]int{
		{a.Major, b.Major},
		{a.Minor, b.Minor},
		{a.Patch, b.Patch},
	} {
		if pair[0] < pair[1] {
			return -1
		}
		if pair[0] > pair[1] {
			return 1
		}
	}
	switch {
	case a.Pre == b.Pre:
		return 0
	case a.Pre == "":
		return 1
	case b.Pre == "":
		return -1
	case a.Pre < b.Pre:
		return -1
	default:
		return 1
	}
}

// IsNewer reports whether candidate is a newer version than current.
func IsNewer(candidate, current string) bool {
	c, ok := ParseVersion(candidate)
	if !ok {
		return false
	}
	cur, ok := ParseVersion(current)
	if !ok {
		return false
	}
	return CompareVersions(c, cur) > 0
}
