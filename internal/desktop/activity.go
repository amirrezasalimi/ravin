package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"ravin/internal/acp"
)

// Indexed by the first event in a run. Appending chunks or updating a tool
// never changes its identity, and switching tabs preserves manual choices.
type activityState struct {
	open, chosen bool
	details      map[int]*bool
}

func activityEvent(e acp.Event) bool {
	return e.Role == "Thought" || e.Role == "Tool"
}

func activityProps(events []acp.Event, live bool) props {
	var thought bool
	var reads, searches, commands, edits, other, failed int
	for _, e := range events {
		if e.Role == "Thought" {
			thought = true
			continue
		}
		if e.Tool == nil {
			other++
			continue
		}
		switch e.Tool.Kind {
		case "read":
			reads++
		case "search":
			searches++
		case "execute":
			commands++
		case "edit":
			edits++
		default:
			other++
		}
		if e.Tool.Status == "failed" {
			failed++
		}
	}
	return props{"thought": thought, "live": live, "reads": reads, "searches": searches, "commands": commands, "edits": edits, "other": other, "failed": failed}
}

var activityEnter = ui.ElementTransition{Duration: 360 * time.Millisecond, Enter: &ui.Motion{Y: -6, Opacity: 0}}

func (a *app) activityGroup(c *ui.Context, tab *chatTab, start int, events []acp.Event, live bool) {
	if tab.activity == nil {
		tab.activity = make(map[int]*activityState)
	}
	groupKey := tab.pages.rowKey(start)
	state := tab.activity[groupKey]
	if state == nil {
		state = &activityState{open: live}
		tab.activity[groupKey] = state
	}
	box := ui.Column(c).FillWidth()
	if live && !a.reducedMotion {
		box.Transition(activityEnter)
	}
	box.Children(func() {
		group := ui.CollapsibleBase(c.Key("group"), &state.open)
		if group.Trigger.Changed() {
			state.chosen = true
			tab.list.HoldPlace()
		} else if !state.chosen && state.open != live {
			state.open = live
			c.After(0)
		}
		a.component(c, "activity", activityProps(events, live), parts{
			"disclosure": func(w widget) {
				title := w.Title
				row := group.Trigger.FillWidth().Height(26).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(title).Tooltip(title)
				row.Children(func() {
					ui.Row(c).Size(16, 16).Center().Children(func() {
						if live {
							ui.Spinner(c).Size(12, 12).Label("Working")
						} else {
							glyph(c, "next").Size(12, 12).TextColor(muted).Rotate(90 * group.Progress())
						}
					})
					color := muted
					if row.Hovered() {
						color = ink
					}
					ui.Text(c, title).FontSize(13).TextColor(color).MinWidth(0).MaxLines(1).Ellipsis("…")
				})
			},
			"details": func(widget) {
				group.Panel(func() {
					if state.details == nil {
						state.details = make(map[int]*bool)
					}
					for i, e := range events {
						key := start + i - groupKey
						if state.details[key] == nil {
							state.details[key] = new(bool)
						}
						a.surface(c.Key(key), "activityItem", props{"role": e.Role, "text": e.Text, "tool": e.Tool, "live": live}, func() {
							a.activityItem(c.Key(key), e, state.details[key], i < len(events)-1, live)
						})
					}
				})
			},
		})
	})
}

func (a *app) activityItem(c *ui.Context, e acp.Event, open *bool, below, live bool) {
	item := ui.Column(c).FillWidth().PaddingStart(24)
	if !c.Preferences().ReduceMotion {
		item.Transition(activityEnter)
	}
	item.Children(func() {
		rail := ui.Box(c).Absolute().Left(8).Top(0).Width(1).Background(edge)
		if below {
			rail.Bottom(0)
		} else {
			rail.Height(13)
		}
		ui.Box(c).Absolute().Left(8).Top(13).Size(10, 1).Background(edge)
		if e.Role == "Thought" {
			a.thoughtBody(c, e.Text, open, live && !below)
			return
		}
		t := e.Tool
		if t == nil {
			t = &acp.Tool{}
		}
		icon := "gear"
		switch t.Kind {
		case "execute":
			icon = "terminal"
		case "read", "edit":
			icon = "file"
		case "search":
			icon = "search"
		}
		details := t.Input != "" || t.Output != ""
		call := ui.CollapsibleBase(c.Key("tool"), open)
		row := call.Trigger.Height(26).FillWidth().AlignItems(ui.Center).Gap(7).PaddingX(5).Radius(6).Label(e.Text).Tooltip(e.Text).Disabled(!details)
		if details {
			row.Cursor(ui.CursorPointer)
			if row.Hovered() {
				row.Background(wash)
			}
		}
		row.Children(func() {
			if live && (t.Status == "in_progress" || t.Status == "pending") {
				ui.Spinner(c).Size(14, 14).Label(e.Text)
			} else {
				glyph(c, icon).Size(14, 14).TextColor(muted)
			}
			ui.Text(c, e.Text).FontSize(13).TextColor(muted).MinWidth(0).MaxLines(1).Ellipsis("…").Shrink(1)
			if t.Status == "failed" {
				ui.Text(c, "Failed").FontSize(12).TextColor(danger)
			}
			if details {
				glyph(c, "next").Size(11, 11).TextColor(muted).Rotate(90 * call.Progress())
			}
		})
		call.Panel(func() {
			bg, fg := canvas, ink
			if t.Kind == "execute" {
				p := a.activePalette()
				term := p.TerminalColors
				if p.Terminal != "" {
					bg = ui.Hex(p.Terminal)
				}
				if term["background"] != "" {
					bg = ui.Hex(term["background"])
				}
				if term["foreground"] != "" {
					fg = ui.Hex(term["foreground"])
				}
			}
			ui.Column(c).FillWidth().Padding(9, 12).MarginY(4).Gap(6).Background(bg).Radius(9).Border(1, edge).Children(func() {
				for i, v := range []string{t.Input, t.Output} {
					if strings.TrimSpace(v) == "" {
						continue
					}
					label := "Input"
					if i == 1 {
						label = "Output"
					} else if t.Kind == "execute" {
						label = "Command"
					}
					ui.Text(c, label).FontSize(11).TextColor(muted)
					a.toolText(c.Key(i), v, i == 0 && t.Kind == "execute", fg)
				}
			})
		})
	})
}

func (a *app) thoughtBody(c *ui.Context, text string, open *bool, live bool) {
	const fold = 80
	clip := ui.Column(c).FillWidth().ClipY().MarginY(3)
	var height float32
	clip.Children(func() {
		body := ui.Column(c).FillWidth().Shrink(0).Direction(textDirection(text))
		body.Children(func() {
			render := markdown.View
			if live {
				render = markdown.Stream
			}
			render(c, text, &markdown.Options{CodeBlock: a.codeRenderer(), Block: a.blockRenderer(), Theme: &markdown.Theme{Font: contentFont(text), CodeColors: a.codeColors(c), Text: muted, Strong: muted, FontSize: 13, LineHeight: 1.3, Link: c.Theme().Accent}}).FillWidth().Selectable()
		})
		height = body.Bounds().H
	})
	// Empty Markdown can legitimately have zero height. Request just one
	// measurement pass per revision instead of keeping the window awake.
	measured := ui.Local(clip, "measured", func() int { return -1 })
	if height == 0 && *measured != len(text) {
		*measured = len(text)
		c.After(time.Millisecond)
	}
	target := float32(0)
	if *open {
		target = 1
	}
	progress := target
	if !a.reducedMotion {
		progress = clip.Animate("fold", target, 260*time.Millisecond)
	}
	clip.MaxHeight(fold + progress*max(0, height-fold))
	if height > fold && progress < 1 {
		clip.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ink, At: .65}, {Color: ink.Alpha(progress), At: 1}}})
	}
	if height > fold {
		label := "Show all"
		if *open {
			label = "Show fewer lines"
		}
		if flat(c, label).AlignSelf(ui.Start).Height(20).TextColor(muted).Clicked() {
			*open = !*open
		}
	}
}
