package desktop

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func quoteExcerpt(text string, limit int) string {
	line := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(line) <= limit {
		return line
	}
	line = string([]rune(line)[:limit])
	if at := strings.LastIndexByte(line, ' '); at > 0 {
		line = line[:at]
	}
	return line + "…"
}

func (a *app) quoteMessage(c *ui.Context, who string, parts []ui.SelectedText, mention bool) {
	var lines []string
	for _, part := range parts {
		lines = append(lines, string([]rune(part.Text)[part.Start:part.End]))
	}
	text := strings.Join(lines, "\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	tab := &a.tabs[a.current]
	ch := draftChip{Who: who, Note: text}
	if mention {
		ch.Mention = "> " + who + ": " + quoteExcerpt(text, 72)
		for _, existing := range tab.chips {
			if existing.Mention == ch.Mention && existing.Note != text {
				ch.Mention = "> " + who + ": " + strings.ReplaceAll(text, "\n", "\n> ")
				break
			}
		}
	}
	if err := tab.addChip(ch); err != nil {
		a.problem = err.Error()
		return
	}
	if mention {
		a.draft = strings.TrimRight(a.draft, " \t\n\r")
		if a.draft != "" {
			a.draft += "\n\n"
		}
		a.draft += ch.Mention + "\n\n"
		tab.selectionStart = utf8.RuneCountInString(a.draft)
		tab.selectionEnd = tab.selectionStart
		tab.restoreCaret = true
	}
	a.workspaceDirty, a.focusPrompt = true, true
	c.After(0)
}

func (a *app) messageSelection(c *ui.Context, source ui.Element, who string, parts []ui.SelectedText) {
	spot := ui.Local(source, "quote", func() selectionAnchor { return selectionAnchor{} })
	if len(parts) == 0 {
		*spot = selectionAnchor{}
		return
	}
	last := parts[len(parts)-1]
	if spot.id != last.ID || spot.start != parts[0].Start || spot.end != last.End {
		x, y, _ := source.PointerPosition()
		*spot = selectionAnchor{x: x, y: y, id: last.ID, start: parts[0].Start, end: last.End}
	}
	if spot.dismissed {
		return
	}
	const width, height = 132, 30
	r := source.LayoutBounds()
	// Keep the menu in viewport coordinates, not the virtual row's (a
	// single Markdown reply can be much taller than the visible list).
	x := max(4, min(spot.x-width, r.W-width-4))
	y := spot.y + 14
	if y+height > r.H-4 {
		y = spot.y - height - 12
	}
	ui.Row(c.Key("quote-actions")).AttachTo(source, ui.AnchorTopLeft, ui.AnchorTopLeft).Left(x).Top(max(0, y)).Size(width, height).Center().Padding(2).Gap(2).Radius(15).Background(glass.Alpha(.98)).Border(1, ink.Alpha(.14)).Shadow(0, 3, 10, 0, ui.RGBA(0, 0, 0, .26)).ZIndex(10).Children(func() {
		for _, label := range []string{"Mention", "Attach"} {
			b := flat(c.Key(label), label).Height(24).Grow(1).Radius(12).FontWeight(500)
			if b.Clicked() {
				spot.dismissed = true
				a.quoteMessage(c, who, parts, label == "Mention")
			}
		}
	})
}
