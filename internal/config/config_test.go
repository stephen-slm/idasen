package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsAreIndependent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.yml")
	first, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	first.ConnectionAddress = "discarded"
	first.SitHeight = 0.80

	second, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if second.ConnectionAddress != "" || second.SitHeight != 0.74 || second.StandHeight != 1.12 {
		t.Fatalf("load reused modified defaults: %+v", second)
	}
}

func TestLoadCommentOnlyConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.yml")
	if err := os.WriteFile(path, []byte("# No presets yet.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.SitHeight != 0.74 || c.StandHeight != 1.12 {
		t.Fatalf("empty document lost defaults: %+v", c)
	}
}

func TestLoadPartialConfigAndSaveSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.yml")
	if err := os.WriteFile(path, []byte("sit_height: 0.81\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.SitHeight != 0.81 || c.StandHeight != 1.12 {
		t.Fatalf("partial config lost a preset: %+v", c)
	}

	c.ConnectionAddress = "AA:BB:CC:DD:EE:FF"
	c.LocalName = "Office desk"
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if *got != *c {
		t.Fatalf("configuration after saving = %+v, want %+v", got, c)
	}
}

func TestSaveCleansUpAfterFailedReplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "not-a-file")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (&Configuration{}).Save(path); err == nil {
		t.Fatal("replacing a directory unexpectedly succeeded")
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name() != "not-a-file" || !files[0].IsDir() {
		t.Fatalf("failed save changed the directory contents: %v", files)
	}
}
