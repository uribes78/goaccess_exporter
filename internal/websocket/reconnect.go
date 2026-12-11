package websocket

import (
	"context"
	"log/slog"
	"time"
)

// BackoffConfig tunes the exponential reconnect delay applied between failed
// WebSocket sessions. Max caps the growth; a zero Max disables the cap.
type BackoffConfig struct {
	Initial time.Duration
	Max     time.Duration
}

// Runner keeps a permanent connection to the GoAccess dashboard alive. It
// dials, streams frames to OnMessage, reports connection state via OnState,
// and reconnects with exponential backoff on failure. Run returns when ctx is
// cancelled.
type Runner struct {
	Client      *Client
	Backoff     BackoffConfig
	Logger      *slog.Logger
	OnMessage   func(context.Context, []byte)
	OnState     func(connected bool)
	OnConnect   func()
	OnError     func(error)
	OnReconnect func()
}

// Run blocks until ctx is done, cycling through connect → read → backoff.
func (r *Runner) Run(ctx context.Context) {
	initial := r.Backoff.Initial
	if initial <= 0 {
		initial = time.Second
	}
	delay := initial

	for ctx.Err() == nil {
		received, err := r.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil && r.OnError != nil {
			r.OnError(err)
		}
		if received {
			// A healthy session collapsed after doing real work; reset the
			// backoff so the next reconnect is fast.
			delay = initial
		}
		r.log().Warn("websocket session ended, will reconnect", "err", err, "in", delay)
		if r.OnReconnect != nil {
			r.OnReconnect()
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = nextDelay(delay, r.Backoff.Max)
	}
}

func (r *Runner) session(ctx context.Context) (bool, error) {
	conn, err := r.Client.Dial(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()

	r.setState(true)
	defer r.setState(false)
	if r.OnConnect != nil {
		r.OnConnect()
	}
	r.log().Info("websocket connected", "url", r.Client.URL)

	var received bool
	for {
		data, err := conn.Read(ctx)
		if err != nil {
			return received, err
		}
		received = true
		if r.OnMessage != nil {
			r.OnMessage(ctx, data)
		}
	}
}

func (r *Runner) setState(connected bool) {
	if r.OnState != nil {
		r.OnState(connected)
	}
}

func (r *Runner) log() *slog.Logger {
	if r.Logger != nil {
		return r.Logger
	}
	return slog.Default()
}

func nextDelay(current, max time.Duration) time.Duration {
	doubled := current * 2
	if max > 0 && doubled > max {
		return max
	}
	return doubled
}
