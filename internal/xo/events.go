package xo

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/apierror"
	sdkclient "github.com/vatesfr/xenorchestra-go-sdk/v2/client"
	"metal3d.org/autobus"
)

// Change is published on the bus when an XO collection changes. Views do not
// apply the payload: they reload their snapshot from the REST API, so a missed
// event only costs freshness, never consistency.
type Change struct {
	Collection string
	Type       string
	ID         string
}

// ChangeSync is published when a watcher (re)connects so every view reloads
// the changes it may have missed.
const ChangeSync = "sync"

// Collections are the XO collections watched by the application.
var Collections = []string{"vms", "hosts", "pools", "srs", "networks", "tasks"}

// Channel returns the autobus channel of a collection.
func Channel(collection string) string {
	return "xo.events." + collection
}

// CollectionForSSE maps an SSE subscription name to an inventory collection.
func CollectionForSSE(name string) string {
	switch strings.ToLower(name) {
	case "vm", "vms":
		return "vms"
	case "host", "hosts":
		return "hosts"
	case "pool", "pools":
		return "pools"
	case "sr", "srs":
		return "srs"
	case "network", "networks":
		return "networks"
	case "task", "tasks":
		return "tasks"
	default:
		return ""
	}
}

func sseName(collection string) string {
	switch collection {
	case "vms":
		return "VM"
	case "hosts":
		return "host"
	case "pools":
		return "pool"
	case "srs":
		return "SR"
	case "networks":
		return "network"
	case "tasks":
		return "task"
	default:
		return collection
	}
}

// WatchStatus describes the state of the live event channel.
type WatchStatus struct {
	Connected bool
	Mode      string // "events", "polling" or "stopped"
	Message   string
	LastEvent time.Time
}

// Watcher follows /rest/v0/events and publishes changes on the bus. When SSE is
// unavailable it degrades to a periodic sync, which still keeps the inventory
// fresh.
type Watcher struct {
	client   *Client
	bus      autobus.Bus
	onStatus func(WatchStatus)

	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	status WatchStatus
	connID string
}

// NewWatcher creates a watcher. onStatus may be nil.
func NewWatcher(client *Client, bus autobus.Bus, onStatus func(WatchStatus)) *Watcher {
	return &Watcher{
		client:   client,
		bus:      bus,
		onStatus: onStatus,
		status:   WatchStatus{Mode: "stopped"},
	}
}

// Start launches the watch loop.
func (w *Watcher) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	w.ctx = ctx
	w.cancel = cancel
	go w.run()
}

// Stop stops the watch loop.
func (w *Watcher) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.setStatus(WatchStatus{Mode: "stopped", Message: i18n.T("Live updates stopped")})
}

// Status returns the current watch state.
func (w *Watcher) Status() WatchStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}

func (w *Watcher) setStatus(status WatchStatus) {
	w.mu.Lock()
	if status.Mode == "" {
		status.Mode = w.status.Mode
	}
	w.status = status
	w.mu.Unlock()
	if w.onStatus != nil {
		w.onStatus(status)
	}
}

func (w *Watcher) publish(collection, changeType, id string) {
	if w.bus == nil {
		return
	}
	_ = w.bus.Publish(Channel(collection), Change{Collection: collection, Type: changeType, ID: id})
}

func (w *Watcher) syncAll() {
	for _, collection := range Collections {
		w.publish(collection, ChangeSync, "")
	}
}

func (w *Watcher) run() {
	delay := time.Second
	for w.ctx.Err() == nil {
		err := w.stream()
		if w.ctx.Err() != nil {
			return
		}
		if err != nil {
			w.syncAll()
			if IsUnsupported(err) {
				w.poll()
				return
			}
			w.setStatus(WatchStatus{
				Connected: false,
				Message:   FriendlyError(err),
			})
		}
		if !waitContext(w.ctx, delay) {
			return
		}
		delay = min(delay*2, 30*time.Second)
	}
}

// stream opens one SSE connection and returns when it ends.
func (w *Watcher) stream() error {
	req, stream, err := w.client.newStreamRequest(w.ctx, "events")
	if err != nil {
		return err
	}
	resp, err := stream.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorLen))
		return apierror.NewFromResponse(req.Method, req.URL.String(), resp.StatusCode, resp.Status, body)
	}

	w.setStatus(WatchStatus{
		Connected: true,
		Mode:      "events",
		Message:   i18n.T("Live updates"),
	})
	w.syncAll()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	var event string
	var data []string

	dispatch := func() error {
		defer func() {
			event = ""
			data = nil
		}()
		if len(data) == 0 {
			return nil
		}
		payload := strings.Join(data, "\n")
		switch event {
		case "init":
			var init struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal([]byte(payload), &init); err != nil || init.ID == "" {
				return nil
			}
			w.mu.Lock()
			w.connID = init.ID
			w.mu.Unlock()
			return w.subscribeAll(init.ID)
		case "ping":
			w.mu.Lock()
			w.status.LastEvent = time.Now()
			status := w.status
			w.mu.Unlock()
			if w.onStatus != nil {
				w.onStatus(status)
			}
			return nil
		case "add", "update", "remove":
			var object struct {
				Subscription string `json:"$subscription"`
				ID           string `json:"id"`
			}
			if err := json.Unmarshal([]byte(payload), &object); err != nil {
				return nil
			}
			collection := CollectionForSSE(object.Subscription)
			if collection == "" {
				return nil
			}
			w.publish(collection, event, object.ID)
			w.mu.Lock()
			w.status.LastEvent = time.Now()
			w.mu.Unlock()
			return nil
		default:
			return nil
		}
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := dispatch(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue // comment / keepalive
		}
		field, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			event = value
		case "data":
			data = append(data, value)
		}
	}
	return scanner.Err()
}

// subscribeAll asks the SSE connection to stream every watched collection.
func (w *Watcher) subscribeAll(connID string) error {
	for _, collection := range Collections {
		payload := map[string]any{
			"collection": sseName(collection),
			"fields":     []string{"*"},
		}
		var response struct {
			ID string `json:"id"`
		}
		resource := "events/" + connID + "/subscriptions"
		if err := sdkclient.TypedPost(w.ctx, w.client.rest, resource, payload, &response); err != nil {
			return fmt.Errorf(i18n.T("subscribe to %s: %w"), collection, err)
		}
	}
	return nil
}

// poll keeps the inventory fresh when the XO version has no SSE endpoint.
func (w *Watcher) poll() {
	w.setStatus(WatchStatus{
		Connected: true,
		Mode:      "polling",
		Message:   i18n.T("Polling every 15s (SSE unavailable)"),
	})
	w.syncAll()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.mu.Lock()
			w.status.LastEvent = time.Now()
			w.mu.Unlock()
			w.syncAll()
		}
	}
}

func waitContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
