package desktop

import (
	"embed"
	"fmt"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// Vazir v30.1.0, Without Latin (SIL OFL, see fonts/OFL.txt).
// Let the text shaper pick fonts per run, independently of paragraph direction.
//
//go:embed fonts/Vazir-*.ttf
var vazirFonts embed.FS

func contentFont(text string) string {
	for _, r := range text {
		if r >= 0x600 && unicode.Is(unicode.Arabic, r) {
			return "Ravin Vazir, system-ui"
		}
	}
	return ""
}

func contentText(e ui.Element, text string) ui.Element {
	if family := contentFont(text); family != "" {
		e.Font(family)
	}
	return e.Direction(textDirection(text))
}

func init() {
	for _, weight := range []string{"Regular", "Medium", "Bold"} {
		registerVazir("Vazir-"+weight+"-WOL.ttf", "Ravin Vazir")
	}
	// The UI face fits the composer's line box without shrinking the glyphs.
	registerVazir("Vazir-Regular-WOL-UI.ttf", "Ravin Vazir UI")
}

func registerVazir(file, family string) {
	data, err := vazirFonts.ReadFile("fonts/" + file)
	if err == nil {
		err = ui.RegisterFont(data, family)
	}
	if err != nil {
		panic(fmt.Errorf("register %s: %w", file, err))
	}
}
