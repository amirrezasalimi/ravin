package desktop

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"ravin/internal/acp"
)

type selectionAnchor struct {
	x, y       float32
	start, end int
	id         uint64
	dismissed  bool
}

func (a *app) selectionChat(c *ui.Context, box ui.Element, side string, t *panelTab, rel string) {
	d := t.view
	if t.Kind != "files" {
		return
	}
	anchor := ui.Local(box, "chat-anchor", func() selectionAnchor { return selectionAnchor{} })
	if !d.hasSelection() {
		*anchor = selectionAnchor{}
		return
	}
	start, end := d.start, d.end
	var id uint64
	if d.preview {
		last := d.selected[len(d.selected)-1]
		start, end, id = d.selected[0].Start, last.End, last.ID
	} else if d.code != nil {
		s := d.code.Selection()
		start, end = s.Start(), s.End()
	}
	// Freeze the pointer endpoint when the selection changes, so the button
	// stays still as the user moves down to click it.
	if start != anchor.start || end != anchor.end || id != anchor.id {
		x, y, _ := box.PointerPosition()
		*anchor = selectionAnchor{x: x, y: y + 18, start: start, end: end, id: id}
	}
	if anchor.dismissed {
		return
	}
	r := box.LayoutBounds()
	x, y := anchor.x, anchor.y
	if d.code != nil {
		caret, ok := d.code.Rect(end)
		if !ok || caret.Y+caret.H < 0 || caret.Y > r.H {
			return
		}
		x, y = caret.X, caret.Y+caret.H+4
	}
	const w, h = 58, 26
	if y+h > r.H {
		y -= h + 38
	}
	button := ui.Button(c.Key("reference"), "Chat").Absolute().Left(max(0, min(x-w/2, r.W-w))).Top(max(0, y)).Size(w, h).ZIndex(5).FontSize(12).Radius(8).Background(glass).Border(1, edge).TextColor(ink).Tooltip("Add selection to chat")
	if button.Hovered() {
		button.Background(frost)
	}
	if button.Clicked() {
		a.attachDocument(c, side, t, rel)
		anchor.dismissed = true
	}
}

func (d *panelDocument) hasSelection() bool {
	if d.preview {
		return len(d.selected) > 0
	}
	if d.code != nil {
		s := d.code.Selection()
		return s.End() > s.Start()
	}
	return d.prose != nil && d.start != d.end
}

// Map a rendered paragraph back through inline markup. Never silently pick
// the first occurrence when two paragraphs have identical visible text.
func previewRange(src string, parts []ui.SelectedText) (int, int, string) {
	doc := parser.Parse(src)
	var quotes []string
	first, last := -1, -1
	for index, p := range parts {
		runes := []rune(p.Text)
		if p.Start >= p.End || p.End > len(runes) {
			continue
		}
		quotes = append(quotes, string(runes[p.Start:p.End]))
		if index != 0 && index != len(parts)-1 {
			continue // Only the two endpoints need source positions.
		}
		start, end := -1, -1
		for i := 1; i < doc.Len(); i++ {
			b := doc.Block(i)
			if b.End <= last || b.End-b.Start < len(p.Text) {
				continue
			}
			var visible strings.Builder
			var offsets []int
			for _, in := range doc.Inlines(i) {
				text := in.Text
				switch in.Kind {
				case parser.SoftBreak:
					text = " "
				case parser.LineBreak:
					text = "\n"
				case parser.Text, parser.Code:
				default:
					continue
				}
				at := in.Start
				if k := strings.Index(src[in.Start:in.End], text); k >= 0 {
					at += k
				}
				visible.WriteString(text)
				for j := range text {
					offsets = append(offsets, min(at+j, in.End))
				}
			}
			if visible.String() != p.Text {
				continue
			}
			if start >= 0 {
				start = -1
				break
			}
			start = offsets[p.Start]
			end = offsets[p.End-1] + utf8.RuneLen(runes[p.End-1])
		}
		if start < 0 && strings.Count(src, p.Text) == 1 {
			at := strings.Index(src, p.Text)
			start = at + len(string(runes[:p.Start]))
			end = at + len(string(runes[:p.End]))
		}
		if len(quotes) == 1 {
			first = start
		}
		last = end
	}
	return first, last, strings.Join(quotes, "\n")
}

func (d *panelDocument) reference() (string, string) {
	src := d.text()
	var start, end int
	var quote string
	switch {
	case d.preview:
		start, end, quote = previewRange(src, d.selected)
	case d.code != nil:
		s := d.code.Selection()
		start, end = s.Start(), s.End()
	default:
		start = len(d.prose.Slice(0, min(d.start, d.end)))
		end = len(d.prose.Slice(0, max(d.start, d.end)))
	}
	if start < 0 || end <= start || end > len(src) {
		return "", quote
	}
	if !d.preview {
		quote = src[start:end]
	}
	position := func(off int) string {
		prefix := src[:off]
		line := strings.Count(prefix, "\n") + 1
		return fmt.Sprintf("%d:%d", line, 1+utf8.RuneCountInString(prefix[strings.LastIndexByte(prefix, '\n')+1:]))
	}
	_, size := utf8.DecodeLastRuneInString(src[:end])
	return ":" + position(start) + "-" + position(end-size), quote
}

// Prefer the adjacent edge of a horizontal split. For stacked panes stay
// on the focused row when possible.
func (n *chatSplit) adjacent(side string, focus int) int {
	if n.first == nil {
		return n.key
	}
	next := n.first
	if n.vertical && n.second.leaf(focus) != nil || !n.vertical && side == "right" {
		next = n.second
	}
	return next.adjacent(side, focus)
}

func (a *app) attachDocument(c *ui.Context, side string, t *panelTab, rel string) {
	i := a.current
	if g := a.tabs[i].group; g != nil {
		i = a.chatIndex(g.root.adjacent(side, g.focus))
	}
	if i < 0 {
		return
	}
	tab := &a.tabs[i]
	if tab.dir != "" && tab.dir != a.cwd {
		rel = t.Key
	}
	if !t.view.hasSelection() {
		if err := tab.addChip(draftChip{Path: rel}); err != nil {
			a.problem = err.Error()
			return
		}
	} else {
		span, quote := t.view.reference()
		if quote == "" {
			return
		}
		marker := "[@" + rel + span + "]"
		files := &tab.files
		if files.items == nil {
			files.items = map[string]*draftFile{}
		}
		draft := &tab.draft
		if i == a.current {
			draft = &a.draft
		}
		for n := 2; files.items[marker] != nil || strings.Contains(*draft, marker); n++ {
			marker = fmt.Sprintf("[@%s%s #%d]", rel, span, n)
		}
		files.items[marker] = &draftFile{Attachment: acp.Attachment{Marker: marker, Name: fmt.Sprintf("selection-%d.txt", len(files.items)+1), Text: marker + "\n" + quote}}
		files.active = append(files.active, marker)
		if *draft != "" && !strings.HasSuffix(*draft, " ") && !strings.HasSuffix(*draft, "\n") {
			*draft += " "
		}
		*draft += tab.selectionLabel(marker) + " "
		tab.selectionStart = utf8.RuneCountInString(*draft)
		tab.selectionEnd = tab.selectionStart
		tab.restoreCaret = true
		if tab.pages != nil {
			tab.pages.queued = ""
		}
	}
	a.workspaceDirty = true
	key := tab.key
	a.splitChange = func() {
		if j := a.chatIndex(key); j >= 0 && (j == a.current || !a.tabsLocked()) {
			a.activate(j)
			a.focusPrompt = true
		}
	}
	c.After(0)
}

var selectionMarker = regexp.MustCompile(`^\[@(.+?)(?::(\d+):\d+-(\d+):\d+)?(?: #\d+)?\]$`)

func (t *chatTab) selectionLabel(marker string) string {
	parts := selectionMarker.FindStringSubmatch(marker)
	if parts == nil {
		return marker
	}
	label := filepath.Base(parts[1])
	if r := []rune(label); len(r) > 32 {
		label = string(r[:20]) + "…" + string(r[len(r)-9:])
	}
	if parts[2] != "" {
		label += " · L" + parts[2]
		if parts[3] != parts[2] {
			label += "–" + parts[3]
		}
	}
	return t.inlineLabel(completion{section: 3, label: label, icon: documentIcon(parts[1]), text: marker})
}

var composerTokens = regexp.MustCompile(`\[(?:Image|File) [0-9]+\]|\[pasted-[0-9]+\.txt\]|\[@[^\]\r\n]+\]|@(?:"[^"\n]+"|[^\s,;!?()\[\]]+)`)

func highlightComposer(c *ui.Context, input ui.Element, text string) {
	if !strings.ContainsAny(text, "@[") {
		return
	}
	var ranges []ui.TextRange
	prev, pos := 0, 0
	for _, m := range composerTokens.FindAllStringIndex(text, -1) {
		if text[m[0]] == '@' && m[0] > 0 && !strings.ContainsRune(" \t\n([{", rune(text[m[0]-1])) {
			continue
		}
		start := pos + utf8.RuneCountInString(text[prev:m[0]])
		pos = start + utf8.RuneCountInString(text[m[0]:m[1]])
		prev = m[1]
		color := ui.RGB(117, 184, 255)
		if !c.Theme().Dark {
			color = ui.RGB(22, 93, 182)
		}
		ranges = append(ranges, ui.TextRange{Start: start, End: pos, Color: color})
	}
	input.TextRanges(ranges...)
}
