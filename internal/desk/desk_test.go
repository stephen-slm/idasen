package desk

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNewDeskRequiresConfiguration(t *testing.T) {
	if d, err := NewDesk("", " \t\n"); d != nil || err == nil || !strings.Contains(err.Error(), "configure") {
		t.Fatalf("NewDesk without an address = (%v, %v), want a configuration error", d, err)
	}
}

func TestValidateTarget(t *testing.T) {
	for _, target := range []float64{MinHeight, 0.91, MaxHeight} {
		if err := ValidateTarget(target); err != nil {
			t.Errorf("valid target %v: %v", target, err)
		}
	}
	for _, target := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Nextafter(MinHeight, 0), math.Nextafter(MaxHeight, 2)} {
		if err := ValidateTarget(target); err == nil {
			t.Errorf("invalid target %v accepted", target)
		}
		// No height characteristic is available: invalid inputs must fail
		// before attempting to read height or issue any commands.
		if err := (&Desk{}).MoveToTarget(t.Context(), target); err == nil {
			t.Errorf("MoveToTarget accepted invalid target %v", target)
		}
	}
}

func TestGetHeightPayload(t *testing.T) {
	for _, payload := range [][]byte{nil, {0x34}} {
		d := &Desk{height: &testHeight{payload: payload}}
		if _, err := d.GetHeight(); err == nil {
			t.Errorf("GetHeight accepted a %d-byte payload", len(payload))
		}
	}
	d := &Desk{height: &testHeight{payload: []byte{0xE8, 0x03, 0xA0, 0x05}}}
	if got, err := d.GetHeight(); err != nil || math.Abs(got-0.72) > 1e-9 {
		t.Fatalf("GetHeight = (%v, %v), want 0.72 m", got, err)
	}
}

func TestWatchHeightSkipsShortNotifications(t *testing.T) {
	d := &Desk{height: &testHeight{onSubscribe: func(notify func([]byte)) {
		notify(nil)
		notify([]byte{0x34})
		notify([]byte{0xE8, 0x03})
	}}}
	var heights []float64
	if err := d.watchHeight(t.Context(), func(h float64) { heights = append(heights, h) }); err != nil {
		t.Fatal(err)
	}
	if len(heights) != 1 || math.Abs(heights[0]-0.72) > 1e-9 {
		t.Fatalf("notification heights = %v, want only 0.72 m", heights)
	}
}

func TestMonitorCancellationReportsUnsubscribeFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	disableErr := errors.New("notification link lost")
	d := &Desk{height: &testHeight{
		onSubscribe:   func(func([]byte)) { cancel() },
		onUnsubscribe: func() error { return disableErr },
	}}
	if err := d.Monitor(ctx); !errors.Is(err, context.Canceled) || !errors.Is(err, disableErr) {
		t.Fatalf("Monitor error = %v, want cancellation and unsubscribe failure", err)
	}
}

func TestMoveStopsOnCancellationFailureAndSafetyReversal(t *testing.T) {
	linkErr := errors.New("motion command link lost")
	stopErr := errors.New("stop command link lost")
	tests := []struct {
		name     string
		target   float64
		moveCode byte
		onMove   func(context.CancelFunc, func([]byte)) error
		stopErr  error
		wantErr  error
	}{
		{"cancellation", 1.0, 0x47, func(cancel context.CancelFunc, _ func([]byte)) error {
			cancel()
			return nil
		}, nil, context.Canceled},
		{"failed move and stop", 0.8, 0x46, func(context.CancelFunc, func([]byte)) error {
			return linkErr
		}, stopErr, linkErr},
		{"safety reversal", 1.0, 0x47, func(_ context.CancelFunc, notify func([]byte)) error {
			notify([]byte{0x8C, 0x0A}) // 0.89 m, opposite the requested direction
			notify([]byte{0x54, 0x0B}) // 0.91 m, before the next control tick
			return nil
		}, nil, errSafetyReversal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			height := &testHeight{payload: []byte{0xF0, 0x0A}} // 0.90 m
			type transmission struct {
				reference bool
				payload   [2]byte
			}
			var writes []transmission
			d := &Desk{
				height: height,
				command: commandFunc(func(data []byte) (int, error) {
					writes = append(writes, transmission{payload: [2]byte(data)})
					if len(writes) == 1 {
						return len(data), tt.onMove(cancel, height.notify)
					}
					if data[0] != 0xFF {
						t.Fatalf("desk kept moving: wrote %x after the first motion command", data)
					}
					return len(data), tt.stopErr
				}),
				referenceInput: commandFunc(func(data []byte) (int, error) {
					writes = append(writes, transmission{reference: true, payload: [2]byte(data)})
					return len(data), nil
				}),
			}

			err := d.MoveToTarget(ctx, tt.target)
			if !errors.Is(err, tt.wantErr) || (tt.stopErr != nil && !errors.Is(err, tt.stopErr)) {
				t.Fatalf("MoveToTarget error = %v, want %v and %v", err, tt.wantErr, tt.stopErr)
			}
			want := []transmission{
				{payload: [2]byte{tt.moveCode, 0x00}},
				{payload: [2]byte{0xFF, 0x00}},
				{reference: true, payload: [2]byte{0x01, 0x80}},
			}
			if !slices.Equal(writes, want) {
				t.Fatalf("command writes = %v, want %v", writes, want)
			}
			if height.notify != nil {
				t.Fatal("height notifications remain active after movement stopped")
			}
		})
	}
}

func TestMoveStopsRefreshingAfterStallOrTimeout(t *testing.T) {
	d := &Desk{command: commandFunc(func(data []byte) (int, error) {
		t.Fatalf("sent a movement command despite the movement limit: %x", data)
		return 0, nil
	})}
	progress := movementProgress{target: 1.0, movingUp: true, height: 0.9}
	progress.update(0.9) // An unchanged notification does not reset the stall timer.
	if err := d.move(t.Context(), &progress, time.Now().Add(-stallTimeout)); !errors.Is(err, errHeightStalled) {
		t.Fatalf("move after a stall = %v, want %v", err, errHeightStalled)
	}
	progress.update(0.91)
	if err := d.move(t.Context(), &progress, time.Now().Add(-moveTimeout)); !errors.Is(err, errMoveTimeout) {
		t.Fatalf("move after the overall limit = %v, want %v", err, errMoveTimeout)
	}
}

type testHeight struct {
	payload       []byte
	notify        func([]byte)
	onSubscribe   func(func([]byte))
	onUnsubscribe func() error
}

func (h *testHeight) Read(dst []byte) (int, error) {
	return copy(dst, h.payload), nil
}

func (h *testHeight) EnableNotifications(notify func([]byte)) error {
	h.notify = notify
	if notify != nil && h.onSubscribe != nil {
		h.onSubscribe(notify)
	}
	if notify == nil && h.onUnsubscribe != nil {
		return h.onUnsubscribe()
	}
	return nil
}

type commandFunc func([]byte) (int, error)

func (f commandFunc) WriteWithoutResponse(data []byte) (int, error) { return f(data) }
