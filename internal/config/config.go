package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	log "github.com/sirupsen/logrus"
	"go.yaml.in/yaml/v4"
)

const (
	defaultStandHeight = 1.12
	defaultSitHeight   = 0.74
)

type Configuration struct {
	//  ConnectionAddress changes per a device (Mac, Windows, Linux) but this is
	// the foundational device used to connect to the desk for triggering the
	// standing and sitting.
	ConnectionAddress string `json:"connection_address" yaml:"connection_address"`

	// LocalName defines the localised name for the connected device. Used for
	// displaying if and when the user uses the configuration window.
	LocalName string `json:"local_name" yaml:"local_name"`

	// StandHeight is the configured stand height for the desk.
	StandHeight float64 `json:"stand_height" yaml:"stand_height"`

	// SitHeight is the configured sit height for the desk.
	SitHeight float64 `json:"sit_height" yaml:"sit_height"`
}

// Load reads a configuration file, applying defaults to omitted settings.
func Load(path string) (*Configuration, error) {
	log.WithField("path", path).Debug("loading configuration")

	configuration := &Configuration{StandHeight: defaultStandHeight, SitHeight: defaultSitHeight}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return configuration, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read configuration: %w", err)
	}
	defer func() { _ = file.Close() }()

	loader, err := yaml.NewLoader(file)
	if err != nil {
		return nil, fmt.Errorf("open YAML loader: %w", err)
	}
	if err := loader.Load(configuration); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse configuration %q: %w", path, err)
	}
	return configuration, nil
}

// Save replaces the configuration file only after the new contents are written.
func (c *Configuration) Save(path string) error {
	log.WithField("path", path).Debug("saving configuration")

	data, err := yaml.Dump(c)
	if err != nil {
		return fmt.Errorf("encode configuration: %w", err)
	}

	file, err := os.CreateTemp(filepath.Dir(path), ".desk-*.yml")
	if err != nil {
		return fmt.Errorf("create temporary configuration: %w", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()

	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("write temporary configuration: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("replace configuration: %w", err)
	}
	return nil
}
