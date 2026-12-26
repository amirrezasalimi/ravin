package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"ravin/internal/acp"
)

type messageSpan struct{ start, end int }
type messageMarkup struct {
	text, dir, linked, font string
	options                 markdown.Options
	theme                   markdown.Theme
}
type transcriptLayout struct {
	rows    []messageSpan
	indexed int
	compact bool
}

// Events append or update in place between replays. Keep original indices
// for branch actions without scanning old turns on every token or scroll.
func (l *transcriptLayout) index(events []acp.Event, compact bool) []messageSpan {
	if l.compact != compact || l.indexed > len(events) {
		*l = transcriptLayout{compact: compact}
	}
	for i := l.indexed; i < len(events); i++ {
		if activityEvent(events[i]) {
			if compact {
				continue
			}
			if i > 0 && activityEvent(events[i-1]) {
				l.rows[len(l.rows)-1].end = i + 1
				continue
			}
		}
		l.rows = append(l.rows, messageSpan{i, i + 1})
	}
	l.indexed = len(events)
	return l.rows
}

func (a *app) transcript(c *ui.Context, tab *chatTab, events []acp.Event) {
	rows := tab.layout.index(events, a.opts.Compact)
	last := len(events) - 1
	if a.asking && !a.dialogOpen() && (last < 0 || events[last].Role == "You" || a.opts.Compact && events[last].Role != "Agent") {
		rows = append(rows, messageSpan{len(events), len(events)})
	}
	if tab.list == nil {
		tab.list = &ui.ListState{FollowEnd: true}
	}
	list := tab.list
	if a.follow && tab != a.loading {
		list.ScrollToEnd()
		a.follow = false
	}
	base := 0
	p := tab.pages
	if p != nil {
		base = p.base
	}
	// Prepending a page shifts indices, but the row under the reader and
	// its disclosure state keep the same identity.
	list.Key = func(i int) any { return p.rowKey(base + rows[i].start) }
	var selected []ui.SelectedText
	var speaker string
	chat := ui.List(c, list, len(rows), func(index int) {
		r := rows[index]
		top, bottom := float32(0), a.lua.MessageGap
		if index == 0 && (p == nil || p.older == "" && len(p.ahead) == 0) {
			top = 32
		}
		if r.start <= last && (activityEvent(events[r.start]) || events[r.start].Compaction != "") {
			bottom = min(bottom, 12)
		} else if r.start <= last {
			if events[r.start].Role == "You" {
				bottom += 16
			}
			bottom = max(0, bottom-actionHeight)
		}
		if index == len(rows)-1 {
			bottom = max(bottom, 24)
		}
		ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(top, 0, bottom).Children(func() {
			body := ui.Column(c).FillWidth().MaxWidth(a.lua.Width + 26)
			body.Children(func() {
				switch {
				case r.start > last:
					a.component(c, "working", nil, parts{
						"spinner": func(widget) { ui.Spinner(c).Size(13, 13).Label("Working").Transition(appear) },
					})
				case tab.editing != nil && !tab.editing.chooser && tab.editing.key == base+r.start && events[r.start].Role == "You":
					a.editMessage(c, tab)
				case events[r.start].Compaction != "":
					a.compactionCard(c.Key(events[r.start].MessageID), tab, r.start, events[r.start])
				case activityEvent(events[r.start]):
					live := a.asking && r.end == len(events)
					a.surface(c, "activityGroup", props{"count": r.end - r.start, "live": live}, func() {
						a.activityGroup(c, tab, base+r.start, events[r.start:r.end], live)
					})
				default:
					m := events[r.start]
					streaming := a.asking && r.start == last && m.Role == "Agent"
					ctx := c
					data := props{"role": m.Role, "streaming": streaming, "id": m.MessageID, "hovered": body.Hovered()}
					if a.lua.CustomMessage {
						data["text"] = m.Text
					}
					capture := func(source ui.Element) {
						if !source.Selecting() {
							if parts := source.SelectedTexts(); len(parts) > 0 {
								selected, speaker = parts, m.Role
							}
						}
					}
					a.component(ctx, "message", data, parts{
						"bubble": func(widget) { capture(a.message(ctx.Key("bubble"), r.start, m, streaming, true)) },
						"markdown": func(w widget) {
							body := m
							if w.Text != "" {
								body.Text = w.Text
							}
							capture(a.message(ctx.Key("markdown"), r.start, body, streaming, false))
						},
						"actions": func(widget) { a.messageActions(ctx.Key("actions"), r.start, m, body.Hovered() && !streaming) },
					})
				}
			})
		})
	}).Grow(1).MinHeight(0).FillWidth()
	if !a.passiveChat && a.loading == nil {
		a.messageSelection(c, chat, speaker, selected)
	}
	// Fade the transcript itself so the sky and frosted canvas show through.
	if h := chat.Bounds().H; h > 0 {
		fade := min(float32(.25), 24/h)
		opaque := ui.RGB(0, 0, 0)
		chat.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: clear, At: 0}, {Color: opaque, At: fade},
			{Color: opaque, At: 1 - fade}, {Color: clear, At: 1},
		}})
	}
	if p != nil {
		chat.Justify(ui.End)
		first, _ := list.Visible()
		if first <= 1 && p.loaded && len(p.ahead) == 0 && p.failure != "" {
			if chip(c.Key("retry-older"), "Retry earlier messages").AttachTo(chat, ui.AnchorTop, ui.AnchorTop).MarginTop(6).Clicked() {
				a.fetchHistory(p)
			}
		}
	}
	if _, lastVisible := list.Visible(); lastVisible >= 0 && !list.AtEnd() && !commandQuery(a.draft) {
		jump := ui.Row(c.Key("latest")).AttachTo(chat, ui.AnchorBottom, ui.AnchorBottom).Height(30).Radius(15).PaddingX(13).Gap(8).AlignItems(ui.Center).Focusable().Cursor(ui.CursorPointer).Label("Jump to latest").Background(card.Alpha(.96)).Border(1, edge).Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, .26))
		if jump.Hovered() {
			jump.Background(glass)
		}
		jump.Children(func() {
			ui.Text(c, "Jump to latest").FontSize(12).FontWeight(600).TextColor(ink)
			glyph(c, "arrow-down").Size(14, 14)
		})
		if jump.Clicked() {
			list.ScrollToEnd()
		}
	}
}

type summaryState struct{ open, running bool }

func (a *app) compactionCard(c *ui.Context, tab *chatTab, index int, e acp.Event) {
	title, color := "Context compacted", ink
	switch e.Compaction {
	case "running":
		title, color = "Compacting context…", muted
	case "failed":
		title, color = "Compaction failed", danger
	case "cancelled":
		title, color = "Compaction cancelled", muted
	}
	ui.Column(c).FillWidth().Background(wash).Border(1, edge).Radius(12).Padding(8, 12).Children(func() {
		if e.Compaction == "failed" || e.Compaction == "cancelled" || e.Compaction == "completed" && e.Text == "" {
			ui.Text(c, title).FontSize(13).TextColor(color)
			if e.Compaction == "failed" && e.Text != "" {
				contentText(ui.Text(c, e.Text), e.Text).FillWidth().Selectable().FontSize(13).TextColor(ink)
			}
			return
		}
		if tab.summaries == nil {
			tab.summaries = make(map[string]*summaryState)
		}
		if tab.summaries[e.MessageID] == nil {
			tab.summaries[e.MessageID] = &summaryState{}
		}
		state := tab.summaries[e.MessageID]
		running := e.Compaction == "running"
		if job := tab.compact; running && job != nil && !e.At.Before(job.since) && job.draft.Len() > len(e.Text) {
			e.Text = job.draft.String()
		}
		// Only change the disclosure on status transitions, not on each draft update.
		if state.running != running {
			state.running, state.open = running, running
		}
		group := ui.CollapsibleBase(c.Key("summary"), &state.open)
		if group.Trigger.Changed() {
			tab.list.HoldPlace()
		}
		group.Trigger.FillWidth().Height(24).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(title).Children(func() {
			if running && e.Text == "" {
				ui.Spinner(c).Size(12, 12).Label(title)
			} else {
				glyph(c, "next").Size(12, 12).TextColor(muted).Rotate(90 * group.Progress())
			}
			ui.Text(c, title).FontSize(13).TextColor(color)
			if e.Compaction == "completed" {
				ui.Text(c, "Summary").FontSize(12).TextColor(muted)
			}
		})
		if e.Text != "" {
			group.Panel(func() { a.message(c.Key("body"), index, e, false, false) })
		}
	})
}

type inlineEdit struct {
	message        acp.Event
	text           string
	key, skip      int
	focus, chooser bool
	pending        ui.Key
}

func (a *app) editMessage(c *ui.Context, tab *chatTab) {
	a.surface(c, "inlineEditor", props{"id": tab.editing.message.MessageID}, func() { a.drawEditor(c, tab) })
}

func (a *app) drawEditor(c *ui.Context, tab *chatTab) {
	edit := tab.editing
	ui.Column(c).FillWidth().Padding(12).Radius(16).Background(wash).Border(1, edge).Gap(8).Children(func() {
		// OnTextKey runs between frames. Consume the request once on this edit.
		cancel, send := edit.pending == ui.KeyEscape, edit.pending == ui.KeyEnter
		edit.pending = 0
		input := ui.TextArea(c.Key("edit"), &edit.text).Label("Edit message").FillWidth().Lines(2, 10).FontSize(15).TextColor(ink).Background(clear).Border(0, clear).FocusRing(false).Disabled(a.busy)
		contentText(input, edit.text)
		if edit.focus {
			input.Focus()
			edit.focus = false
		}
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape {
				edit.pending = k.Key
				return true
			}
			if k.Key == ui.KeyEnter && k.Mods == ui.Super {
				edit.text = k.Text()
				edit.pending = k.Key
				return true
			}
			return false
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Replaces this prompt and later replies. Files stay as they are.").FontSize(12).TextColor(muted).Grow(1).MinWidth(0)
			if chip(c.Key("cancel"), "Cancel").Disabled(a.busy).Clicked() {
				cancel = true
			}
			if chip(c.Key("send"), "Send").Disabled(a.busy || strings.TrimSpace(edit.text) == "").Tooltip("⌘ Enter").Clicked() {
				send = true
			}
		})
		if !a.busy {
			if cancel {
				tab.editing = nil
				c.After(0)
			} else if send && strings.TrimSpace(edit.text) != "" {
				if text, ok := a.filterEvent("edit", edit.text); ok && strings.TrimSpace(text) != "" {
					a.replacePrompt(edit.message, edit.skip, text)
				}
			}
		}
	})
}

func (a *app) message(c *ui.Context, i int, m acp.Event, streaming, bubble bool) ui.Element {
	var line ui.Element
	var selection ui.Element
	if bubble {
		line = ui.Column(c.Key("user-selection")).Selectable().AlignSelf(ui.End).MaxWidthPercent(80).Background(wash).Radius(16).Padding(10, 16)
		line.Children(func() {
			contentText(a.promptText(c, m.Text), m.Text).FontSize(15).LineHeight(1.5).TextColor(ink)
		})
		selection = line
	} else {
		line = ui.Column(c).Direction(textDirection(m.Text)).FillWidth()
		// Keep only the current revision for this virtualized row. Link
		// targets are still checked against the filesystem when clicked.
		markup := ui.Local(line, "markup", func() messageMarkup { return messageMarkup{} })
		if markup.text != m.Text || markup.dir != a.cwd {
			markup.text, markup.dir = m.Text, a.cwd
			markup.linked, markup.font = linkMessagePaths(m.Text, a.cwd), contentFont(m.Text)
			markup.options.CodeLink = codePath(a.cwd)
		}
		line.Children(func() {
			render := markdown.View
			if streaming {
				render = markdown.Stream
			}
			accent := c.Theme().Accent
			markup.theme = markdown.Theme{
				Font: markup.font, FontSize: 15, Text: ink, Muted: muted, Link: accent, Code: accent, CodeBackground: accent.Alpha(.1), CodeColors: a.codeColors(c),
				BlockSpacing: 1, ItemSpacing: .4, TableHeader: wash, TableBorder: edge, TableCellPadding: [2]float32{1, .5},
			}
			markup.options.Theme = &markup.theme
			markup.options.OnLink = a.messageLink(c)
			markup.options.CodeBlock, markup.options.Block = a.codeRenderer(), a.blockRenderer()
			var media messageMedia
			if strings.Contains(markup.linked, ".") {
				markup.options.Block = media.renderer(a, markup.options.Block)
			}
			selection = render(c, markup.linked, &markup.options).FillWidth().Selectable()
			for _, path := range media.trailing {
				a.mediaCard(c, path)
			}
		})
	}
	if a.asking && !a.reducedMotion {
		line.Transition(appear)
	}
	if !a.busy {
		line.ContextMenu(func(menu *ui.Menu) {
			menu.EditItems()
			data := props{"id": m.MessageID, "role": m.Role, "text": m.Text}
			a.pluginMenu(c, menu, "message", data)
			if selected := selection.SelectedTexts(); len(selected) > 0 {
				if !a.passiveChat && a.loading == nil {
					for _, label := range []string{"Mention", "Attach"} {
						if menu.Item(label).Chosen() {
							a.quoteMessage(c, m.Role, selected, label == "Mention")
						}
					}
				}
				data["selection"] = selected
				a.pluginMenu(c, menu, "selection", data)
			}
			if a.canEditPrompt() && m.Role == "You" && menu.Item("Edit message").Chosen() {
				a.branchAt(i, true)
				c.After(0)
			}
			if a.editor != nil && a.caps.Load {
				if a.caps.Fork && menu.Item("Fork through this message").Chosen() {
					a.branchAt(i, false)
				}
			} else if a.caps.Fork && menu.Item("Fork session").Chosen() {
				a.fork(nil, 0)
			}
		})
	}
	return selection
}
