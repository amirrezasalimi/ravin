package desktop

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// Reserve room for a glyph in the native editor. Nonbreaking padding keeps
// the label together; only the original value is sent to the agent.
func (t *chatTab) inlineLabel(item completion) string {
	label := item.label
	if item.section == 0 {
		label = item.text
	}
	label = strings.Join(strings.Fields(label), "\u00a0")
	if r := []rune(label); len(r) > 28 && item.section != 3 {
		label = string(r[:20]) + "…" + string(r[len(r)-6:])
	}
	for i := 1; ; i++ {
		suffix := ""
		if i > 1 {
			suffix = fmt.Sprintf("·%d", i)
		}
		marker := "\u2003\u2002\u00a0" + label + suffix + "\u2002"
		used := false
		for _, ch := range t.chips {
			if ch.Mention == marker {
				if ch.Inline == item.text {
					return marker
				}
				used = true
				break
			}
		}
		if used {
			continue
		}
		if t.addChip(draftChip{Mention: marker, Inline: item.text, Icon: item.icon}) != nil {
			return item.text
		}
		return marker
	}
}

type inlineSpan struct {
	start, end int
	marker     string
}

func inlineTokens(c *ui.Context, anchor, input ui.Element, tab *chatTab, text string) []inlineSpan {
	var spans []inlineSpan
	var layout *ui.TextLayout
	b := input.LayoutBounds()
	parent := anchor.LayoutBounds()
	for _, chip := range tab.chips {
		if chip.Inline == "" || chip.Mention == "" {
			continue
		}
		for off := 0; off < len(text); {
			at := strings.Index(text[off:], chip.Mention)
			if at < 0 {
				break
			}
			at += off
			off = at + len(chip.Mention)
			start, end := utf8.RuneCountInString(text[:at]), utf8.RuneCountInString(text[:off])
			spans = append(spans, inlineSpan{start, end, chip.Mention})
			if lo, hi := input.TextSelection(); lo == hi && lo > start && lo < end {
				pos := start
				if lo-start > end-lo {
					pos = end
				}
				input.SetTextSelection(pos, pos)
			}
			color := ink
			if chip.Icon == "command" || strings.HasPrefix(chip.Inline, "[@") {
				color = c.Theme().Accent
			}
			input.TextRanges(ui.TextRange{Start: start, End: end, Color: color})
			if b.W <= 0 {
				continue
			}
			if layout == nil {
				font := ui.Font{Size: 14, LineHeight: 19.0 / 14}
				if contentFont(text) != "" {
					font.Family = "Ravin Vazir UI, system-ui"
				}
				layout = ui.ShapeRichTextWith([]ui.Span{{Text: text}}, font, ui.TextShape{Width: b.W, Direction: textDirection(text)})
			}
			pos := len(utf16.Encode([]rune(text[:at])))
			left, right := layout.Caret(pos), layout.Caret(pos+len(utf16.Encode([]rune(chip.Mention))))
			_, height := layout.Size()
			if left.Y != right.Y || right.X-left.X < 21 || height > b.H-10 {
				continue
			}
			ui.Row(c.Key(fmt.Sprintf("inline:%d", at))).Absolute().Left(b.X-parent.X+left.X).Top(b.Y-parent.Y+6+left.Y).Size(right.X-left.X, 19).Radius(5).Background(ink.Alpha(.095)).AlignItems(ui.Center).PaddingX(4).Children(func() {
				ui.Row(c).Size(16, 16).Center().Background(ink.Alpha(.08)).Radius(3).Children(func() { glyph(c, chip.Icon).Size(13, 13).TextColor(color) })
			})
		}
	}
	return spans
}

func editInline(k ui.TextKey, tab *chatTab, spans []inlineSpan) bool {
	if len(spans) == 0 || k.Mods != 0 {
		return false
	}
	start, end := tab.selectionStart, tab.selectionEnd
	r := []rune(k.Text())
	for _, s := range spans {
		if s.end > len(r) || string(r[s.start:s.end]) != s.marker {
			continue
		}
		backward := k.Key == ui.KeyBackspace || k.Key == ui.KeyLeft
		if start != end || backward && (start <= s.start || start > s.end) || !backward && (start < s.start || start >= s.end) {
			continue
		}
		pos := s.start
		switch k.Key {
		case ui.KeyBackspace, ui.KeyDelete:
			k.SetText(string(r[:s.start]) + string(r[s.end:]))
		case ui.KeyRight:
			pos = s.end
		case ui.KeyLeft:
		default:
			return false
		}
		tab.selectionStart, tab.selectionEnd, tab.restoreCaret = pos, pos, true
		return true
	}
	return false
}
