package commands

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"

	log "github.com/sirupsen/logrus"
	"github.com/urfave/cli/v3"

	"idasen-desk/internal/blue"
	"idasen-desk/internal/config"
	"idasen-desk/internal/desk"
)

const (
	sitHeightFlag   = "sit-height"
	standHeightFlag = "stand-height"
)

// NewApp builds the desk command line.
func NewApp() *cli.Command {
	return &cli.Command{
		Name:  "desk",
		Usage: "Control an IKEA IDÅSEN desk over Bluetooth",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "config", Aliases: []string{"c"}, Usage: "Configuration file path", Value: "./.desk.yml"},
			&cli.BoolFlag{
				Name:    "verbose",
				Aliases: []string{"v"},
				Usage:   "Enable debug logging",
				Sources: cli.EnvVars("VERBOSE"),
				Action: func(_ context.Context, _ *cli.Command, verbose bool) error {
					if verbose {
						log.SetLevel(log.DebugLevel)
					} else {
						log.SetLevel(log.InfoLevel)
					}
					return nil
				},
			},
		},
		Commands: []*cli.Command{
			{
				Name:  "configure",
				Usage: "Scan for and select the desk to connect to",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return Configure(ctx, cmd.String("config"))
				},
			},
			{
				Name:   "stand",
				Usage:  "Move to the standing preset",
				Flags:  []cli.Flag{heightFlag(standHeightFlag)},
				Action: movePreset(standHeightFlag, func(c *config.Configuration) float64 { return c.StandHeight }),
			},
			{
				Name:   "sit",
				Usage:  "Move to the sitting preset",
				Flags:  []cli.Flag{heightFlag(sitHeightFlag)},
				Action: movePreset(sitHeightFlag, func(c *config.Configuration) float64 { return c.SitHeight }),
			},
			{
				Name:      "position",
				Usage:     "Move to a height in metres",
				ArgsUsage: "<height>",
				Action:    position,
			},
			{
				Name:   "toggle",
				Usage:  "Move to whichever preset is farther from the current height",
				Flags:  []cli.Flag{heightFlag(sitHeightFlag), heightFlag(standHeightFlag)},
				Action: toggle,
			},
			{Name: "monitor", Usage: "Log height changes until interrupted", Action: monitor},
			{Name: "height", Usage: "Read the current height in metres", Action: height},
			{
				Name:   "__scan",
				Hidden: true,
				Action: func(_ context.Context, _ *cli.Command) error {
					return blue.Scan(os.Stdout)
				},
			},
		},
	}
}

func heightFlag(name string) cli.Flag {
	return &cli.Float64Flag{
		Name:        name,
		Usage:       "Override the preset height in metres",
		DefaultText: "configured height",
		Validator:   desk.ValidateTarget,
	}
}

func movePreset(flag string, preset func(*config.Configuration) float64) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		c, err := config.Load(cmd.String("config"))
		if err != nil {
			return err
		}
		return move(ctx, c, presetHeight(cmd, flag, preset(c)))
	}
}

func presetHeight(cmd *cli.Command, flag string, fallback float64) float64 {
	if cmd.IsSet(flag) {
		return cmd.Float64(flag)
	}
	return fallback
}

func position(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errors.New("position requires exactly one height in metres")
	}
	target, err := strconv.ParseFloat(cmd.Args().First(), 64)
	if err != nil {
		return fmt.Errorf("invalid position: %w", err)
	}
	c, err := config.Load(cmd.String("config"))
	if err != nil {
		return err
	}
	return move(ctx, c, target)
}

func move(ctx context.Context, c *config.Configuration, target float64) error {
	if err := desk.ValidateTarget(target); err != nil {
		return err
	}
	return withDesk(c, func(d *desk.Desk) error { return d.MoveToTarget(ctx, target) })
}

func toggle(ctx context.Context, cmd *cli.Command) error {
	c, err := config.Load(cmd.String("config"))
	if err != nil {
		return err
	}
	sit := presetHeight(cmd, sitHeightFlag, c.SitHeight)
	stand := presetHeight(cmd, standHeightFlag, c.StandHeight)
	if err := desk.ValidateTarget(sit); err != nil {
		return fmt.Errorf("sitting preset: %w", err)
	}
	if err := desk.ValidateTarget(stand); err != nil {
		return fmt.Errorf("standing preset: %w", err)
	}

	return withDesk(c, func(d *desk.Desk) error {
		current, err := d.GetHeight()
		if err != nil {
			return err
		}
		target := stand
		if math.Abs(sit-current) > math.Abs(stand-current) {
			target = sit
		}
		return d.MoveToTarget(ctx, target)
	})
}

func monitor(ctx context.Context, cmd *cli.Command) error {
	c, err := config.Load(cmd.String("config"))
	if err != nil {
		return err
	}
	return withDesk(c, func(d *desk.Desk) error { return d.Monitor(ctx) })
}

func height(_ context.Context, cmd *cli.Command) error {
	c, err := config.Load(cmd.String("config"))
	if err != nil {
		return err
	}
	return withDesk(c, func(d *desk.Desk) error {
		current, err := d.GetHeight()
		if err != nil {
			return err
		}
		log.Infof("height: %.2f", current)
		return nil
	})
}

func withDesk(c *config.Configuration, run func(*desk.Desk) error) (err error) {
	d, err := desk.NewDesk(c.LocalName, c.ConnectionAddress)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := d.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("disconnect from desk: %w", closeErr))
		}
	}()
	log.WithField("desk", d.Name()).Debug("connected to desk")
	return run(d)
}
