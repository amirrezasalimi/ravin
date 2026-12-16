package desktop

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Keep spans with the visible tool, not in a transcript-wide cache.
type toolHighlight struct {
	text    string
	display string
	command bool
	colors  *editor.Theme
	spans   []ui.Span
}

func (a *app) toolText(c *ui.Context, text string, command bool, fg ui.Color) {
	box := ui.Scroll(c).FillWidth().MaxHeight(240).Direction(ui.LeftToRight)
	cache := ui.Local(box, "syntax", func() toolHighlight { return toolHighlight{} })
	colors := a.codeColors(c)
	if cache.text != text || cache.command != command || cache.colors != colors {
		*cache = toolHighlight{text: text, command: command, colors: colors}
		cache.display, cache.spans = toolSpans(text, command, colors)
	}
	box.Children(func() {
		var el ui.Element
		if len(cache.spans) == 0 {
			el = ui.Text(c, cache.display)
		} else {
			el = ui.RichText(c, cache.spans...)
		}
		el.Direction(ui.LeftToRight).Selectable().Font("Menlo").FontSize(12).LineHeight(1.45).FillWidth().Shrink(0).TextColor(fg)
	})
}

func toolSpans(text string, command bool, colors *editor.Theme) (string, []ui.Span) {
	// Bound work on the UI thread for large logs and minified payloads.
	if len(text) > 128<<10 {
		return text, nil
	}
	lang := "shell"
	trimmed := strings.TrimSpace(text)
	var pretty bytes.Buffer
	if (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Indent(&pretty, []byte(trimmed), "", "  ") == nil {
		text = pretty.String()
		lang = "json"
	} else if !command {
		return text, nil
	}
	lexer := editor.LanguageNamed(lang).Tokenizer
	var spans []ui.Span
	var tokens []editor.Token
	var state uint64
	for line := range strings.SplitSeq(text, "\n") {
		tokens, state = lexer.Tokenize(line, state, tokens[:0])
		if len(spans)+len(tokens) > 8192 {
			return text, nil
		}
		start := 0
		for _, token := range tokens {
			style := colors.Tokens[token.Kind]
			sp := ui.Span{Text: line[start:token.End], Color: style.Color, Italic: style.Italic}
			if style.Bold {
				sp.Weight = 600
			}
			spans = append(spans, sp)
			start = token.End
		}
		if start < len(line) {
			spans = append(spans, ui.Span{Text: line[start:]})
		}
		spans = append(spans, ui.Span{Text: "\n"})
	}
	return text, spans[:len(spans)-1]
}
