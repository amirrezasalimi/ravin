package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

func (a *app) harnessIcon(c *ui.Context, size float32, color ui.Color) {
	name := a.lua.Adapters[a.key].Icon
	if name == "" {
		name = "monitor"
	}
	glyph(c, name).Size(size*.8, size).TextColor(color)
}

func (a *app) badge(c *ui.Context, dir string, size float32) {
	if dir == "" {
		dir = a.cwd
	}
	initial := strings.ToUpper(string([]rune(filepath.Base(dir))[0]))
	colors := []string{"#e45c75", "#9775ce", "#447cc4", "#b0703f", "#398d7d"}
	hash := 0
	for _, r := range dir {
		hash = (hash*31 + int(r)) % len(colors)
	}
	ui.Row(c).Size(size, size).Center().Radius(4).Background(ui.Hex(colors[hash])).Children(func() {
		ui.Text(c, initial).Bold().FontSize(11).TextColor(ui.Hex("#ffffff"))
	})
}

func elapsed(stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return ""
	}
	d := time.Since(t)
	if d < time.Minute {
		return "now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func (a *app) sidebar(c *ui.Context) {
	ui.Column(c).Fill().Background(frost).Radius(12).Border(1, edge).Padding(7, 8, 8).Children(func() {
		a.component(c, "sidebar", nil, parts{
			"settings": func(widget) {
				a.settingsNav(c)
			},
			"new": func(widget) {
				if nav(c, "plus", "New chat", false) {
					a.page = ""
					a.newTab()
				}
			},
			"search": func(widget) {
				if nav(c, "search", "Search", a.searching) {
					a.searching = !a.searching
					a.filter = ""
				}
				if a.searching {
					if ui.TextInput(c.Key("search"), &a.filter).AutoFocus().Placeholder("Search chats").FillWidth().Submitted() && isSessionLink(a.filter) {
						a.sessionLink = a.filter
						a.searching, a.filter = false, ""
					}
				}
			},
			"pullRequests": func(widget) {
				if nav(c, "pull-request", "Pull requests", a.page == "Pull requests") {
					a.page = "Pull requests"
				}
			},
			"pages": func(widget) {
				for _, name := range a.lua.Pages {
					if nav(c.Key(name), "grid", name, a.page == name) {
						a.page = name
					}
				}
			},
			"extensions": func(widget) { a.panel(c, "sidebar") },
			"sessions":   func(widget) { a.sessionList(c) },
			"source":     func(widget) { a.surface(c, "projectPicker", nil, func() { a.sourcePicker(c) }) },
			"account": func(widget) {
				ui.Row(c).AlignItems(ui.Center).Gap(6).PaddingLeft(6).Children(func() {
					ui.Row(c).Size(20, 20).Background(ui.RGB(147, 112, 221)).Radius(10)
					ui.Text(c, "Local").Bold().TextColor(ink).FontSize(13).Grow(1)
					a.updateButton(c)
					if action(c, "gear", "Settings", false) {
						a.preferences = !a.preferences
					}
				})
			},
		})
	})
}

type sessionItem struct{ id, label, group string }

func (a *app) sessionItems(query string) []sessionItem {
	if a.sidebarRows != nil && query == a.sidebarQuery {
		return a.sidebarRows
	}
	items := make([]sessionItem, 0, len(a.sessions)+3)
	rows := a.sessions
	if a.archiveOpen {
		rows = a.archived
	}
	groups := map[string][]sessionItem{}
	for _, r := range rows {
		id := r.SessionID
		if query != "" && !strings.Contains(strings.ToLower(a.title(id)+" "+r.Cwd), query) {
			continue
		}
		group := "Activity"
		switch {
		case a.archiveOpen:
			group = "Archived"
		case a.sleep[id] > time.Now().Unix():
			group = "Sleeping"
		case a.pinned[id]:
			group = "Pinned"
		case a.sections[id] != "":
			group = ":" + a.sections[id]
		}
		groups[group] = append(groups[group], sessionItem{id: id})
	}
	order := []string{"Pinned"}
	for _, name := range a.sectionNames() {
		order = append(order, ":"+name)
	}
	order = append(order, "Activity", "Sleeping")
	if a.archiveOpen {
		order = []string{"Archived"}
	}
	for _, title := range order {
		if len(groups[title]) == 0 && title != "Activity" && title != "Archived" {
			continue
		}
		items = append(items, sessionItem{label: strings.TrimPrefix(title, ":"), group: title})
		items = append(items, groups[title]...)
		if len(groups[title]) == 0 && len(groups) == 0 {
			msg := "No chats yet"
			if a.archiveOpen {
				msg = "No archived chats"
			}
			if query != "" {
				msg = "No matches"
			}
			items = append(items, sessionItem{label: msg})
		}
	}
	a.sidebarQuery, a.sidebarRows = query, items
	return items
}

func (a *app) sessionList(c *ui.Context) {
	a.hoverSession = ""
	query := strings.ToLower(a.filter)
	for id, stamp := range a.sleep {
		if left := time.Until(time.Unix(stamp, 0)); left > 0 {
			c.After(left)
		} else {
			delete(a.sleep, id)
			a.sidebarRows = nil
			a.workspaceDirty = true
		}
	}
	if query != a.sidebarQuery {
		a.marked = nil
	}
	items := a.sessionItems(query)
	jumps := map[string]int{}
	if !a.archiveOpen && !a.palette && !a.terminalFocused && a.dialog == "" {
		for _, item := range items {
			if item.id == "" {
				continue
			}
			n := len(jumps) + 1
			jumps[item.id] = n
			if c.Shortcut(ui.Super, ui.Key1+ui.Key(n-1)) {
				a.selectRow(item.id, 0, items)
			}
			if n == 9 {
				break
			}
		}
	}
	manage := acp.Providers[a.key].Manage != nil
	ui.List(c.Key(fmt.Sprintf("sessions:%s:%s:%s:%t", a.key, a.scope, query, a.archiveOpen)), nil, len(items)).ItemKey(func(i int) any { return items[i] }).Rows(func(rowInfo ui.ListRow) {
		c, i := rowInfo.Context, rowInfo.Index
		id := items[i].id
		if id == "" {
			label := items[i].label
			if label == "No chats yet" && a.busy {
				label = "Loading sessions…"
			}
			ui.Row(c.Key("heading")).Height(27).FillWidth().AlignItems(ui.Center).PaddingX(7).Children(func() {
				ui.Text(c, label).FontSize(11).Bold().TextColor(faint).Grow(1)
				if manage && i == 0 {
					icon, tip := "archive-minimalistic", "Show archived sessions"
					if a.archiveOpen {
						icon, tip = "prev", "Back to activity"
					}
					if iconAction(c, icon, tip, a.busy, 22, 14) {
						a.toggleArchive()
					}
				}
			})
			return
		}
		r := a.index[id]
		name, pin := a.title(id), a.pinned[id]
		data := props{"id": id, "title": name, "cwd": r.Cwd, "pinned": pin, "active": a.sid == id}
		row := ui.Row(c.Key(id)).Height(30).MarginBottom(2).AlignItems(ui.Center).PaddingX(7).Gap(7).Radius(8)
		if row.Hovered() && !a.archiveOpen {
			a.hoverSession = id
		}
		row.PopoverMenu(func(m *ui.Menu) { a.sessionMenu(c, m, id, data, items) })
		row.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
		selected := a.sid
		if a.loading != nil {
			selected = a.loading.id
		}
		active := selected == id && a.page == ""
		if active && len(a.marked) == 0 || a.marked[id] {
			row.Background(glass)
		} else if row.Hovered() {
			row.Background(wash)
		}
		row.Children(func() {
			b := ui.Row(c.Key("open")).Grow(1).MinWidth(0).Height(30).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(name)
			b.Children(func() {
				ui.Row(c).Size(16, 16).Center().Children(func() {
					color := muted.Alpha(.63)
					if selected == id && a.page == "" {
						color = ink.Alpha(.8)
					}
					if a.sid == id && a.asking {
						if len(a.permissions) > 0 {
							glyph(c, "side-chat").Size(14, 14).TextColor(ink)
						} else {
							ui.Spinner(c).Size(13, 13)
						}
					} else {
						a.harnessIcon(c, 14, color)
					}
				})
				if a.renaming == id {
					a.renameInput(c, id)
					return
				}
				a.surface(c, "sessionRow", data, func() {
					a.badge(c, r.Cwd, 16)
					color := muted
					if active || a.marked[id] {
						color = ink
					}
					fadingTitle(c, name, color)
				})
			})
			ui.Row(c).Width(23).AlignItems(ui.Center).Justify(ui.End).Children(func() {
				if n := jumps[id]; n > 0 && c.Modifiers() == ui.Super {
					ui.Text(c, fmt.Sprintf("⌘%d", n)).FontSize(11).TextColor(muted).MaxLines(1)
				} else if row.Hovered() && manage && a.renaming != id {
					icon, label, op := "archive-minimalistic", "Archive", "archive"
					if a.archiveOpen {
						icon, label, op = "inbox", "Unarchive", "restore"
					}
					if iconAction(c, icon, label, a.busy, 22, 14) {
						a.changeSessions(op, []string{id}, "")
					}
				} else {
					ui.Text(c, elapsed(r.UpdatedAt)).FontSize(11).TextColor(faint).MaxLines(1)
				}
			})
			if a.renaming != id {
				a.sessionCard(c, b, row, r)
				if b.DoubleClicked() && c.Modifiers()&(ui.Super|ui.Shift) == 0 && manage {
					a.beginRename(id)
				} else if b.Clicked() {
					a.selectRow(id, c.Modifiers(), items)
				}
			}
		})
	}).Grow(1).MinHeight(0).FillWidth().MarginTop(15).MarginBottom(8)
}
