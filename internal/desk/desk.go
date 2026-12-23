package desk

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	log "github.com/sirupsen/logrus"
	"tinygo.org/x/bluetooth"

	"idasen-desk/internal/blue"
)

var (
	heightUUID         = deskUUID(0x21)
	commandUUID        = deskUUID(0x02)
	referenceInputUUID = deskUUID(0x31)
)

// deskUUID constructs a characteristic UUID from the desk's UUID base.
func deskUUID(id byte) bluetooth.UUID {
	return bluetooth.NewUUID([16]byte{0x99, 0xfa, 0x00, id, 0x33, 0x8a, 0x10, 0x24, 0x8a, 0x49, 0x00, 0x9c, 0x02, 0x15, 0xf7, 0x8a})
}

const (
	MaxHeight = 1.27
	MinHeight = 0.62

	heightBytes = 2
)

type heightCharacteristic interface {
	Read([]byte) (int, error)
	EnableNotifications(func([]byte)) error
}

type commandCharacteristic interface {
	WriteWithoutResponse([]byte) (int, error)
}

type Desk struct {
	name           string
	device         *bluetooth.Device
	height         heightCharacteristic
	command        commandCharacteristic
	referenceInput commandCharacteristic
}

// NewDesk connects to the configured desk and discovers the characteristics
// needed to control it. The caller must close the desk when finished.
func NewDesk(name, address string) (*Desk, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, errors.New("no desk address configured; run the configure command to select your desk")
	}
	parsed, err := parseAddress(address)
	if err != nil {
		return nil, err
	}

	device, err := blue.ConnectToDevice(parsed)
	if err != nil {
		return nil, fmt.Errorf("connect to desk at %s: %w", parsed, err)
	}

	d := &Desk{name: name, device: device}
	if err := d.discoverCharacteristics(); err != nil {
		return nil, errors.Join(err, d.Close())
	}
	return d, nil
}

func (d *Desk) discoverCharacteristics() error {
	services, err := d.device.DiscoverServices(nil)
	if err != nil {
		return fmt.Errorf("discover desk services: %w", err)
	}
	for _, service := range services {
		characteristics, err := service.DiscoverCharacteristics(nil)
		if err != nil {
			return fmt.Errorf("discover characteristics for desk service %s: %w", service.UUID(), err)
		}
		for i := range characteristics {
			characteristic := &characteristics[i]
			switch characteristic.UUID() {
			case heightUUID:
				if d.height == nil {
					d.height = characteristic
				}
			case commandUUID:
				if d.command == nil {
					d.command = characteristic
				}
			case referenceInputUUID:
				if d.referenceInput == nil {
					d.referenceInput = characteristic
				}
			}
		}
		if d.height != nil && d.command != nil && d.referenceInput != nil {
			return nil
		}
	}

	switch {
	case d.height == nil:
		return fmt.Errorf("desk is missing required height characteristic %s", heightUUID)
	case d.command == nil:
		return fmt.Errorf("desk is missing required command characteristic %s", commandUUID)
	default:
		return fmt.Errorf("desk is missing required reference input characteristic %s", referenceInputUUID)
	}
}

// Close disconnects the desk from the Bluetooth adapter.
func (d *Desk) Close() error {
	if d.device == nil {
		return nil
	}
	device := d.device
	d.device = nil
	if err := device.Disconnect(); err != nil {
		return fmt.Errorf("disconnect desk: %w", err)
	}
	return nil
}

func (d *Desk) Name() string {
	if d.name == "" {
		return "Desk"
	}
	return d.name
}

// GetHeight reads the desk's current height in meters.
func (d *Desk) GetHeight() (float64, error) {
	var data [4]byte
	n, err := d.height.Read(data[:])
	if err != nil {
		return 0, fmt.Errorf("read desk height: %w", err)
	}
	height, ok := decodeHeight(data[:n])
	if !ok {
		return 0, fmt.Errorf("desk height payload is too short: got %d bytes, need at least %d", n, heightBytes)
	}
	return height, nil
}

// Monitor logs valid desk height notifications until the context ends.
func (d *Desk) Monitor(ctx context.Context) (err error) {
	if err := d.watchHeight(ctx, func(height float64) { log.Infof("%f", height) }); err != nil {
		return err
	}
	defer d.finishWatchingHeight(&err)

	<-ctx.Done()
	return ctx.Err()
}

func (d *Desk) watchHeight(ctx context.Context, onHeight func(float64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := d.height.EnableNotifications(func(data []byte) {
		if height, ok := decodeHeight(data); ok && ctx.Err() == nil {
			onHeight(height)
		}
	}); err != nil {
		// The backend may have registered local notification resources before
		// its enable operation failed.
		return errors.Join(ctx.Err(), fmt.Errorf("enable desk height notifications: %w", err), d.stopWatchingHeight())
	}
	return nil
}

func (d *Desk) stopWatchingHeight() error {
	if err := d.height.EnableNotifications(nil); err != nil {
		return fmt.Errorf("disable desk height notifications: %w", err)
	}
	return nil
}

func (d *Desk) finishWatchingHeight(err *error) {
	if stopErr := d.stopWatchingHeight(); stopErr != nil {
		*err = errors.Join(*err, stopErr)
	}
}

func decodeHeight(data []byte) (float64, bool) {
	if len(data) < heightBytes {
		return 0, false
	}
	return MinHeight + float64(binary.LittleEndian.Uint16(data))/10000, true
}
