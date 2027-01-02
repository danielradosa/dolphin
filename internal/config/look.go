package config

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	NormalSize    = 12
	minSize       = 9
	maxSize       = 24
	maxFontLength = 60
)

var (
	ColorNames = []string{"bar", "page", "text", "quiet", "error"}
	themes     = []string{"system", "light", "dark"}
)

type Shade struct{ Light, Dark string }

type Look struct {
	Theme  string
	Font   string
	Size   int
	Colors map[string]Shade
}

func DefaultLook() Look {
	return Look{
		Theme: "system",
		Size:  NormalSize,
		Colors: map[string]Shade{
			"bar":   {"#ececec", "#262626"},
			"page":  {"#ffffff", "#1c1c1c"},
			"text":  {"#1f1f1f", "#ebebeb"},
			"quiet": {"#5a5a5a", "#a8a8a8"},
			"error": {"#a3201a", "#ff9c94"},
		},
	}
}

func (l Look) Equal(other Look) bool {
	return l.Theme == other.Theme && l.Font == other.Font && l.Size == other.Size && maps.Equal(l.Colors, other.Colors)
}

func (l Look) OwnColors() []string {
	var lines []string
	defaults := DefaultLook().Colors
	for _, name := range ColorNames {
		if shade := l.Colors[name]; shade != defaults[name] {
			lines = append(lines, name+" "+shade.Light+" "+shade.Dark)
		}
	}
	return lines
}

func (l *Look) read(name, value string) error {
	switch {
	case value == "":
		return nil
	case name == "theme":
		return l.readTheme(value)
	case name == "font":
		return l.readFont(value)
	}
	return l.readSize(value)
}

func (l *Look) readTheme(value string) error {
	value = strings.ToLower(value)
	if !slices.Contains(themes, value) {
		return fmt.Errorf("theme must be one of: %s", strings.Join(themes, ", "))
	}
	l.Theme = value
	return nil
}

func (l *Look) readFont(value string) error {
	isOther := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" -_.", r)
	}
	if len(value) > maxFontLength || strings.ContainsFunc(value, isOther) {
		return fmt.Errorf("%q is not the name of a font", value)
	}
	l.Font = value
	return nil
}

func (l *Look) readSize(value string) error {
	size, err := strconv.Atoi(value)
	if err != nil || size < minSize || size > maxSize {
		return fmt.Errorf("font_size needs a number from %d to %d, not %q", minSize, maxSize, value)
	}
	l.Size = size
	return nil
}

func (l *Look) readColor(fields []string) error {
	if len(fields) < 2 || len(fields) > 3 {
		return fmt.Errorf("expected 'color <name> <light> <dark>'")
	}
	name := strings.ToLower(fields[0])
	if !slices.Contains(ColorNames, name) {
		return fmt.Errorf("unknown color %q, use one of: %s", fields[0], strings.Join(ColorNames, ", "))
	}
	light, err := parseColor(fields[1])
	if err != nil {
		return err
	}
	dark, err := parseColor(fields[len(fields)-1])
	if err != nil {
		return err
	}
	l.Colors[name] = Shade{Light: light, Dark: dark}
	return nil
}

func parseColor(text string) (string, error) {
	hex := strings.ToLower(strings.TrimPrefix(text, "#"))
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if _, err := strconv.ParseUint(hex, 16, 32); err != nil || len(hex) != 6 {
		return "", fmt.Errorf("%q is not a color like #1f1f1f", text)
	}
	return "#" + hex, nil
}
