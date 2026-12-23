package blue

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWatchDevicesCancelsWithoutReceiver(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	devices := make(chan ScanDevice)
	done := make(chan error, 1)
	go func() {
		done <- watchDevices(ctx, devices, os.Args[0], "-test.run=^TestScanWorker$", "--", "stream")
	}()

	select {
	case device := <-devices:
		if device.Address != "desk-a" || device.LocalName != "IDÅSEN" {
			t.Fatalf("unexpected device: %+v", device)
		}
	case err := <-done:
		t.Fatalf("scanner exited before delivering an advertisement: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for an advertisement")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("cancel scan: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("scanner did not exit without a receiver")
	}
}

func TestWatchDevicesReturnsWorkerFailures(t *testing.T) {
	t.Run("process failure", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		err := watchDevices(ctx, nil, os.Args[0], "-test.run=^TestScanWorker$", "--", "failure")
		if err == nil || !strings.Contains(err.Error(), "Bluetooth adapter powered off") {
			t.Fatalf("expected worker diagnostic, got %v", err)
		}
	})
	t.Run("malformed stream", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		err := watchDevices(ctx, nil, os.Args[0], "-test.run=^TestScanWorker$", "--", "malformed")
		var syntaxError *json.SyntaxError
		if !errors.As(err, &syntaxError) {
			t.Fatalf("expected malformed advertisement error, got %v", err)
		}
	})
}

// TestScanWorker stands in for the scanner process without calling the adapter.
func TestScanWorker(t *testing.T) {
	switch flag.Arg(0) {
	case "stream":
		_, _ = fmt.Fprintln(os.Stdout, `{"Address":"desk-a","LocalName":"IDÅSEN"}`)
		_, _ = fmt.Fprintln(os.Stdout, `{"Address":"desk-b","LocalName":"Desk B"}`)
	case "failure":
		_, _ = fmt.Fprintln(os.Stderr, "Bluetooth adapter powered off")
		os.Exit(1)
	case "malformed":
		_, _ = fmt.Fprintln(os.Stdout, `not JSON`)
	default:
		return
	}
	// Stay alive so the caller must stop the process rather than wait for EOF.
	time.Sleep(time.Minute)
	os.Exit(1)
}
