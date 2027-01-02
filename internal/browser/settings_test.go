package browser

import (
	"path/filepath"
	"reflect"
	"testing"

	"dolphin/internal/config"
)

func TestSettingsShowWhatIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	want := map[string]string{
		"homepage": "https://a.com", "default_search": "https://b.com/?q=", "search": "w https://w.org/?q=",
		"adblock": "no", "update_filters": "yes", "allow_ads": "a.com\nb.com", "blocklist": "https://l.com/1\nhttps://l.com/2", "https_only": "no",
		"allow_http": "h.com", "save_history": "yes", "cookies": "session", "letter_keys": "yes", "restore_tabs": "yes", "suggestions": "no", "bind": "J next_tab\nj none", "zoom": "a.com 150\nb.com 90",
		"theme": "dark", "font": "Helvetica Neue", "font_size": "14", "color": "bar #ffffff #000000\nerror #ff0000 #ff0000", "shortcut": "ctrl+j zoom_in\nctrl+tab none",
	}
	for name, value := range want {
		if err := config.SaveSetting(path, name, value); err != nil {
			t.Fatal(name, err)
		}
	}
	tide, err := config.LoadTide(path)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range settingsOf(tide) {
		got[s.Name] = s.Value
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
