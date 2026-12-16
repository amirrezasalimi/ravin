package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

func (a *app) modelList(c *ui.Context, s acp.Selector) {
	placeholder := "Search " + a.name + " models…"
	if a.starredOnly {
		placeholder = "Search starred models…"
	}
	a.component(c, "modelPicker", props{"starred": a.starredOnly, "query": a.query, "count": len(s.Options)}, parts{
		"tabs": func(widget) {
			ui.Row(c.Key("tabs")).FillWidth().Height(40).PaddingX(4).Gap(2).AlignItems(ui.Center).Background(ink.Alpha(.025)).Children(func() {
				for _, star := range []bool{true, false} {
					label := a.name
					if star {
						label = "Starred models"
					}
					active := a.starredOnly == star
					tab := ui.Row(c.Key(label)).Size(32, 32).Center().Radius(6).Label(label).Tooltip(label).Focusable().Cursor(ui.CursorPointer)
					color := faint
					if tab.Hovered() {
						tab.Background(wash)
					}
					if active || tab.Hovered() {
						color = muted
					}
					tab.Children(func() {
						if star {
							icon := "star"
							if active {
								icon = "star-bold"
							}
							glyph(c, icon).Size(16, 16).TextColor(color)
						} else {
							a.harnessIcon(c, 16, color)
						}
						if active {
							ui.Row(c).Absolute().Left(8).Bottom(-4).Size(16, 2).Radius(1).Background(c.Theme().Accent)
						}
					})
					if tab.Clicked() && !active {
						a.starredOnly = star
						a.query = ""
					}
				}
			})
			ui.Row(c).FillWidth().Height(1).Background(edge)
		},
		"search": func(widget) {
			ui.Row(c).FillWidth().Height(36).PaddingX(12).Gap(8).AlignItems(ui.Center).Children(func() {
				glyph(c, "search").Size(14, 14).TextColor(faint)
				ui.TextInput(c.Key(placeholder), &a.query).AutoFocus().Label(placeholder).Placeholder(placeholder).PlaceholderColor(faint).Grow(1).MinWidth(0).FontSize(13).TextColor(ink).Background(clear).Border(0, clear).Padding(0).FocusRing(false)
			})
			ui.Row(c).FillWidth().Height(1).Background(edge)
		},
		"models": func(widget) {
			query := strings.ToLower(strings.TrimSpace(a.query))
			var matches []int
			for i, v := range s.Options {
				if a.starredOnly && !a.favorites[a.key+"/"+v.Value] {
					continue
				}
				if query == "" || strings.Contains(strings.ToLower(v.Name+" "+v.Value), query) {
					matches = append(matches, i)
				}
			}
			height := min(220, 30*len(matches))
			if len(matches) == 0 {
				height = 72
			}
			ui.Column(c).Height(float32(height + 8)).FillWidth().Padding(4).Children(func() {
				if len(matches) == 0 {
					label := "No matching models"
					if query == "" && a.starredOnly {
						label = "Star a model to find it here"
					}
					ui.Text(c, label).FillWidth().TextAlign(ui.Center).MarginTop(26).FontSize(13).TextColor(muted)
					return
				}
				ui.List(c.Key(placeholder+":"+query), nil, len(matches)).ItemKey(func(i int) any { return s.Options[matches[i]].Value }).Rows(func(r ui.ListRow) {
					a.modelRow(r.Context, s, s.Options[matches[r.Index]])
				}).Fill()
			})
		},
	})
}

func (a *app) modelRow(c *ui.Context, s acp.Selector, v acp.Choice) {
	key := a.key + "/" + v.Value
	name := v.Name
	if name == "" {
		name = v.Value
	}
	row := ui.Row(c.Key(key)).FillWidth().Height(28).MarginBottom(2).Radius(7).PaddingX(8).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(wash)
	}
	row.Children(func() {
		pick := ui.Row(c.Key("pick")).Grow(1).MinWidth(0).Height(28).AlignItems(ui.Center).Gap(8).Label(name).Tooltip(v.Value).Focusable().Cursor(ui.CursorPointer).Disabled(a.busy)
		pick.Children(func() {
			a.component(c, "modelRow", props{"id": v.Value, "name": name, "selected": s.CurrentValue == v.Value, "starred": a.favorites[key]}, parts{
				"mark": func(widget) { ui.Row(c).Size(18, 18).Center().Children(func() { a.harnessIcon(c, 14, muted) }) },
				"name": func(w widget) {
					if w.Title == "" {
						w.Title = name
					}
					ui.Text(c, w.Title).FontSize(13).FontWeight(500).TextColor(ink).MaxLines(1).MinWidth(0).Shrink(1).Ellipsis("…")
				},
				"provider": func(w widget) { ui.Text(c, w.Title).FontSize(12).TextColor(faint).MaxWidth(94).MaxLines(1) },
			})
		})
		if pick.Clicked() && !a.busy {
			a.configure(s, v)
		}
		star := a.favorites[key]
		if row.Hovered() || star {
			icon, label := "star", "Star model"
			if star {
				icon, label = "star-bold", "Unstar model"
			}
			if iconAction(c, icon, label, false, 22, 14) {
				if a.favorites == nil {
					a.favorites = map[string]bool{}
				}
				if star {
					delete(a.favorites, key)
				} else {
					a.favorites[key] = true
				}
				a.saveAt = c.Now().Add(300 * time.Millisecond)
			}
		} else if s.CurrentValue == v.Value {
			glyph(c, "check").Size(14, 14).TextColor(muted)
		}
	})
}
