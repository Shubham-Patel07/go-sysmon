package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
	"github.com/Shubham-Patel07/go-sysmon/internal/render"
)

// clearScreen is the ANSI escape sequence "move cursor home, clear screen".
const clearScreen = "\033[H\033[2J"

// watchOptions controls the refresh loop.
type watchOptions struct {
	interval time.Duration
	count    int  // stop after this many refreshes; 0 = until cancelled
	clear    bool // clear the terminal before each refresh (text mode)
}

// onSnapshot is called after each refresh, before it is rendered. It lets
// the caller inspect a snapshot (used for alerts in chapter 09).
type onSnapshot func(*metrics.Snapshot)

// watch collects and renders snapshots every interval until ctx is
// cancelled (Ctrl+C) or count refreshes have been shown.
func watch(ctx context.Context, c *metrics.Collector, r render.Renderer, out io.Writer, opts watchOptions, hook onSnapshot) error {
	// The ticker is created after the first snapshot: that first Collect
	// already waits one interval to take its two readings.
	var ticker *time.Ticker
	defer func() {
		if ticker != nil {
			ticker.Stop()
		}
	}()

	for shown := 0; opts.count == 0 || shown < opts.count; shown++ {
		if ticker != nil {
			// Block until the next tick OR cancellation, whichever is first.
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
			}
		}

		snap, err := c.Collect(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil // cancelled while waiting: a normal way to stop
			}
			return err
		}
		if hook != nil {
			hook(&snap)
		}
		if opts.clear {
			fmt.Fprint(out, clearScreen)
		}
		if err := r.Render(out, snap); err != nil {
			return err
		}

		if ticker == nil {
			ticker = time.NewTicker(opts.interval)
		}
	}
	return nil
}
