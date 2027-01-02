package browser

import (
	_ "embed"
	"encoding/json"
	"strings"

	"dolphin/internal/config"
)

//go:embed keys.js
var letterKeys string

//go:embed blank.js
var blankScript string

func keyScript(t config.Tide, send string) string {
	if !t.LetterKeys {
		return blankPageScript(t.Look)
	}
	return keyChange(t, send) + blankPageScript(t.Look)
}

func keyChange(t config.Tide, send string) string {
	binds := "null"
	if t.LetterKeys {
		if keys, err := json.Marshal(t.Binds); err == nil {
			binds = string(keys)
		}
	}
	return strings.NewReplacer("SEND", send, "KEYS", binds).Replace(letterKeys)
}

func blankPageScript(look config.Look) string {
	return strings.NewReplacer("SCHEME", colorScheme(look), "LIGHT", look.Colors["page"].Light, "DARK", look.Colors["page"].Dark).Replace(blankScript)
}
