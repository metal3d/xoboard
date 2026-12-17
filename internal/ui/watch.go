package ui

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
	"metal3d.org/autobus"

	"github.com/metal3d/xoboard/internal/xo"
)

// defaultMaxDelay bounds how long a continuous stream of XO events can
// postpone a refresh. The quiet period handles bursts; this is the safety net.
const defaultMaxDelay = 3 * time.Second

// busSubscription is a view subscription to the XO event bus.
type busSubscription struct {
	cancel context.CancelFunc
	sub    *autobus.QuietSubscription
}

func (s *busSubscription) stop() {
	if s == nil {
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.sub != nil {
		_ = s.sub.Close()
	}
}

// subscribe listens to the bus for the given collections. Autobus coalesces
// bursts: onChange runs at most once after a quiet period, or once per
// defaultMaxDelay under a continuous stream. The callback runs on the Fyne
// goroutine.
func subscribe(bus autobus.Bus, collections []string, quiet time.Duration, onChange func()) *busSubscription {
	if bus == nil || len(collections) == 0 {
		return nil
	}

	channels := make([]string, len(collections))
	for i, collection := range collections {
		channels[i] = xo.Channel(collection)
	}
	sub, err := bus.SubscribeWhenQuiet(channels, quiet, autobus.WithMaxDelay(defaultMaxDelay))
	if err != nil {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-sub.Messages:
				if !ok {
					return
				}
				fyne.Do(onChange)
			}
		}
	}()

	return &busSubscription{cancel: cancel, sub: sub}
}
