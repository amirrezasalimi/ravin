package desktop

import (
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (a *app) commandList(c *ui.Context, anchor, input ui.Element, m *commandMenu) {
	start, caret := input.TextSelection()
	if !input.Focused() || start != caret || a.draft == "" {
		m.close()
		return
	}
	if m.draft != a.draft || m.caret != caret {
		from, to, query, ok := completionToken(a.draft, caret)
		if !ok {
			m.close()
			return
		}
		if m.from != from || m.at != (query[0] == '@') {
			m.close()
		}
		m.draft, m.from, m.to, m.caret, m.query, m.at = a.draft, from, to, caret, query, query[0] == '@'
		m.index, m.hover, m.dismissed, m.reveal = 0, -1, false, true
	}
	if m.dismissed {
		return
	}
	m.open = true
	m.collect(a)
	width, rowH, maxRows := float32(320), 32, 7
	if m.at {
		width, rowH, maxRows = 440, 34, 8
	}
	w, h := c.Size()
	width = min(width, w-16)
	prefix := string([]rune(m.draft)[:caret])
	line := prefix[strings.LastIndex(prefix, "\n")+1:]
	dx, _ := c.MeasureText(0, ui.Span{Text: line, Size: 14})
	bounds := input.LayoutBounds()
	if dx > bounds.W {
		dx = 0
	}
	dx = max(8-bounds.X, min(dx, w-bounds.X-width-8))
	panel := ui.Column(c.Key("completions")).AttachTo(input, ui.AnchorTopLeft, ui.AnchorBottomLeft).Left(dx).MarginBottom(8).Width(width).Padding(6).Radius(14).Background(popoverBG).Border(1, edge).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .26)).KeepFocus().ZIndex(12)
	if panel.PressedOutside() {
		m.dismissed = true
		panel.Hidden(true)
		return
	}
	panel.Children(func() {
		if m.at {
			m.header(c)
		} else {
			completionHeading(c, "Commands")
		}
		total, last := 0, 0
		limit := min(rowH*maxRows, max(rowH, int(h/2)-120))
		for _, r := range m.matches {
			line := rowH
			if m.scope == 0 && r.section != last {
				line += 24
				last = r.section
			}
			if total > 0 && total+line > limit {
				break
			}
			total += line
		}
		listH := float32(max(rowH, total))
		ui.Scroll(c.Key(m.query + strconv.Itoa(m.scope))).FillWidth().Height(listH).KeepFocus().Children(func() {
			if len(m.matches) == 0 {
				msg := "No matching commands or skills"
				if m.at {
					msg = "No matching " + strings.ToLower(scopes[m.scope])
					if m.scope == 0 {
						msg = "No results"
					}
					if m.cancel != nil && m.scope <= 1 {
						msg = "Searching files…"
					}
				}
				ui.Text(c, msg).Padding(8).FontSize(12).TextColor(muted)
			}
			last = 0
			hover := -1
			for i, item := range m.matches {
				if m.scope == 0 && item.section != last {
					last = item.section
					completionHeading(c, scopes[last])
				}
				row := ui.Row(c.Key(i)).FillWidth().Height(float32(rowH)).Shrink(0).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(8).Cursor(ui.CursorPointer).KeepFocus().Label(item.label)
				if row.Hovered() {
					hover = i
					if i != m.hover && !m.reveal {
						m.index = i
						c.After(0)
					}
				}
				if i == m.index {
					row.Background(wash)
					if m.reveal && (i != 0 || !m.at || m.scope != 0) {
						row.ScrollIntoView()
					}
				}
				row.Children(func() {
					glyph(c, item.icon).Size(16, 16).TextColor(muted)
					ui.Text(c, item.label).FontSize(13).TextColor(ink).Shrink(0).MaxWidthPercent(58).MaxLines(1).Ellipsis("…")
					if m.at {
						ui.Row(c).Grow(1)
					}
					ui.Text(c, item.detail).FontSize(12).TextColor(muted).MinWidth(0).MaxLines(1).Ellipsis("…")
					if item.side != "" {
						ui.Text(c, item.side).FontSize(11).TextColor(faint)
					}
					if m.at && i == m.index {
						glyph(c, "return").Size(13, 13).TextColor(muted)
					}
				})
				if row.Clicked() {
					m.choose(a, item, func(text string) { input.ReplaceText(0, utf8.RuneCountInString(m.draft), text).Focus() })
					return
				}
			}
			m.hover, m.reveal = hover, false
		})
		if m.at {
			ui.Row(c).Height(1).FillWidth().Background(edge)
			ui.Row(c).FillWidth().Height(29).PaddingX(8).Gap(14).AlignItems(ui.Center).Children(func() {
				for _, s := range []string{"↑ ↓  Navigate", "↵  Select", "Tab  Switch", "Esc  Close"} {
					ui.Text(c, s).FontSize(11).TextColor(muted)
				}
			})
		}
	})
}

func (m *commandMenu) close() {
	if m.cancel != nil {
		m.cancel()
	}
	*m = commandMenu{}
}

func completionHeading(c *ui.Context, title string) {
	ui.Row(c).Height(24).Shrink(0).PaddingX(8).AlignItems(ui.Center).Children(func() { ui.Text(c, title).FontWeight(550).FontSize(12).TextColor(muted) })
}

func (m *commandMenu) header(c *ui.Context) {
	ui.Row(c).FillWidth().PaddingX(8).Height(32).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "@").TextColor(muted).FontSize(14)
		query := m.query[1:]
		color := ink
		if query == "" {
			query = "Search files, chats and attachments"
			color = muted
		}
		ui.Text(c, query).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(13).TextColor(color)
		ui.Text(c, strconv.Itoa(m.counts[m.scope])+" results").FontSize(11).TextColor(muted)
	})
	ui.Row(c).FillWidth().Gap(2).Height(32).Children(func() {
		for i, label := range scopes {
			tab := ui.Row(c.Key(label)).Height(27).PaddingX(9).Gap(6).Radius(7).AlignItems(ui.Center).KeepFocus().Cursor(ui.CursorPointer).Label(label)
			color := muted
			if i == m.scope {
				tab.Background(wash)
				color = ink
			} else if tab.Hovered() {
				tab.Background(ink.Alpha(.06))
			}
			tab.Children(func() {
				ui.Text(c, label).FontSize(12).TextColor(color)
				ui.Text(c, strconv.Itoa(m.counts[i])).FontSize(11).TextColor(faint)
			})
			if tab.Clicked() {
				m.scope, m.index, m.reveal = i, 0, true
				c.After(0)
			}
		}
	})
}
