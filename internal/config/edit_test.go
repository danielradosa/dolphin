package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceSettingKeepsTheRest(t *testing.T) {
	for _, c := range []struct{ name, value, before, after string }{
		{"homepage", "https://a.com", "# my file\r\nhomepage = \r\n\r\n# end\r\n", "# my file\r\nhomepage = https://a.com\r\n\r\n# end\r\n"},
		{"homepage", "", "HomePage=https://a.com\n", "homepage =\n"},
		{"cookies", "none", "# cookies = session\nadblock = yes", "# cookies = session\nadblock = yes\ncookies = none\n"},
		{"adblock", "no", "adblock = yes\n# x\nadblock = yes\n", "# x\nadblock = no\n"},
		{"adblock", "no", "", "adblock = no\n"},
		{"allow_ads", "a.com\nc.com", "allow_ads a.com\n# why\nallow_ads  b.com\nbind x none\n", "allow_ads a.com\n# why\nallow_ads c.com\nbind x none\n"},
		{"allow_ads", "", "allow_ads a.com\nhomepage =\n", "homepage =\n"},
		{"bind", "J next_tab", "homepage =\n", "homepage =\nbind J next_tab\n"},
	} {
		lines, err := settingLines(c.name, c.value)
		if err != nil {
			t.Errorf("%s %q: %v", c.name, c.value, err)
			continue
		}
		if got := replaceSetting(c.before, c.name, lines); got != c.after {
			t.Errorf("%s %q:\n got %q\nwant %q", c.name, c.value, got, c.after)
		}
	}
}

func TestBadSettingsAreNotSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	for _, c := range [][2]string{
		{"nope", "1"}, {"", ""}, {"bind", "J fly"}, {"bind", "JJ back"}, {"allow_ads", "not a site"}, {"allow_ads", "nodot"},
		{"cookies", "some"}, {"default_search", "google"}, {"search", "w"}, {"search", "w wiki"}, {"blocklist", "list.txt"}, {"zoom", "a.com"}, {"zoom", "a.com big"}, {"zoom", "a.com 9000"},
	} {
		if SaveSetting(path, c[0], c[1]) == nil {
			t.Errorf("%s %q was accepted", c[0], c[1])
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a refused setting wrote the file")
	}
}

func TestOneSettingCannotAddAnother(t *testing.T) {
	lines, err := settingLines("homepage", "https://a.com\nadblock = no")
	if err != nil || len(lines) != 1 || strings.Contains(lines[0], "\n") {
		t.Errorf("lines %q, error %v", lines, err)
	}
}
