package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dolphin/internal/config"
)

func loadConfig(t *testing.T, text string) config.Tide {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	tide, err := config.LoadTide(path)
	if err != nil {
		t.Fatal(err)
	}
	return tide
}

func TestLetterKeysAreOffUntilAskedFor(t *testing.T) {
	for text, want := range map[string]bool{
		"":                                   false,
		"bind r reload\n":                    false,
		"letter_keys = yes\n":                true,
		"letter_keys = yes\nbind r reload\n": true,
	} {
		script := keyScript(loadConfig(t, text), "a => {}, m => {}, () => {}")
		if strings.Contains(script, `"keydown"`) != want {
			t.Errorf("%q: keys on = %v, want %v", text, !want, want)
		}
		if !strings.Contains(script, "about:blank") {
			t.Errorf("%q: the blank page has no colours", text)
		}
	}
}
