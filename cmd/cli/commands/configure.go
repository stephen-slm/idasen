package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"idasen-desk/internal/blue"
	"idasen-desk/internal/config"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func Configure(ctx context.Context, path string) error {
	configuration, err := config.Load(path)
	if err != nil {
		return err
	}

	device, err := pickDevice(ctx, configuration)
	if device == nil {
		return err
	}

	configuration.ConnectionAddress = device.Address
	configuration.LocalName = device.LocalName
	if saveErr := configuration.Save(path); saveErr != nil {
		return errors.Join(err, fmt.Errorf("save selected Bluetooth device: %w", saveErr))
	}
	return err
}

func pickDevice(ctx context.Context, configuration *config.Configuration) (_ *blue.ScanDevice, err error) {
	screen, err := tcell.NewScreen()
	if err != nil {
		return nil, fmt.Errorf("create device picker screen: %w", err)
	}
	if err := screen.Init(); err != nil {
		return nil, fmt.Errorf("initialize device picker screen: %w", err)
	}

	scanContext, cancel := context.WithCancel(ctx)
	devices := make(chan blue.ScanDevice)
	scanDone := make(chan struct{})
	var scanErr error
	go func() {
		defer close(scanDone)
		scanErr = blue.WatchDevices(scanContext, devices)
	}()
	defer func() {
		cancel()
		screen.Fini()
		<-scanDone
		if scanErr != nil {
			err = errors.Join(err, scanErr)
		}
	}()

	return runDevicePicker(ctx, screen, configuration, devices, scanDone)
}

func runDevicePicker(ctx context.Context, screen tcell.Screen, configuration *config.Configuration, devices <-chan blue.ScanDevice, scanDone <-chan struct{}) (*blue.ScanDevice, error) {
	current := configuration.ConnectionAddress
	if configuration.LocalName != "" {
		current += " (" + configuration.LocalName + ")"
	}
	label := func(text string) *tview.TextView {
		view := tview.NewTextView().SetTextAlign(tview.AlignCenter).SetText(text)
		view.SetBackgroundColor(tcell.ColorDefault)
		return view
	}
	list := tview.NewList().ShowSecondaryText(false).SetUseStyleTags(false, false)
	list.SetBackgroundColor(tcell.ColorDefault)
	grid := tview.NewGrid().
		SetRows(3, 0, 1).
		SetColumns(0).
		SetBorders(true).
		AddItem(label("current: "+current), 0, 0, 1, 1, 0, 0, false).
		AddItem(list, 1, 0, 1, 1, 0, 0, true).
		AddItem(label("↑/↓ navigate   Enter select   Esc/q quit"), 2, 0, 1, 1, 0, 0, false)
	grid.SetBackgroundColor(tcell.ColorDefault)

	events := make(chan tcell.Event)
	stopEvents := make(chan struct{})
	go screen.ChannelEvents(events, stopEvents)
	defer func() {
		close(stopEvents)
		for range events {
		}
	}()

	screen.HideCursor()
	draw := func() {
		width, height := screen.Size()
		grid.SetRect(0, 0, width, height)
		screen.Clear()
		grid.Draw(screen)
		screen.Show()
	}
	draw()

	var found []blue.ScanDevice
	rows := make(map[string]int)
	selected := -1
	list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		selected = index
	})
	handleKey := list.InputHandler()

	// One loop owns all widgets, keyboard input, and scan-driven redraws.
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-scanDone:
			return nil, nil
		case device := <-devices:
			row, exists := rows[device.Address]
			if exists && (device.LocalName == "" || found[row].LocalName == device.LocalName) {
				continue
			}
			text := device.Address
			if name := strings.TrimSpace(device.LocalName); name != "" {
				text += ": " + name
			}
			if exists {
				found[row] = device
				list.SetItemText(row, text, "")
			} else {
				rows[device.Address] = len(found)
				found = append(found, device)
				list.AddItem(text, "", 0, nil)
			}
		case event, ok := <-events:
			if !ok {
				return nil, errors.New("device picker terminal closed")
			}
			switch event := event.(type) {
			case *tcell.EventKey:
				if event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC ||
					(event.Key() == tcell.KeyRune && event.Rune() == 'q') {
					return nil, nil
				}
				handleKey(event, nil)
				if selected >= 0 {
					return &found[selected], nil
				}
			case *tcell.EventResize:
			case *tcell.EventError:
				return nil, event
			default:
				continue
			}
		}
		draw()
	}
}
