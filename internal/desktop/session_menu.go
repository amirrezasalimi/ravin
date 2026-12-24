package desktop

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

type sessionSidebar struct {
	hoverSession                 string
	sections                     map[string]string
	sleep                        map[string]int64
	marked                       map[string]bool
	anchor, renaming, renameText string
	renameFocus, renameCancel    bool
	archiveOpen                  bool
	archiveLoading               bool
	archived                     []acp.Session
	dialog, dialogText           string
	targets                      []string
	children                     map[string][]string
}

func isSessionLink(raw string) bool {
	return strings.HasPrefix(raw, "ravin://session/") || strings.HasPrefix(raw, "veyr://session/")
}

func (a *app) followSessionLink() {
	if a.sessionLink == "" || a.tabsLocked() || a.h == nil || a.loading != nil {
		return
	}
	prefix := "ravin://session/" + url.PathEscape(a.key) + "/"
	raw, ok := strings.CutPrefix(strings.Replace(a.sessionLink, "veyr://session/", "ravin://session/", 1), prefix)
	a.sessionLink = ""
	id, err := url.PathUnescape(raw)
	if _, known := a.index[id]; !ok || err != nil || !known || id == "" || !a.caps.Load {
		a.notice, a.noticeUntil = "Session unavailable in this workspace", time.Now().Add(4*time.Second)
		return
	}
	a.preferences, a.page = false, ""
	a.open(id)
}

var sessionIcons = map[string]*mygo.MenuIcon{}

func menuIcon(name string) *mygo.MenuIcon {
	if sessionIcons[name] == nil {
		sessionIcons[name], _ = mygo.NewMenuIconSVG(glyphSVG(name), true)
	}
	return sessionIcons[name]
}

func (a *app) placeSessions(ids []string, section string, pin bool) {
	if a.sections == nil {
		a.sections = map[string]string{}
	}
	for _, id := range ids {
		delete(a.pinned, id)
		delete(a.sections, id)
		delete(a.sleep, id)
		if pin {
			a.pinned[id] = true
		} else if section != "" {
			a.sections[id] = section
		}
	}
	a.sidebarRows = nil
	a.workspaceDirty = true
}

func (a *app) selectRow(id string, mods ui.Modifiers, items []sessionItem) {
	if !a.archiveOpen && mods&(ui.Shift|ui.Super) != 0 {
		if a.marked == nil {
			a.marked = map[string]bool{}
		}
		if mods&ui.Shift != 0 {
			start, end := -1, -1
			for i, row := range items {
				if row.id == a.anchor && a.anchor != "" {
					start = i
				}
				if row.id == id {
					end = i
				}
			}
			if start < 0 {
				start = end
				a.anchor = id
			}
			if mods&ui.Super == 0 {
				a.marked = map[string]bool{}
			}
			for _, row := range items[min(start, end) : max(start, end)+1] {
				if row.id != "" {
					a.marked[row.id] = true
				}
			}
		} else {
			a.anchor = id
			if a.marked[id] {
				delete(a.marked, id)
			} else {
				a.marked[id] = true
			}
		}
		return
	}
	a.anchor = id
	a.marked = nil
	if !a.tabsLocked() && (a.findTab(id) >= 0 || a.caps.Load || a.caps.Resume && acp.Providers[a.key].History != nil) {
		a.page = ""
		a.open(id)
	}
}

func (a *app) beginRename(id string) {
	a.renaming, a.renameText, a.renameFocus, a.renameCancel = id, a.title(id), true, false
}

func (a *app) renameInput(c *ui.Context, id string) {
	field := ui.TextInput(c.Key("rename:"+id), &a.renameText).Label("Session name").Grow(1).MinWidth(0).Height(21).Padding(0).Background(clear).Border(0, clear).FocusRing(false).FontSize(13).TextColor(ink)
	if a.renameFocus {
		field.Focus().SetTextSelection(0, len([]rune(a.renameText)))
		a.renameFocus = false
	}
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyEscape {
			a.renameCancel = true
			return true
		}
		return false
	})
	if a.renameCancel || field.Submitted() || field.FocusLeft() {
		a.renaming = ""
		title := []rune(strings.TrimSpace(a.renameText))
		if !a.renameCancel && len(title) > 0 && string(title) != a.title(id) {
			a.changeSessions("rename", []string{id}, string(title[:min(200, len(title))]))
		}
		c.After(0)
	}
}

func (a *app) sessionMenu(c *ui.Context, m *ui.Menu, id string, data props, items []sessionItem) {
	ids := []string{id}
	if a.marked[id] && len(a.marked) > 1 {
		ids = nil
		for _, r := range items {
			if a.marked[r.id] {
				ids = append(ids, r.id)
			}
		}
	}
	one := len(ids) == 1
	manage := acp.Providers[a.key].Manage != nil
	if one && manage && m.Item("Rename").Icon(menuIcon("pen")).Disabled(a.busy).Chosen() {
		a.beginRename(id)
	}
	if !a.archiveOpen {
		pinned := !slices.ContainsFunc(ids, func(key string) bool { return !a.pinned[key] })
		label := "Pin"
		if pinned {
			label = "Unpin"
		}
		item := m.Item(label).Icon(menuIcon("pin"))
		if one {
			item.Trailing("⇧⌘P")
		}
		if item.Chosen() {
			a.placeSessions(ids, "", !pinned)
		}
	}
	if one {
		m.Submenu("Copy", func(sub *ui.Menu) {
			copyItem := func(label, icon, value string) {
				if sub.Item(label).Icon(menuIcon(icon)).Disabled(value == "").Chosen() {
					c.WriteClipboard(value)
					a.notice, a.noticeUntil = label+" copied", time.Now().Add(2*time.Second)
				}
			}
			copyItem("Path", "folder", a.index[id].Cwd)
			copyItem("Ravin link", "arrow-up-right", "ravin://session/"+url.PathEscape(a.key)+"/"+url.PathEscape(id))
			copyItem("Session ID", "document", id)
		}).Icon(menuIcon("copy"))
	}
	if !a.archiveOpen {
		m.Submenu("Move to", func(sub *ui.Menu) {
			for _, name := range a.sectionNames() {
				here := !slices.ContainsFunc(ids, func(key string) bool { return a.sections[key] != name })
				if sub.Item(name).Icon(menuIcon("folder")).Checked(here).Chosen() {
					if here {
						name = ""
					}
					a.placeSessions(ids, name, false)
				}
			}
			if len(a.sections) > 0 {
				sub.Separator()
			}
			if sub.Item("New section").Icon(menuIcon("plus")).Chosen() {
				a.dialog, a.targets, a.dialogText = "New section", ids, ""
			}
		}).Icon(menuIcon("folder-with-files"))
		a.sleepMenu(m, ids)
	}
	if a.asking && slices.Contains(ids, a.sid) && m.Item("Stop").Icon(menuIcon("stop")).Chosen() {
		a.stop()
	}
	if manage {
		m.Separator()
		label, icon, op := "Archive", "archive-minimalistic", "archive"
		if a.archiveOpen {
			label, icon, op = "Unarchive", "inbox", "restore"
		}
		if m.Item(label).Icon(menuIcon(icon)).Disabled(a.busy).Chosen() {
			a.changeSessions(op, ids, "")
		}
	}
	if manage || a.caps.Delete && a.h != nil {
		if m.Item("Delete").Icon(menuIcon("trash-bin-minimalistic")).Danger().Disabled(a.busy).Chosen() {
			a.askDelete(ids)
		}
	}
	if one {
		a.pluginMenu(c, m, "session", data)
	}
}

func (a *app) sectionNames() []string {
	var names []string
	for _, s := range a.sections {
		if !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	slices.Sort(names)
	return names
}

func (a *app) sleepMenu(m *ui.Menu, ids []string) {
	now := time.Now()
	if !slices.ContainsFunc(ids, func(id string) bool { return a.sleep[id] <= now.Unix() }) {
		if m.Item("Wake").Icon(menuIcon("sun")).Chosen() {
			a.sleepSessions(ids, time.Time{})
		}
		return
	}
	m.Submenu("Sleep", func(sub *ui.Menu) {
		tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 9, 0, 0, 0, now.Location())
		for _, p := range []struct {
			label string
			at    time.Time
		}{{"In an hour", now.Add(time.Hour)}, {"Tomorrow", tomorrow}, {"Next week", tomorrow.AddDate(0, 0, 6)}} {
			if sub.Item(p.label).Trailing(p.at.Format("Mon 15:04")).Chosen() {
				a.sleepSessions(ids, p.at)
			}
		}
		sub.Separator()
		if sub.Item("Custom…").Chosen() {
			a.dialog, a.targets, a.dialogText = "Sleep until", ids, tomorrow.Format(time.DateTime[:16])
		}
	}).Icon(menuIcon("moon"))
}

func (a *app) sleepSessions(ids []string, until time.Time) {
	if a.sleep == nil {
		a.sleep = map[string]int64{}
	}
	for _, id := range ids {
		if until.IsZero() {
			delete(a.sleep, id)
		} else {
			a.sleep[id] = until.Unix()
		}
	}
	a.workspaceDirty = true
	a.sidebarRows = nil
}

func (a *app) askDelete(ids []string) {
	manage, dir := acp.Providers[a.key].Manage, a.cwd
	if manage == nil {
		if a.caps.Delete && a.h != nil {
			a.dialog, a.targets, a.children = "Delete", ids, nil
		}
		return
	}
	children := map[string][]string{}
	a.taskThen(func() error {
		for _, id := range ids {
			rows, err := manage(a.ctx, dir, "children", id, "")
			if err != nil {
				return err
			}
			for _, r := range rows {
				children[id] = append(children[id], r.SessionID)
			}
		}
		return nil
	}, func() { a.dialog, a.targets, a.children = "Delete", ids, children })
}

func (a *app) sessionDialog(c *ui.Context) {
	if a.dialog == "" {
		return
	}
	open := true
	ui.Modal(c.Key("sessions:"+a.dialog), &open, func() {
		ui.Column(c).Width(360).Padding(18).Gap(14).Background(popoverBG).Border(1, edge).Radius(14).Children(func() {
			title, confirm := a.dialog, "Create"
			valid, submit := true, false
			var until time.Time
			if a.dialog == "Delete" {
				title, confirm = "Delete session?", "Delete"
				if len(a.targets) > 1 {
					title = "Delete sessions?"
				}
			}
			ui.Text(c, title).FontSize(16).Bold().TextColor(ink)
			if a.dialog == "Delete" {
				desc := fmt.Sprintf("Delete %d sessions", len(a.targets))
				if len(a.targets) == 1 {
					desc = "Delete “" + a.title(a.targets[0]) + "”"
				}
				also := map[string]bool{}
				for _, ids := range a.children {
					for _, id := range ids {
						if !slices.Contains(a.targets, id) {
							also[id] = true
						}
					}
				}
				if len(also) > 0 {
					desc += fmt.Sprintf(" and %d child session(s)", len(also))
				}
				ui.Text(c, desc+" from "+a.name+"? This can’t be undone.").FillWidth().TextColor(muted)
			} else {
				submit = ui.TextInput(c.Key("name"), &a.dialogText).AutoFocus().FillWidth().Label(title).Submitted()
				valid = strings.TrimSpace(a.dialogText) != ""
				if a.dialog == "Sleep until" {
					confirm = "Sleep"
					until, _ = time.ParseInLocation(time.DateTime[:16], a.dialogText, time.Local)
					valid = until.After(time.Now())
					ui.Text(c, "Local time · YYYY-MM-DD HH:MM").FontSize(12).TextColor(muted)
				}
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if chip(c.Key("cancel"), "Cancel").Clicked() {
					open = false
				}
				b := chip(c.Key("ok"), confirm).Disabled(!valid || a.busy)
				if confirm == "Delete" {
					b.TextColor(danger)
				}
				if (b.Clicked() || submit) && valid && !a.busy {
					open = false
					switch a.dialog {
					case "Delete":
						a.changeSessions("delete", a.targets, "")
					case "Sleep until":
						a.sleepSessions(a.targets, until)
					default:
						a.placeSessions(a.targets, strings.TrimSpace(a.dialogText), false)
					}
				}
			})
		})
	})
	if !open {
		a.dialog = ""
	}
}

func (a *app) changeSessions(op string, ids []string, value string) {
	manage, dir := acp.Providers[a.key].Manage, a.cwd
	h := a.h
	if a.busy || manage == nil && (op != "delete" || !a.caps.Delete || h == nil) {
		return
	}
	children := a.children
	if op == "delete" || op == "archive" {
		for _, id := range ids {
			if a.activeTurns[id] != nil || op == "delete" && slices.ContainsFunc(children[id], func(child string) bool { return a.activeTurns[child] != nil }) {
				a.notice, a.noticeUntil = "Stop the running chat first", time.Now().Add(3*time.Second)
				return
			}
		}
	}
	removed := map[string]bool{}
	var completed []string
	var failure error
	a.taskThen(func() error {
		for _, id := range ids {
			if removed[id] {
				continue
			}
			if manage == nil {
				failure = h.Delete(id)
			} else {
				_, failure = manage(a.ctx, dir, op, id, value)
			}
			if failure != nil {
				break
			}
			done := []string{id}
			if op == "delete" {
				done = append(done, children[id]...)
				for _, key := range done {
					removed[key] = true
				}
			}
			completed = append(completed, done...)
		}
		return nil
	}, func() {
		if op == "archive" || op == "delete" {
			// Close background tabs first, so restoring a cold neighbor only happens once.
			for i := len(a.tabs) - 1; i >= 0; i-- {
				if i != a.current && slices.Contains(completed, a.tabs[i].id) {
					a.closeTab(i)
				}
			}
			if slices.Contains(completed, a.sid) {
				a.closeTab(a.current)
			}
		}
		for _, key := range completed {
			r := a.index[key]
			if op == "rename" {
				if r.SessionID == "" {
					r.SessionID, r.Cwd = key, dir
				}
				r.Title = value
				a.index[key] = r
			}
			change := func(rows []acp.Session) []acp.Session {
				return slices.DeleteFunc(rows, func(row acp.Session) bool { return row.SessionID == key })
			}
			switch op {
			case "rename":
				for _, rows := range [][]acp.Session{a.sessions, a.archived} {
					for i := range rows {
						if rows[i].SessionID == key {
							rows[i].Title = value
						}
					}
				}
			case "restore":
				a.archived = change(a.archived)
				a.sessions = append([]acp.Session{r}, change(a.sessions)...)
			case "archive", "delete":
				a.unlisted = slices.DeleteFunc(a.unlisted, func(id string) bool { return id == key })
				a.sessions = change(a.sessions)
				a.archived = change(a.archived)
				a.placeSessions([]string{key}, "", false)
				if op == "delete" {
					delete(a.index, key)
				}
			}
			delete(a.marked, key)
		}
		a.sidebarRows = nil
		if failure != nil {
			a.problem = failure.Error()
		}
	})
}

func (a *app) toggleArchive() {
	a.sidebarRows = nil
	a.marked = nil
	if a.archiveOpen {
		a.archiveOpen = false
		return
	}
	dir, scope, manage := a.cwd, a.scope, acp.Providers[a.key].Manage
	if manage == nil || a.archiveLoading {
		return
	}
	// Sidebar navigation must not change the selected turn's busy state or permissions.
	conn, request := a.connection, a.scopeRequest
	a.archiveLoading = true
	go func() {
		rows, err := manage(a.ctx, dir, "archived", "", scope)
		a.update(func() {
			conn.archiveLoading = false
			if conn != a.connection || request != a.scopeRequest || scope != a.scope {
				return
			}
			if err != nil {
				a.notice, a.noticeUntil = err.Error(), time.Now().Add(5*time.Second)
				return
			}
			a.archived, a.archiveOpen, a.sidebarRows, a.marked = rows, true, nil, nil
			if a.index == nil {
				a.index = map[string]acp.Session{}
			}
			for _, r := range rows {
				a.index[r.SessionID] = r
			}
		})
	}()
}

func (a *app) sessionCard(c *ui.Context, title, row ui.Element, r acp.Session) {
	ui.TooltipBase(c.Key("card:"+r.SessionID), title, func(tip ui.Element) {
		tip.AttachTo(row, ui.AnchorEnd, ui.AnchorStart).MarginStart(10).Width(284).Padding(12).Radius(12).Background(popoverBG).Border(1, edge).Children(func() {
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Text(c, a.title(r.SessionID)).FillWidth().MaxLines(3).FontSize(14).TextColor(ink)
				line := func(icon, label string) {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						glyph(c, icon).Size(12, 12).TextColor(faint)
						ui.Text(c, label).Grow(1).MinWidth(0).MaxLines(1).FontSize(12).TextColor(muted)
					})
				}
				if age := elapsed(r.UpdatedAt); age != "" {
					if age == "now" {
						age = "Just now"
					} else {
						age += " ago"
					}
					line("clock-circle", age)
				}
				if turn := a.activeTurns[r.SessionID]; turn != nil {
					state := "Working"
					if a.awaitingApproval(turn) {
						state = "Waiting for approval"
					}
					line("side-chat", state)
				}
				line("laptop", a.device+" · "+a.name)
				project := "No project"
				if r.Cwd != "" {
					project = filepath.Base(r.Cwd)
				}
				line("folder", project)
				if r.Cwd == a.cwd && a.ref != "" && a.ref != "No ref" {
					line("git-branch", a.ref)
				}
				if t := a.sleep[r.SessionID]; t > time.Now().Unix() {
					line("moon", time.Unix(t, 0).Format("Mon, Jan 2 · 15:04"))
				}
			})
		})
	})
}
