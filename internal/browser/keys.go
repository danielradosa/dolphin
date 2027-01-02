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
	return letterScript(t, send) + blankPageScript(t.Look)
}

func letterScript(t config.Tide, send string) string {
	return strings.NewReplacer("SEND", send, "KEYS", bindsOf(t)).Replace(letterKeys)
}

func bindsOf(t config.Tide) string {
	keys, err := json.Marshal(t.Binds)
	if err != nil || !t.LetterKeys {
		return "null"
	}
	return string(keys)
}

func keyChange(t config.Tide, change, send string) string {
	install := ""
	if t.LetterKeys {
		install = letterScript(t, send)
	}
	return "(() => { const change = " + change + "; if (change) { change(" + bindsOf(t) + "); return; }\n" + install + "})();"
}

func blankPageScript(look config.Look) string {
	return strings.NewReplacer("SCHEME", colorScheme(look), "LIGHT", look.Colors["page"].Light, "DARK", look.Colors["page"].Dark).Replace(blankScript)
}
