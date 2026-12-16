package theme

import (
	_ "embed"
	"encoding/json"
)

// Extracted from zeronsh/zeron crates/theme/src/builtins.rs (ZERON-LICENSE).
//
//go:embed palettes.json
var catalog []byte

type Palette struct {
	Background, Shell, Card, Raised, Text, Muted, Faint, Accent, Danger, Warning string
	Syntax                                                                       []string
	Terminal                                                                     string
	Scopes, TerminalColors                                                       map[string]string
}
type Family struct {
	Name        string
	Dark, Light *Palette
}

var Builtins []Family

func init() {
	if err := json.Unmarshal(catalog, &Builtins); err != nil {
		panic(err)
	}
}
