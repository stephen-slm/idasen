package commands

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"idasen-desk/internal/desk"
)

func TestRejectsInvalidMovementInputs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.yml")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing position", []string{"position"}, "exactly one height"},
		{"extra positions", []string{"position", "0.80", "0.81"}, "exactly one height"},
		{"invalid position", []string{"position", "bad"}, "invalid position"},
		{"nonfinite position", []string{"position", "NaN"}, desk.ValidateTarget(math.NaN()).Error()},
		{"zero sitting override", []string{"sit", "--sit-height", "0"}, desk.ValidateTarget(0).Error()},
		{"out-of-range standing override", []string{"stand", "--stand-height", "2"}, desk.ValidateTarget(2).Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := runCLI(t, append([]string{"--config", path}, tt.args...)...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSittingOverrideReplacesInvalidPreset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.yml")
	if err := os.WriteFile(path, []byte("sit_height: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	without := runCLI(t, "sit", "--config", path)
	if want := desk.ValidateTarget(2).Error(); without == nil || !strings.Contains(without.Error(), want) {
		t.Fatalf("without override: %v, want %q", without, want)
	}

	_, unconfigured := desk.NewDesk("", "")
	with := runCLI(t, "sit", "--config", path, "--sit-height", "0.80")
	if unconfigured == nil || with == nil || with.Error() != unconfigured.Error() {
		t.Fatalf("with override: %v, want missing configuration error %v", with, unconfigured)
	}
}

func runCLI(t *testing.T, args ...string) error {
	t.Helper()
	app := NewApp()
	app.Writer = io.Discard
	app.ErrWriter = io.Discard
	return app.Run(t.Context(), append([]string{"desk"}, args...))
}
