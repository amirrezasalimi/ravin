package desktop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

type accessState struct {
	id, mode, problem, previous string
	open, loading, saving       bool
}

var presets = []acp.Choice{
	{Value: "supervised", Name: "Supervised", Description: "Ask before commands and file changes."},
	{Value: "edits", Name: "Auto-accept edits", Description: "Apply edits, ask before commands."},
	{Value: "auto", Name: "Auto unavailable", Description: "This agent doesn't support Auto."},
	{Value: "full", Name: "Full access", Description: "Run commands and edits without asking."},
	{Value: "default", Name: "Agent default", Description: "Use the agent’s configured permissions."},
}

func accessIcon(mode string) string {
	switch mode {
	case "edits":
		return "pen-new-square"
	case "full":
		return "lock-keyhole-unlocked"
	case "auto":
		return "shield-check"
	}
	return "lock"
}

func (a *app) sessionAccess(next string) {
	t := &a.tabs[a.current]
	s := &t.access
	fn := acp.Providers[a.key].SessionAccess
	if fn == nil || a.sid == "" || a.ctx == nil || s.loading || a.passiveChat {
		return
	}
	key, conn, id, dir, current := t.key, a.connection, a.sid, a.cwd, s.mode
	s.loading, s.saving, s.problem = true, next != "", ""
	go func() {
		mode, err := fn(a.ctx, dir, id, current, next)
		a.update(func() {
			i := a.chatIndex(key)
			if i < 0 || a.connection != conn || a.tabs[i].id != id {
				return
			}
			state := &a.tabs[i].access
			state.loading, state.saving = false, false
			if err != nil {
				state.mode = ""
				state.problem = err.Error()
				return
			}
			state.mode = mode
			if next != "" {
				state.open = false
			}
		})
	}()
}

func (a *app) accessMenu(c *ui.Context, wide bool) {
	st := &a.tabs[a.current].access
	if st.id != a.sid {
		*st = accessState{id: a.sid, open: st.open && st.id == ""}
	}
	var permission, mode acp.Selector
	var plan, back acp.Choice
	for _, s := range a.settings[a.sid] {
		switch a.role(s) {
		case "permissions":
			permission = s
		case "mode":
			mode = s
			for _, v := range s.Options {
				if strings.EqualFold(v.Value, "plan") {
					plan = v
				} else if back.Value == "" || v.Value == st.previous {
					back = v
				}
			}
		}
	}
	native := permission.ID != ""
	api := !native && acp.Providers[a.key].SessionAccess != nil
	if api && st.mode == "" && st.problem == "" && !a.passiveChat && a.h != nil {
		a.sessionAccess("")
	}
	options, current := permission.Options, permission.CurrentValue
	if api {
		options, current = presets, st.mode
	}
	label := "Access"
	if current == "custom" {
		label = "Custom"
	}
	for _, v := range options {
		if v.Value == current {
			label = v.Name
		}
	}
	planning := plan.Value != "" && mode.CurrentValue == plan.Value
	tone := muted
	if planning {
		label += " · Plan"
		tone = c.Theme().Accent
	}
	if st.problem != "" {
		tone = danger
	}
	trigger := ui.Row(c.Key("permissions")).Height(24).PaddingX(6).Gap(5).Radius(7).AlignItems(ui.Center).Focusable().Cursor(ui.CursorPointer).Label("Access").Tooltip(label)
	if trigger.Clicked() && !a.passiveChat {
		st.open = !st.open
		if st.open {
			if a.sid == "" && !a.busy && a.h != nil {
				a.startSession(false)
			} else if api {
				a.sessionAccess("")
			}
		}
	}
	if trigger.Hovered() || trigger.FocusVisible() || st.open {
		trigger.Background(wash)
	}
	trigger.Children(func() {
		glyph(c, accessIcon(current)).Size(14, 14).TextColor(tone)
		if wide {
			ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(tone).MaxWidth(148).MaxLines(1).Ellipsis("…")
			glyph(c, "alt-arrow-down").Size(10, 10).TextColor(tone)
		}
	})
	if !st.open || a.passiveChat {
		return
	}
	ui.PopoverBase(c.Key("access-menu"), trigger, &st.open, func(panel ui.Element) {
		w, h := c.Size()
		a.pickerSurface(panel.MarginTop(6), min(300, w-16))
		panel.Padding(5).Children(func() {
			note := ""
			switch {
			case st.loading || a.sid == "" && a.busy:
				note = "Checking access…"
			case st.problem != "":
				note = st.problem
			case api && current == "custom":
				note = "Custom session rules are managed by " + a.name + "."
			case len(options) == 0:
				note = "Permissions are managed by " + a.name + "."
			}
			if note != "" {
				ui.Text(c, note).FillWidth().Padding(8).FontSize(12).TextColor(muted).MaxLines(3).Ellipsis("…").Tooltip(note)
			}
			disabled := a.busy || a.sid == "" || st.loading || a.h == nil || api && (current == "" || current == "custom")
			if len(options) > 0 {
				ui.Scroll(c.Key("access-options")).Height(min(float32(len(options)*54), max(80, h-210))).FillWidth().Children(func() {
					for _, v := range options {
						name := v.Name
						if name == "" {
							name = v.Value
						}
						off := disabled || api && v.Value == "auto"
						row := ui.Row(c.Key(v.Value)).Height(54).Shrink(0).FillWidth().PaddingX(9).Gap(9).AlignItems(ui.Center).Radius(8).Focusable().Label(name).Cursor(ui.CursorPointer).Disabled(off).Tooltip(v.Description)
						if !off && (row.Hovered() || row.FocusVisible()) {
							row.Background(wash)
						}
						color := ink
						if off {
							color = faint
						}
						row.Children(func() {
							glyph(c, accessIcon(v.Value)).Size(17, 17).TextColor(color)
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, name).FontSize(13).FontWeight(550).TextColor(color).MaxLines(1).Ellipsis("…")
								if v.Description != "" {
									ui.Text(c, v.Description).FillWidth().FontSize(11).TextColor(muted).MaxLines(2).Ellipsis("…")
								}
							})
							if v.Value == current {
								glyph(c, "check").Size(15, 15).TextColor(ink)
							}
						})
						if !off && row.Clicked() {
							if current == v.Value {
								st.open = false
							} else if native {
								a.configure(permission, v)
								a.picker = ""
								st.open = false
							} else {
								a.sessionAccess(v.Value)
							}
							return
						}
					}
				})
			}
			if plan.Value != "" && back.Value != "" {
				ui.Row(c).Height(1).FillWidth().Background(edge)
				ui.Row(c).Height(42).FillWidth().PaddingX(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Plan mode").Grow(1).FontSize(13).TextColor(ink).Tooltip("Explore and propose a plan before changing anything.")
					on := planning
					if ui.Switch(c.Key("plan"), &on).Label("Plan mode").Disabled(a.busy || st.loading || a.h == nil).Changed() {
						if on {
							st.previous = mode.CurrentValue
							back = plan
						}
						a.configure(mode, back)
						a.picker = ""
						st.open = false
					}
				})
			}
		})
	})
}

func (a *app) approval(c *ui.Context, p acp.Event) {
	title, detail, _ := strings.Cut(p.Text, "\n")
	if title == "" {
		title = "Permission required"
	}
	if detail == "null" || detail == "{}" {
		detail = ""
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, []byte(detail), "", "  ") == nil {
		detail = pretty.String()
	}
	ui.Column(c.Key("approval")).MarginX(12).Background(glass).Border(1, edge).Radius(18).Padding(12).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			glyph(c, "shield-check").Size(17, 17).TextColor(muted)
			ui.Text(c, title).Grow(1).MinWidth(0).FontSize(14).FontWeight(550).TextColor(ink).Selectable()
			if len(a.permissions) > 1 {
				ui.Text(c, fmt.Sprintf("1 / %d", len(a.permissions))).FontSize(12).TextColor(muted)
			}
		})
		if detail != "" {
			ui.Scroll(c.Key(p.Text)).FillWidth().MaxHeight(150).Padding(9).Background(wash).Radius(9).Children(func() { ui.Text(c, detail).FillWidth().FontSize(12).TextColor(ink).Selectable() })
		}
		opts := slices.Clone(p.Options)
		if acp.Providers[a.key].Extensions != nil && len(opts) > 0 {
			answer := func(id string) {
				if !a.passiveChat {
					a.permissions = a.permissions[1:]
					go p.Answer(id)
				}
			}
			ui.Scroll(c.Key("choices:" + p.Text)).FillWidth().MaxHeight(210).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for _, o := range opts {
						label := o.Name
						if label == "" {
							label = o.OptionID
						}
						row := ui.Row(c.Key(o.OptionID)).FillWidth().Padding(9, 12).Radius(9).Background(wash).Focusable().Label(label).Cursor(ui.CursorPointer)
						if row.Hovered() || row.FocusVisible() {
							row.Background(c.Theme().Accent.Alpha(.14))
						}
						row.Children(func() { ui.Text(c, label).FillWidth().FontSize(13).TextColor(ink) })
						if row.Clicked() {
							answer(o.OptionID)
							return
						}
					}
				})
			})
			if flat(c.Key("dismiss"), "Dismiss").Clicked() {
				answer("")
			}
			return
		}
		rank := func(o acp.Option) int {
			switch o.Kind {
			case "allow_once":
				return 2
			case "allow_always":
				return 1
			}
			return 0
		}
		slices.SortStableFunc(opts, func(x, y acp.Option) int { return rank(x) - rank(y) })
		if !slices.ContainsFunc(opts, func(o acp.Option) bool { return o.Kind == "reject_once" }) {
			opts = append([]acp.Option{{Name: "Dismiss"}}, opts...)
		}
		ui.Row(c).FillWidth().Wrap().Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1)
			for i, o := range opts {
				label := o.Name
				switch o.Kind {
				case "allow_once":
					label = "Allow"
				case "allow_always":
					label = "Always allow"
				case "reject_once":
					label = "Deny"
				}
				if label == "" {
					label = o.OptionID
				}
				b := ui.Row(c.Key(i)).Height(30).PaddingX(12).Radius(15).Center().Cursor(ui.CursorPointer).Focusable().Label(label).Tooltip(o.Name)
				tone := ink
				if o.Kind == "allow_once" {
					b.Background(ink)
					tone = canvas
				} else if b.Hovered() || b.FocusVisible() {
					b.Background(wash)
				} else if o.Kind == "allow_always" {
					b.Background(ink.Alpha(.09))
				}
				b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(tone) })
				if b.Clicked() && !a.passiveChat {
					a.permissions = a.permissions[1:]
					go p.Answer(o.OptionID)
					return
				}
			}
		})
	})
}
