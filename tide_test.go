package main

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func loadConfig(t *testing.T, text string) (Tide, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = write
	tide, err := LoadTide(path)
	os.Stderr = stderr
	write.Close()
	if err != nil {
		t.Fatal(err)
	}
	warnings, _ := io.ReadAll(read)
	return tide, string(warnings)
}

func TestEmptySettingsKeepDefaults(t *testing.T) {
	tide, warnings := loadConfig(t, "homepage =\ndefault_search =\nsave_history =\nhttps_only =\nadblock =\ncookies =\n")
	if warnings != "" || !reflect.DeepEqual(tide, DefaultTide()) {
		t.Errorf("warnings %q, settings %+v", warnings, tide)
	}
}
