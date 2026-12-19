package desktop

import (
	"fmt"
	"path/filepath"
	"slices"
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
	side := ui.Column(c).Fill().Background(frost).Radius(12).Border(1, edge).Padding(7, 8, 8)
	side.Children(func() {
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
			"pages": func(widget) {
				for _, name := range a.lua.Pages {
					if nav(c.Key(name), "grid", name, a.page == name) {
						a.page = name
					}
				}
			},
			"extensions": func(widget) { a.panel(c, "sidebar") },
			"sessions":   func(widget) { a.sessionList(c, side) },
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

type sessionItem struct{ id, label, project string }

func (a *app) sessionItems(query string) []sessionItem {
	now := time.Now().Unix()
	grouped := a.opts.GroupProjects && a.scope == "" && !a.archiveOpen
	if a.sidebarRows != nil && grouped == a.sidebarGrouped && query == a.sidebarQuery && (a.sidebarWake == 0 || now < a.sidebarWake) {
		return a.sidebarRows
	}
	a.sidebarGrouped = grouped
	if !grouped {
		a.sidebarProject = ""
	}
	// Only scan sleepers when the index changes or the next alarm fires.
	a.sidebarWake = 0
	for id, stamp := range a.sleep {
		if stamp <= now {
			delete(a.sleep, id)
			a.workspaceDirty = true
		} else if a.sidebarWake == 0 || stamp < a.sidebarWake {
			a.sidebarWake = stamp
		}
	}
	rows := a.sessions
	if a.archiveOpen {
		rows = a.archived
	}
	// Fold titles and paths once per search, not once per keystroke.
	if query == "" || a.sidebarRows == nil {
		a.sidebarSearch = nil
	}
	if query != "" && a.sidebarSearch == nil {
		a.sidebarSearch = make([]string, len(rows))
		for i, r := range rows {
			a.sidebarSearch[i] = strings.ToLower(a.title(r.SessionID) + " " + r.Cwd)
		}
	}
	// The common ungrouped view needs only one compact index in ACP order.
	if !grouped && query == "" && len(rows) > 0 && (a.archiveOpen || len(a.sleep)+len(a.pinned)+len(a.sections) == 0) {
		title := "Activity"
		if a.archiveOpen {
			title = "Archived"
		}
		items := make([]sessionItem, len(rows)+1)
		items[0] = sessionItem{label: title}
		for i := range rows {
			items[i+1].id = rows[i].SessionID
		}
		a.sidebarQuery, a.sidebarRows = query, items
		return items
	}
	groups := map[string][]string{}
	var sections []string
	count := 0
	for i, r := range rows {
		id := r.SessionID
		if query != "" && !strings.Contains(a.sidebarSearch[i], query) {
			continue
		}
		group := "Activity"
		switch {
		case grouped:
			// ACP lists newest first. Keep that order for projects and chats.
			group = r.Cwd
			if group == "" {
				group = a.launchDir
				if group == "" {
					group = a.cwd
				}
			}
			if a.sidebarProject != "" && group != a.sidebarProject || a.sidebarProject == "" && len(groups[group]) == 5 {
				continue
			}
			if len(groups[group]) == 0 {
				sections = append(sections, group)
			}
		case a.archiveOpen:
			group = "Archived"
		case a.sleep[id] > now:
			group = "Sleeping"
		case a.pinned[id]:
			group = "Pinned"
		case a.sections[id] != "":
			group = ":" + a.sections[id]
			if len(groups[group]) == 0 {
				sections = append(sections, group)
			}
		}
		groups[group] = append(groups[group], id)
		count++
	}
	var order []string
	switch {
	case grouped:
		order = sections
	case a.archiveOpen:
		order = []string{"Archived"}
	default:
		slices.Sort(sections)
		order = append([]string{"Pinned"}, sections...)
		order = append(order, "Activity", "Sleeping")
	}
	items := make([]sessionItem, 0, count+len(order)+1)
	if grouped {
		if a.sidebarProject != "" && len(order) == 0 {
			order = []string{a.sidebarProject}
		}
		items = append(items, sessionItem{label: "Projects"})
	}
	for _, title := range order {
		if len(groups[title]) == 0 && title != "Activity" && title != "Archived" {
			continue
		}
		header := sessionItem{label: title}
		if grouped {
			header.project, header.label = title, filepath.Base(title)
		}
		items = append(items, header)
		for _, id := range groups[title] {
			items = append(items, sessionItem{id: id, project: header.project})
		}
	}
	if len(groups) == 0 {
		msg := "No chats yet"
		if a.archiveOpen {
			msg = "No archived chats"
		}
		if query != "" {
			msg = "No matches"
		}
		items = append(items, sessionItem{label: msg})
	}
	a.sidebarQuery, a.sidebarRows = query, items
	return items
}

func (a *app) sessionList(c *ui.Context, side ui.Element) {
	a.hoverSession = ""
	query := strings.ToLower(a.filter)
	if query != a.sidebarQuery {
		a.marked = nil
	}
	items := a.sessionItems(query)
	if a.sidebarWake != 0 {
		c.After(max(0, time.Until(time.Unix(a.sidebarWake, 0))))
	}
	var jumps [9]int
	jumpCount := 0
	if !a.archiveOpen && !a.palette && !a.terminalFocused && a.dialog == "" {
		for i, item := range items {
			if item.id == "" {
				continue
			}
			jumps[jumpCount] = i
			if c.Shortcut(ui.Super, ui.Key1+ui.Key(jumpCount)) {
				a.selectRow(item.id, 0, items)
			}
			jumpCount++
			if jumpCount == len(jumps) {
				break
			}
		}
	}
	manage := acp.Providers[a.key].Manage != nil
	custom := slices.Contains(a.lua.Custom, "sessionRow")
	grouped := a.sidebarGrouped
	key := fmt.Sprintf("sessions:%s:%s:%s:%t:%t", a.key, a.scope, query, a.archiveOpen, grouped)
	project := a.sidebarProject
	focus := func(dir string) {
		a.sidebarProject, a.sidebarRows = dir, nil
		a.marked, a.anchor = nil, ""
	}
	hover := ui.Local(side, "hover-project", func() string { return "" })
	var hovered string
	list := ui.Local(side, "sessions", func() ui.ListState { return ui.ListState{} })
	detail := ui.Local(side, "project-sessions", func() ui.ListState { return ui.ListState{} })
	lastKey := ui.Local(side, "sessions-key", func() string { return "" })
	if *lastKey != key {
		*lastKey, *list = key, ui.ListState{KeepOffset: true}
		*detail = ui.ListState{KeepOffset: true}
	}
	if project != "" {
		list = detail
	}
	if id := a.sidebarReveal; id != "" {
		a.sidebarReveal = ""
		if !a.archiveOpen && query == "" && a.sid == id {
			for i, item := range items {
				if item.id == id {
					list.ScrollIntoView(i)
					break
				}
			}
		}
	}
	viewKey := key
	if grouped {
		// Keep the viewport mounted while typing in search.
		viewKey = "projects:" + a.key + ":" + project
	}
	view := ui.List(c.Key(viewKey), list, len(items))
	if grouped {
		// Animate the viewport rather than each recycled row during scrolling.
		y := float32(-18)
		if project != "" {
			y = 18
		}
		view.Transition(ui.ElementTransition{Duration: 420 * time.Millisecond, ExitDuration: 170 * time.Millisecond, Colors: true, Enter: &ui.Motion{Y: y}, Exit: &ui.Motion{Y: y}})
	}
	view.ItemKey(func(i int) any {
		if id := items[i].id; id != "" {
			return id
		}
		return items[i]
	}).Rows(func(rowInfo ui.ListRow) {
		c, i := rowInfo.Context, rowInfo.Index
		id, dir := items[i].id, items[i].project
		if dir != "" && rowInfo.Hovered() {
			hovered = dir
		}
		if id == "" && dir != "" {
			ui.Row(c.Key("project")).Height(34).FillWidth().AlignItems(ui.Center).PaddingX(7).Gap(6).Children(func() {
				a.badge(c, dir, 16)
				title := ui.Row(c.Key("title")).Grow(1).MinWidth(0).Height(30).AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Label(items[i].label).Tooltip(dir)
				title.Children(func() { ui.Text(c, items[i].label).Bold().FontSize(12).TextColor(ink).Grow(1).MinWidth(0).MaxLines(1) })
				if title.Clicked() {
					if project == "" {
						*detail = ui.ListState{KeepOffset: true}
						focus(dir)
					} else {
						focus("")
					}
				}
				if *hover == dir && iconAction(c, "plus", "New chat in "+items[i].label, a.tabsLocked(), 22, 14) {
					a.page, a.preferences = "", false
					a.visitIn("", dir)
				}
			})
			return
		}
		if id == "" {
			label := strings.TrimPrefix(items[i].label, ":")
			if label == "No chats yet" && a.busy {
				label = "Loading sessions…"
			}
			ui.Row(c.Key("heading")).Height(27).FillWidth().AlignItems(ui.Center).PaddingX(7).Children(func() {
				if i == 0 && project != "" {
					back := ui.Row(c.Key("back")).Height(22).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).Focusable().Label("Back to all projects")
					if back.Hovered() {
						back.Background(wash)
					}
					back.Children(func() {
						glyph(c, "prev").Size(14, 14).MarginX(4).TextColor(muted)
						ui.Text(c, "All projects").FontSize(11).Bold().TextColor(muted).MarginRight(5)
					})
					if back.Clicked() {
						focus("")
					}
					ui.Row(c).Grow(1)
				} else {
					ui.Text(c, label).FontSize(11).Bold().TextColor(faint).Grow(1)
				}
				if i == 0 && a.scope == "" && !a.archiveOpen {
					icon, tip := "folder-tree", "Group by project"
					if grouped {
						icon, tip = "list", "Show activity list"
					}
					if iconAction(c, icon, tip, false, 22, 14) {
						a.opts.GroupProjects = !grouped
						a.marked, a.anchor = nil, ""
					}
				}
				if manage && i == 0 {
					icon, tip := "archive-minimalistic", "Show archived sessions"
					if a.archiveOpen {
						icon, tip = "prev", "Back to activity"
					}
					if iconAction(c, icon, tip, a.archiveLoading, 22, 14) {
						a.toggleArchive()
					}
				}
			})
			return
		}
		r := a.index[id]
		name := a.title(id)
		data := func() props {
			return props{"id": id, "title": name, "cwd": r.Cwd, "pinned": a.pinned[id], "active": a.sid == id}
		}
		row := ui.Row(c.Key(id)).Height(30).MarginBottom(2).AlignItems(ui.Center).PaddingX(7).Gap(7).Radius(8)
		if row.Hovered() && !a.archiveOpen {
			a.hoverSession = id
		}
		row.PopoverMenu(func(m *ui.Menu) { a.sessionMenu(c, m, id, data(), items) })
		// Highlight immediately: animating every row crossing the pointer
		// keeps the entire workspace repainting during and after scrolling.
		selected := a.sid
		if a.loading != nil {
			selected = a.loading.id
		}
		active := selected == id && a.page == ""
		tabStyle(row, active && len(a.marked) == 0 || a.marked[id], a.opts.Light)
		row.Children(func() {
			b := ui.Row(c.Key("open")).Grow(1).MinWidth(0).Height(30).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(name)
			if !a.archiveOpen && !a.tabsLocked() && a.renaming != id {
				b.Drag(draggedSession(id))
			}
			b.Children(func() {
				ui.Row(c).Size(16, 16).Center().Children(func() {
					color := muted.Alpha(.63)
					if selected == id && a.page == "" {
						color = ink.Alpha(.8)
					}
					if turn := a.activeTurns[id]; turn != nil {
						if a.awaitingApproval(turn) {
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
				draw := func() {
					if !grouped {
						a.badge(c, r.Cwd, 16)
					}
					color := muted
					if active || a.marked[id] {
						color = ink
					}
					fadingTitle(c, name, color)
				}
				if custom {
					a.surface(c, "sessionRow", data(), draw)
				} else {
					draw()
				}
			})
			ui.Row(c).Width(23).AlignItems(ui.Center).Justify(ui.End).Children(func() {
				jump := -1
				if c.Modifiers() == ui.Super {
					jump = slices.Index(jumps[:jumpCount], i)
				}
				if jump >= 0 {
					ui.Text(c, fmt.Sprintf("⌘%d", jump+1)).FontSize(11).TextColor(muted).MaxLines(1)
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
	// Headers are built before the session rows that can reveal their action.
	if *hover != hovered {
		*hover = hovered
		c.Invalidate()
	}
}
