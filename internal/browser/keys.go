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
	keys, err := json.Marshal(t.Binds)
	if err != nil {
		return ""
	}
	return strings.NewReplacer("SEND", send, "KEYS", string(keys)).Replace(letterKeys) + blankPageScript(t.Look)
}

func blankPageScript(look config.Look) string {
	return strings.NewReplacer("SCHEME", colorScheme(look), "LIGHT", look.Colors["page"].Light, "DARK", look.Colors["page"].Dark).Replace(blankScript)
}
