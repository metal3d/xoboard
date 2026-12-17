package xo

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"metal3d.org/autobus"
)

func TestCollectionMapping(t *testing.T) {
	tests := map[string]string{
		"VM": "vms", "vms": "vms", "host": "hosts", "SR": "srs",
		"network": "networks", "task": "tasks", "unknown": "",
	}
	for input, want := range tests {
		if got := CollectionForSSE(input); got != want {
			t.Errorf("CollectionForSSE(%q) = %q, want %q", input, got, want)
		}
	}
	if got := Channel("vms"); got != "xo.events.vms" {
		t.Errorf("channel = %q", got)
	}
}

func TestWatcherPublishesSSEChanges(t *testing.T) {
	var subscribed atomic.Int32
	allSubscribed := make(chan struct{})
	var once sync.Once

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/rest/v0/events":
			flusher, ok := w.(http.Flusher)
			if !ok {
				t.Error("response is not a flusher")
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "event: init\ndata: {\"id\":\"conn-1\"}\n\n")
			flusher.Flush()
			select {
			case <-allSubscribed:
			case <-time.After(3 * time.Second):
				t.Error("subscriptions did not complete")
			case <-r.Context().Done():
				return
			}
			fmt.Fprint(w, "event: update\ndata: {\"$subscription\":\"VM\",\"id\":\"vm-1\",\"name_label\":\"web\"}\n\n")
			flusher.Flush()
			<-r.Context().Done()
		case strings.HasPrefix(r.URL.Path, "/rest/v0/events/conn-1/subscriptions"):
			if r.Method != http.MethodPost {
				t.Errorf("subscription method = %s", r.Method)
			}
			if n := subscribed.Add(1); n == int32(len(Collections)) {
				once.Do(func() { close(allSubscribed) })
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"VM"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Token: "t", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	bus, err := autobus.New()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	sub, err := bus.Subscribe(Channel("vms"))
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()

	watcher := NewWatcher(client, bus, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	watcher.Start(ctx)
	defer watcher.Stop()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case message, ok := <-sub.Messages:
			if !ok {
				t.Fatal("subscription closed")
			}
			change, ok := message.Value.(Change)
			if !ok {
				continue
			}
			if change.Type == "update" {
				if change.ID != "vm-1" {
					t.Fatalf("change ID = %q", change.ID)
				}
				status := watcher.Status()
				if !status.Connected || status.Mode != "events" {
					t.Fatalf("watch status = %+v", status)
				}
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for an update event")
		}
	}
}

func TestWatcherFallsBackToPolling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Token: "t", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	bus, err := autobus.New()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	sub, err := bus.Subscribe(Channel("vms"))
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()

	watcher := NewWatcher(client, bus, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	watcher.Start(ctx)
	defer watcher.Stop()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case message := <-sub.Messages:
			if change, ok := message.Value.(Change); ok && change.Type == ChangeSync {
				// The initial sync is published before the 404 is classified;
				// wait for the polling status instead.
				if status := watcher.Status(); status.Mode == "polling" {
					return
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for polling fallback, status = %+v", watcher.Status())
		}
	}
}
