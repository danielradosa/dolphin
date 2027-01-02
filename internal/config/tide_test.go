package config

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

func TestByteOrderMarkIsSkipped(t *testing.T) {
	tide, warnings := loadConfig(t, "\ufeffhomepage = https://example.com\n")
	if warnings != "" || tide.Homepage != "https://example.com" {
		t.Errorf("warnings %q, homepage %q", warnings, tide.Homepage)
	}

	path := filepath.Join(t.TempDir(), "bookmarks")
	if err := os.WriteFile(path, []byte("\ufeffgh https://github.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if buoys, err := LoadBuoys(path); err != nil || buoys["gh"] != "https://github.com" {
		t.Errorf("bookmarks %v, error %v", buoys, err)
	}
}

func TestEmptySettingsKeepDefaults(t *testing.T) {
	tide, warnings := loadConfig(t, "homepage =\ndefault_search =\nsave_history =\nhttps_only =\nadblock =\ncookies =\n")
	if warnings != "" || !reflect.DeepEqual(tide, DefaultTide()) {
		t.Errorf("warnings %q, settings %+v", warnings, tide)
	}
}
