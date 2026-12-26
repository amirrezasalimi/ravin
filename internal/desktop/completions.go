package desktop

import (
	"context"
	"io/fs"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ravin/internal/acp"

	"github.com/egoist/mygo/ui"
)

var scopes = [...]string{"All", "Files", "Chats", "Attachments"}

type completion struct {
	label, detail, side, icon, text string
	section                         int
	run                             func()
}

type commandMenu struct {
	fileQuery                      string
	fileCount, fileHits, fileScope int
	filtered                       []completion
	draft, query                   string
	from, to, caret, index, scope  int
	at, open, dismissed, reveal    bool
	matches                        []completion
	counts                         [4]int
	dir                            string
	files                          []completion
	cancel                         context.CancelFunc
	hover                          int
}

func completionToken(text string, caret int) (int, int, string, bool) {
	r := []rune(text)
	if caret < 1 || caret > len(r) {
		return 0, 0, "", false
	}
	word := func(ch rune) bool {
		return unicode.IsLetter(ch) || unicode.IsNumber(ch) || strings.ContainsRune("._:-", ch)
	}
	starts := func(i int) bool { return i == 0 || unicode.IsSpace(r[i-1]) || strings.ContainsRune("([{>", r[i-1]) }
	i := caret - 1
	for i >= 0 && word(r[i]) {
		i--
	}
	slash := i >= 0 && r[i] == '/' && starts(i)
	if !slash {
		for i >= 0 && (word(r[i]) || r[i] == '/') {
			i--
		}
	}
	if i < 0 || !starts(i) || (!slash && r[i] != '@') || strings.Count(string(r[:i]), "```")%2 != 0 {
		return 0, 0, "", false
	}
	end := caret
	for end < len(r) && (word(r[end]) || !slash && r[end] == '/') {
		end++
	}
	return i, end, string(r[i:caret]), true
}

// Index names only, once per open launcher. Never follow directory symlinks.
func (m *commandMenu) loadFiles(a *app) {
	if m.dir == a.cwd || a.update == nil || a.cwd == "" {
		return
	}
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	m.cancel, m.dir, m.files = cancel, a.cwd, nil
	dir := a.cwd
	go func() {
		var rows []completion
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil || len(rows) >= 30000 {
				return fs.SkipAll
			}
			if err != nil || path == dir {
				return nil
			}
			name := d.Name()
			if d.IsDir() && (name == ".git" || name == "node_modules" || name == ".cache" || name == "target" || name == ".venv") {
				return fs.SkipDir
			}
			rel, _ := filepath.Rel(dir, path)
			folder := filepath.Dir(rel)
			if folder == "." {
				folder = ""
			}
			icon := documentIcon(name)
			if d.IsDir() {
				icon = "folder"
				rel += "/"
			}
			if strings.ContainsAny(rel, "\r\n\"") {
				return nil
			}
			if strings.ContainsAny(rel, " \t") {
				rel = `"` + rel + `"`
			}
			rows = append(rows, completion{label: name, detail: folder, icon: icon, text: "@" + rel, section: 1})
			return nil
		})
		if ctx.Err() == nil {
			a.update(func() {
				if ctx.Err() == nil {
					m.files = rows
					m.cancel = nil
					cancel()
				}
			})
		}
	}()
}

func (m *commandMenu) mentions(a *app, add func(completion)) {
	for _, s := range a.sessions {
		if s.SessionID == a.sid || s.SessionID == "" {
			continue
		}
		title := a.title(s.SessionID)
		project := ""
		if s.Cwd != "" {
			project = filepath.Base(s.Cwd)
		}
		link := "ravin://session/" + url.PathEscape(a.key) + "/" + url.PathEscape(s.SessionID)
		add(completion{section: 2, label: title, detail: project, side: elapsed(s.UpdatedAt), icon: "side-chat", text: `@"` + strings.ReplaceAll(strings.Join(strings.Fields(title), " "), `"`, `'`) + `" (` + link + ")"})
	}
	tab := &a.tabs[a.current]
	for _, key := range tab.files.active {
		if f := tab.files.items[key]; f != nil {
			kind := "File"
			if strings.HasPrefix(key, "[Image") {
				kind = "Image"
			} else if f.Text != "" {
				kind = "Text"
			}
			add(completion{section: 3, label: f.Name, detail: kind, icon: documentIcon(f.Name), text: key})
		}
	}
	for _, ch := range tab.chips {
		if ch.Mention != "" {
			continue
		}
		if ch.Who != "" {
			add(completion{section: 3, label: quoteExcerpt(ch.Note, 48), detail: ch.Who, icon: "chat-round-line", text: `@"` + quoteExcerpt(ch.Note, 48) + `"`})
		} else {
			add(completion{section: 3, label: filepath.Base(ch.Path), detail: "File", icon: documentIcon(ch.Path), text: "@" + ch.Path})
		}
	}
}

func (a *app) slashItems(standalone bool, add func(completion)) {
	taken := map[string]bool{}
	for _, cmd := range a.commands[a.sid] {
		if a.harnessCommand("/"+cmd.Name) != nil {
			continue
		}
		taken[cmd.Name] = true
		label := "/" + cmd.Name
		if cmd.Input != nil {
			label += "  " + cmd.Input.Hint
		}
		add(completion{label: label, detail: cmd.Description, icon: "command", text: "/" + cmd.Name})
	}
	if standalone {
		if acp.Providers[a.key].AccountCommands {
			for _, cmd := range []struct{ name, detail string }{{"/login", "Connect a model provider"}, {"/logout", "Remove a saved provider login"}} {
				add(completion{label: cmd.name, detail: cmd.detail, icon: "command", run: a.accountCommand(cmd.name)})
			}
		}
		for _, name := range []string{"reload", "compact"} {
			if run := a.harnessCommand("/" + name); run != nil {
				detail := "Reload agent resources across projects"
				if name == "compact" {
					detail = "Summarize this chat to free context"
				}
				add(completion{label: "/" + name, detail: detail, icon: "command", run: run})
			}
		}
	}
	for _, name := range a.lua.Commands {
		slug := "/:" + strings.ReplaceAll(name, " ", "-")
		item := completion{label: slug, detail: name, icon: "command", text: slug}
		if standalone && !a.busy {
			item.run = func() { a.runExtension(nil, props{"command": name}) }
			item.text = ""
		}
		add(item)
	}
	local := func(name, detail string, run func()) {
		for taken[name] {
			name = "ravin:" + name
		}
		add(completion{label: "/" + name, detail: "Ravin: " + detail, icon: "command", run: run})
	}
	local("model", "choose agent, model and reasoning", func() {
		if a.sid == "" && a.h != nil && !a.busy {
			a.startSession(true)
		} else {
			a.picker = "summary"
		}
	})
	local("new", "start a new conversation", a.newTab)
	local("resume", "search and open conversations", func() { a.hidden, a.searching, a.filter = false, true, "" })
	local("settings", "open settings", func() { a.preferences = true })
	if acp.Providers[a.key].Extensions != nil {
		local("extensions", "browse extensions", func() { a.section = "Extensions"; a.preferences = true })
	}
	if a.sid != "" {
		local("files", "open project files", func() { a.openDocument("right", a.cwd) })
		local("terminal", "open a terminal", func() { _ = a.showDock(terminalDock, "right") })
		if acp.Providers[a.key].Manage != nil {
			local("rename", "rename this conversation", func() { a.hidden, a.filter, a.sidebarReveal = false, "", a.sid; a.beginRename(a.sid) })
		}
		local("stop", "stop the active run", a.stop)
	}
}

func (m *commandMenu) collect(a *app) {
	if m.at {
		m.loadFiles(a)
	}
	m.matches = m.matches[:0]
	m.counts = [4]int{}
	q := strings.ToLower(m.query[1:])
	var groups [4][]completion
	if m.at {
		if m.fileQuery != m.query || m.fileScope != m.scope || m.fileCount != len(m.files) {
			m.fileQuery, m.fileScope, m.fileCount = m.query, m.scope, len(m.files)
			m.filtered = nil
			m.fileHits = 0
			var buckets [4][]completion
			limit := 200
			if m.scope == 0 {
				limit = 6
			}
			for _, r := range m.files {
				name := strings.ToLower(r.label)
				bucket := 0
				switch {
				case q == "" && r.detail != "":
					bucket = 3
				case q == "" || name == q:
				case strings.HasPrefix(name, q):
					bucket = 1
				case strings.Contains(name, q):
					bucket = 2
				case strings.Contains(strings.ToLower(r.text), q):
					bucket = 3
				default:
					continue
				}
				m.fileHits++
				if len(buckets[bucket]) < limit {
					buckets[bucket] = append(buckets[bucket], r)
				}
			}
			for _, b := range buckets {
				m.filtered = append(m.filtered, b[:min(limit-len(m.filtered), len(b))]...)
			}
		}
		m.counts[0], m.counts[1] = m.fileHits, m.fileHits
		if m.scope <= 1 {
			m.matches = append(m.matches, m.filtered...)
		}
	}
	add := func(r completion) {
		if q != "" && !strings.Contains(strings.ToLower(r.label), q) && !strings.Contains(strings.ToLower(r.detail), q) && !strings.Contains(strings.ToLower(r.text), q) {
			return
		}
		m.counts[r.section]++
		if r.section != 0 {
			m.counts[0]++
		}
		if m.scope == 0 || m.scope == r.section {
			groups[r.section] = append(groups[r.section], r)
		}
	}
	if m.at {
		m.mentions(a, add)
	} else {
		a.slashItems(m.from == 0 && m.to == utf8.RuneCountInString(m.draft), add)
	}
	for _, rows := range groups {
		rank := func(r completion) int {
			name := strings.ToLower(strings.TrimPrefix(r.label, "/"))
			switch {
			case q != "" && name == q:
				return 0
			case q != "" && strings.HasPrefix(name, q):
				return 1
			case strings.Contains(name, q):
				return 2
			}
			return 4
		}
		slices.SortStableFunc(rows, func(x, y completion) int { return rank(x) - rank(y) })
		limit := 200
		if m.at && m.scope == 0 {
			limit = 6
		}
		m.matches = append(m.matches, rows[:min(limit, len(rows))]...)
	}
	m.index = min(m.index, max(0, len(m.matches)-1))
}

func (m *commandMenu) choose(a *app, item completion, set func(string)) {
	m.dismissed, m.open = true, false
	r := []rune(m.draft)
	insert := item.text
	if item.section == 3 && strings.HasPrefix(insert, "[@") {
		insert = a.tabs[a.current].selectionLabel(insert)
	}
	if item.run == nil && item.section != 3 && insert != "" && !strings.HasPrefix(insert, "/:") {
		insert = a.tabs[a.current].inlineLabel(item)
	}
	if insert != "" && (m.to == len(r) || !unicode.IsSpace(r[m.to])) {
		insert += " "
	}
	text := string(r[:m.from]) + insert + string(r[m.to:])
	set(text)
	a.draft = text
	a.workspaceDirty = true
	if item.run != nil {
		item.run()
		return
	}
	tab := &a.tabs[a.current]
	tab.selectionStart = m.from + utf8.RuneCountInString(insert)
	tab.selectionEnd = tab.selectionStart
	tab.restoreCaret = true
}

func (m *commandMenu) handle(a *app, k ui.TextKey) bool {
	if !m.open || m.dismissed || k.Text() != m.draft {
		return false
	}
	if m.at && k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift) {
		step := 1
		if k.Mods != 0 {
			step = 3
		}
		m.scope = (m.scope + step) % 4
		m.index = 0
		m.reveal = true
		return true
	}
	if k.Mods != 0 {
		return false
	}
	n := len(m.matches)
	switch k.Key {
	case ui.KeyEscape:
		m.dismissed = true
	case ui.KeyUp, ui.KeyDown:
		if n > 0 {
			step := 1
			if k.Key == ui.KeyUp {
				step = n - 1
			}
			m.index = (m.index + step) % n
			m.reveal = true
		}
	case ui.KeyTab, ui.KeyEnter:
		if n == 0 {
			return k.Key == ui.KeyTab
		}
		item := m.matches[m.index]
		if k.Key == ui.KeyEnter && !m.at && item.text == m.draft {
			return false
		}
		m.choose(a, item, k.SetText)
	default:
		return false
	}
	return true
}
