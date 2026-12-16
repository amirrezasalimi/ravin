package desktop

import (
	material "github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

func selectorLabel(s acp.Selector) string {
	for _, v := range s.Options {
		if v.Value == s.CurrentValue {
			return v.Name
		}
	}
	return s.CurrentValue
}

func (a *app) selectors(c *ui.Context) {
	if p := a.tabs[a.current].pages; p != nil && (!p.ready || p.queued != "") {
		switch {
		case p.resumeError != "":
			if flat(c, "Reconnect agent").Width(192).Disabled(a.busy).Clicked() {
				p.resumeError = ""
			}
		case p.queued != "":
			if flat(c, "Queued · Cancel").Width(192).Clicked() {
				p.queued = ""
			}
		default:
			flat(c, "Connecting…").Width(192).Disabled(true)
		}
		return
	}
	opts := a.settings[a.sid]
	if a.sid == "" {
		if models := a.models[a.cwd]; len(models) > 0 {
			opts = []acp.Selector{{ID: "preloaded", Name: "Model", Category: "model", Options: models, CurrentValue: a.defaults.Model}}
		}
	}
	label := a.presentation.Model
	if label == "" {
		label = a.name
	}
	anchor := ui.Row(c.Key("model")).MaxWidth(192).Height(24).PaddingX(6).AlignItems(ui.Center).Gap(6).Radius(8).Focusable().Cursor(ui.CursorPointer).Label(label).Disabled(a.busy && a.picker == "" || a.h == nil).Tooltip(label)
	color := faint
	if anchor.Hovered() || anchor.FocusVisible() || a.picker != "" {
		anchor.Background(wash)
		color = muted
	}
	anchor.Children(func() {
		a.harnessIcon(c, 12, muted)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(color).MaxLines(1).MinWidth(0).Shrink(1).Ellipsis("…")
	})
	if anchor.Clicked() && !a.busy {
		a.selectorMenu = ""
		a.starredOnly = false
		a.query = ""
		if a.sid == "" && len(opts) > 0 && a.picker == "" {
			a.picker = "preloaded"
			a.query = ""
		} else if a.sid == "" && a.h != nil && len(opts) == 0 {
			a.startSession(true)
		} else if a.picker == "" {
			a.picker = "summary"
		} else {
			a.picker = ""
		}
	}
	open := a.picker != ""
	if !open {
		return
	}
	ui.PopoverBase(c.Key("selector-panel"), anchor, &open, func(panel ui.Element) {
		a.pickerSurface(panel.AttachTo(anchor, ui.AnchorTopRight, ui.AnchorBottomRight).MarginBottom(6), 300)
		panel.Children(func() {
			if a.selectorMenu == "" && a.picker != "summary" && a.sid != "" && panel.OverlayShortcut(0, ui.KeyEscape) {
				a.picker, a.query = "summary", ""
			}
			if len(opts) == 0 {
				ui.Text(c, "No session options advertised").Padding(12).TextColor(muted)
				return
			}
			var controls []acp.Selector
			hasModel := false
			for _, s := range opts {
				if a.role(s) != "model" {
					controls = append(controls, s)
					continue
				}
				hasModel = true
				if s.ID == a.picker {
					a.modelList(c, s)
					continue
				}
				ui.Column(c.Key("current:" + s.ID)).FillWidth().Padding(4).Children(func() { a.selectorControl(c, s) })
			}
			if len(controls) == 0 {
				return
			}
			if hasModel {
				ui.Row(c).FillWidth().Height(1).Background(edge)
			}
			var footer ui.Element
			if len(controls) > 4 {
				footer = ui.Scroll(c.Key("more-controls")).Height(170)
			} else {
				footer = ui.Column(c.Key("controls"))
			}
			footer.FillWidth().Padding(4).Gap(2).Children(func() {
				for _, s := range controls {
					a.selectorControl(c, s)
				}
			})
		})
	})
	if !open {
		a.picker, a.selectorMenu = "", ""
		a.dragEffort = false
	}
}

func (a *app) pickerSurface(panel ui.Element, width float32) {
	panel.Column().Width(width).Radius(12).Border(1, edge).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .26)).Clip()
	if a.opts.Frosted && a.opts.Opacity < 100 {
		panel.Material(material.Glass{Tint: popoverBG.Alpha(float32(a.opts.Opacity / 100))})
	} else {
		panel.Background(popoverBG)
	}
}

func (a *app) selectorControl(c *ui.Context, s acp.Selector) {
	a.component(c, "selector", props{"id": s.ID, "role": a.role(s), "count": len(s.Options), "label": selectorLabel(s)}, parts{
		"models": func(w widget) {
			if w.Title == "" {
				w.Title = selectorLabel(s)
			}
			row := ui.Row(c.Key(s.ID)).FillWidth().Height(28).Radius(7).AlignItems(ui.Center).Gap(8).PaddingX(8).Focusable().Label("Choose model").Cursor(ui.CursorPointer).Disabled(a.busy)
			if row.Hovered() || row.FocusVisible() {
				row.Background(wash)
			}
			row.Children(func() {
				a.harnessIcon(c, 14, muted)
				ui.Text(c, w.Title).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(13).FontWeight(500).TextColor(ink)
				glyph(c, "alt-arrow-down").Size(14, 14).TextColor(muted)
			})
			if row.Clicked() {
				a.picker = s.ID
				a.starredOnly = false
				a.query = ""
			}
		},
		"select": func(widget) {
			a.choiceMenu(c.Key(s.ID), s)
		},
		"slider": func(widget) {
			if len(s.Options) > 0 {
				ui.Column(c.Key("reasoning:"+s.ID)).FillWidth().Padding(4, 8).Gap(4).Children(func() { a.effortSlider(c, s) })
			}
		},
	})
}

func (a *app) choiceMenu(c *ui.Context, s acp.Selector) {
	value := selectorLabel(s)
	row := ui.Row(c.Key("trigger")).FillWidth().Height(28).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center).Focusable().Cursor(ui.CursorPointer).Label(s.Name + " " + value).Disabled(a.busy || len(s.Options) == 0)
	open := a.selectorMenu == s.ID && len(s.Options) > 0
	if row.Clicked() {
		open = !open
	}
	if open || row.Hovered() || row.FocusVisible() {
		row.Background(wash)
	}
	row.Children(func() {
		ui.Text(c, s.Name).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(13).TextColor(ink)
		ui.Text(c, value).MaxWidth(120).MaxLines(1).Ellipsis("…").FontSize(13).TextColor(faint)
		glyph(c, "alt-arrow-right").Size(14, 14).TextColor(faint)
	})
	if open {
		a.selectorMenu = s.ID
		ui.PopoverBase(c.Key("choices"), row, &open, func(panel ui.Element) {
			a.pickerSurface(panel.AttachTo(row, ui.AnchorTopRight, ui.AnchorTopLeft).MarginLeft(7), 232)
			panel.Padding(4).Children(func() {
				ui.Scroll(c.Key("options")).FillWidth().Height(float32(min(220, 30*len(s.Options)-2))).Gap(2).Children(func() {
					for _, v := range s.Options {
						label := v.Name
						if label == "" {
							label = v.Value
						}
						item := ui.Row(c.Key(v.Value)).FillWidth().Height(28).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center).Focusable().Cursor(ui.CursorPointer).Label(label).Tooltip(v.Description).Disabled(a.busy)
						if item.Hovered() || item.FocusVisible() {
							item.Background(wash)
						}
						item.Children(func() {
							ui.Text(c, label).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(13).TextColor(ink)
							if s.CurrentValue == v.Value {
								glyph(c, "check").Size(14, 14).TextColor(muted)
							}
						})
						if item.Clicked() && !a.busy {
							open = false
							a.configure(s, v)
						}
					}
				})
			})
		})
	}
	if !open && a.selectorMenu == s.ID {
		a.selectorMenu = ""
	}
}

func pickerRow(c *ui.Context, label, value, tip string, disabled bool) bool {
	row := ui.Row(c).FillWidth().Height(30).Gap(8).PaddingX(7).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).Focusable().Label(label + " " + value).Tooltip(tip).Disabled(disabled)
	if row.Hovered() {
		row.Background(wash)
	}
	row.Children(func() {
		ui.Text(c, label).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").FontSize(13).TextColor(ink)
		if value != "" {
			ui.Text(c, value).MaxWidth(155).MaxLines(1).Ellipsis("…").FontSize(12).TextColor(muted)
		}
	})
	return !disabled && row.Clicked()
}

func (a *app) configure(s acp.Selector, v acp.Choice) {
	id := a.sid
	if id == "" {
		a.picker = ""
		want := selection{Mode: a.defaults.Mode, Model: v.Value}
		if want.Model == a.defaults.Model {
			want.Effort = a.defaults.Effort
		}
		a.createSession(want, func() {
			a.picker = "summary"
			a.rememberChoice(a.sid)
		})
		return
	}
	role := a.role(s)
	remember := role == "model" || role == "effort" || role == "mode"
	if role != "effort" {
		a.picker = "summary"
	}
	if v.Value == s.CurrentValue {
		if remember {
			a.rememberChoice(id)
		}
		return
	}
	a.task(func() error {
		if err := a.h.Configure(id, s, v.Value); err != nil {
			return err
		}
		a.update(func() {
			if s.Legacy != "" {
				for i, item := range a.settings[id] {
					if item.ID == s.ID {
						a.settings[id][i].CurrentValue = v.Value
					}
				}
			}
			if remember {
				a.rememberChoice(id)
			}
			a.hook("config", s.ID+"="+v.Value)
		})
		return nil
	})
}
