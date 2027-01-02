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
		return blankScript
	}
	keys, err := json.Marshal(t.Binds)
	if err != nil {
		return ""
	}
	return strings.NewReplacer("SEND", send, "KEYS", string(keys)).Replace(letterKeys) + blankScript
}
