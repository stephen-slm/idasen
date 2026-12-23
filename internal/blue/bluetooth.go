package blue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tinygo.org/x/bluetooth"
)

// ConnectToDevice opens a Bluetooth connection to a known device address.
func ConnectToDevice(address bluetooth.Address) (*bluetooth.Device, error) {
	adapter := bluetooth.DefaultAdapter
	if err := adapter.Enable(); err != nil {
		return nil, err
	}

	device, err := adapter.Connect(address, bluetooth.ConnectionParams{
		ConnectionTimeout: bluetooth.NewDuration(time.Second),
	})
	if err != nil {
		return nil, err
	}
	if device.Address == (bluetooth.Address{}) {
		return nil, fmt.Errorf("connect to Bluetooth device %s: no device returned", address.String())
	}
	return &device, nil
}

// ScanDevice is the address and local name advertised by a Bluetooth device.
type ScanDevice struct {
	Address   string
	LocalName string
}

// Scan writes advertisements as JSON for the CLI's internal scanner process.
func Scan(output io.Writer) error {
	adapter := bluetooth.DefaultAdapter
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("enable Bluetooth: %w", err)
	}

	encoder := json.NewEncoder(output)
	done := make(chan error, 1)
	report := func(err error) {
		select {
		case done <- err:
		default:
		}
	}
	go func() {
		var mu sync.Mutex
		var writeFailed bool
		report(adapter.Scan(func(_ *bluetooth.Adapter, result bluetooth.ScanResult) {
			mu.Lock()
			defer mu.Unlock()
			if writeFailed {
				return
			}
			if err := encoder.Encode(ScanDevice{Address: result.Address.String(), LocalName: result.LocalName()}); err != nil {
				writeFailed = true
				report(fmt.Errorf("write Bluetooth advertisement: %w", err))
			}
		}))
	}()
	return <-done
}

// WatchDevices streams advertisements until ctx is canceled or the scan fails.
// It does not close devices.
func WatchDevices(ctx context.Context, devices chan<- ScanDevice) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate Bluetooth scanner: %w", err)
	}
	return watchDevices(ctx, devices, executable, "__scan")
}

func watchDevices(ctx context.Context, devices chan<- ScanDevice, executable string, args ...string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Scan and StopScan don't synchronize startup and shutdown across
	// platforms, and stopping from the callback requires an advertisement.
	// Keep the native scan in a process that can always be killed and reaped.
	cmd := exec.CommandContext(ctx, executable, args...)
	var killed atomic.Bool
	cmd.Cancel = func() error {
		err := cmd.Process.Kill()
		if err == nil {
			killed.Store(true)
		}
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open Bluetooth scan stream: %w", err)
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, ctx.Err()) {
			return nil
		}
		return fmt.Errorf("start Bluetooth scanner: %w", err)
	}

	readErr := receiveDevices(ctx, stdout, devices)
	if readErr != nil {
		cancel()
	}
	if err := cmd.Wait(); err != nil && !killed.Load() && !errors.Is(err, ctx.Err()) {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			err = fmt.Errorf("%s (%w)", detail, err)
		}
		return errors.Join(readErr, fmt.Errorf("scan for Bluetooth devices: %w", err))
	}
	if readErr == nil && ctx.Err() == nil {
		return errors.New("scan for Bluetooth devices ended unexpectedly")
	}
	return readErr
}

func receiveDevices(ctx context.Context, input io.Reader, devices chan<- ScanDevice) error {
	decoder := json.NewDecoder(input)
	for {
		var device ScanDevice
		if err := decoder.Decode(&device); err != nil {
			if errors.Is(err, io.EOF) || (ctx.Err() != nil && errors.Is(err, io.ErrUnexpectedEOF)) {
				return nil
			}
			return fmt.Errorf("read Bluetooth advertisement: %w", err)
		}
		select {
		case devices <- device:
		case <-ctx.Done():
			return nil
		}
	}
}
