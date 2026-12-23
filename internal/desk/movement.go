package desk

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	targetTolerance     = 0.005 // meters
	correctionTolerance = 0.010 // meters
	moveInterval        = 50 * time.Millisecond
	settleTime          = 100 * time.Millisecond
	stallTimeout        = 2 * time.Second
	moveTimeout         = time.Minute
)

var (
	errSafetyReversal = errors.New("desk reversed direction for safety; check for an obstruction")
	errHeightStalled  = errors.New("desk height stopped changing; check that the desk is clear and connected")
	errMoveTimeout    = errors.New("desk movement timed out before reaching the target")
)

// ValidateTarget checks that a target height in meters can be reached.
func ValidateTarget(target float64) error {
	switch {
	case math.IsNaN(target), math.IsInf(target, 0):
		return fmt.Errorf("target height must be finite: %v", target)
	case target > MaxHeight:
		return fmt.Errorf("provided target (%.2f) exceeds maximum height (%.2f)", target, MaxHeight)
	case target < MinHeight:
		return fmt.Errorf("provided target (%.2f) is below minimum height (%.2f)", target, MinHeight)
	default:
		return nil
	}
}

// MoveToTarget moves the desk to a height in meters, stopping on cancellation,
// failure, or arrival at the target.
func (d *Desk) MoveToTarget(ctx context.Context, target float64) (err error) {
	if err := ValidateTarget(target); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	height, err := d.GetHeight()
	if err != nil {
		return errors.Join(ctx.Err(), err)
	}

	progress := movementProgress{target: target, movingUp: target > height, height: height}
	if err := d.watchHeight(ctx, progress.update); err != nil {
		return err
	}
	defer d.finishWatchingHeight(&err)

	log.Infof("moving desk from %.2f to %.2f", height, target)
	moveErr := d.move(ctx, &progress, time.Now())
	// Always try both stop writes, even if the move failed or the context ended.
	if stopErr := d.stop(); stopErr != nil {
		return errors.Join(moveErr, ctx.Err(), stopErr)
	}
	if moveErr != nil {
		return moveErr
	}

	timer := time.NewTimer(settleTime)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		if err := ctx.Err(); err != nil {
			return err
		}
		height, _, _ = progress.snapshot()
		log.Infof("reached target of %.3f, actual: %.3f", target, height)
		return nil
	}
}

func (d *Desk) move(ctx context.Context, progress *movementProgress, startedAt time.Time) error {
	// Each move command lasts up to a second. Refresh it often enough to
	// stop or make a short correction rather than waiting for the pulse to end.
	ticker := time.NewTicker(moveInterval)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		height, changedAt, reversed := progress.snapshot()
		if reversed {
			return errSafetyReversal
		}
		difference := progress.target - height
		distance := math.Abs(difference)
		if distance <= targetTolerance {
			return nil
		}

		now := time.Now()
		if now.Sub(startedAt) >= moveTimeout {
			return errMoveTimeout
		}
		if changedAt.Before(startedAt) {
			changedAt = startedAt
		}
		if now.Sub(changedAt) >= stallTimeout {
			return errHeightStalled
		}

		if distance < correctionTolerance {
			if err := d.stop(); err != nil {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		command := byte(0x47)
		if difference < 0 {
			command = 0x46
		}
		if err := writeCommand(d.command, [2]byte{command, 0x00}, "move desk"); err != nil {
			return errors.Join(ctx.Err(), err)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (d *Desk) stop() error {
	commandErr := writeCommand(d.command, [2]byte{0xFF, 0x00}, "stop desk")
	referenceErr := writeCommand(d.referenceInput, [2]byte{0x01, 0x80}, "stop desk reference input")
	return errors.Join(commandErr, referenceErr)
}

func writeCommand(characteristic commandCharacteristic, data [2]byte, action string) error {
	if _, err := characteristic.WriteWithoutResponse(data[:]); err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	return nil
}

type movementProgress struct {
	target   float64
	movingUp bool

	mu        sync.Mutex
	height    float64
	changedAt time.Time
	reversed  bool
}

func (p *movementProgress) update(height float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if height == p.height {
		return
	}
	if (height > p.height) != p.movingUp && math.Abs(p.target-height) > correctionTolerance {
		// Keep the reversal even if subsequent notifications move forward
		// again before the control loop checks for progress.
		p.reversed = true
	}
	p.height = height
	p.changedAt = time.Now()
}

func (p *movementProgress) snapshot() (height float64, changedAt time.Time, reversed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.height, p.changedAt, p.reversed
}
