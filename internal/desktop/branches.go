package desktop

import (
	"fmt"

	"ravin/internal/acp"
)

// Commit the transcript only after a successful replay. A failed refresh must
// leave both the current conversation and its unsent draft available.
func (a *app) selectSession(id string, events []acp.Event) {
	a.bindSession(id)
	a.tabs[a.current].editing = nil
	a.tabs[a.current].pages = nil
	a.tabs[a.current].activity = nil
	a.tabs[a.current].layout = transcriptLayout{}
	a.tabs[a.current].list = nil
	a.picker = ""
	a.history = false
	a.turns = nil
	a.problem = ""
	a.messages = nil
	a.follow = true
	a.hook("session", id)
	if len(events) > 0 {
		a.refreshUsage(nil, true)
	}
	for _, e := range events {
		a.receive(e)
	}
}

func (a *app) open(id string) {
	if _, ok := a.filterEvent("navigate", id); !ok {
		return
	}
	if id == "" {
		a.newTab()
		return
	}
	if i := a.findTab(id); i >= 0 {
		a.activate(i)
		return
	}
	dir := a.index[id].Cwd
	if dir == "" {
		dir = a.cwd
	}
	if a.caps.Resume && acp.Providers[a.key].History != nil {
		a.visit(id)
		a.startHistory()
		return
	}
	pending := &chatTab{id: id, dir: dir, draft: a.retryDrafts[id]}
	a.loading = pending
	a.task(func() error {
		rows, err := a.h.Load(id, dir)
		a.update(func() {
			a.loading = nil
			if err == nil {
				a.visit(id)
				a.draft = pending.draft
				delete(a.retryDrafts, id)
				a.selectSession(id, rows)
			} else if pending.draft != "" {
				if a.retryDrafts == nil {
					a.retryDrafts = map[string]string{}
				}
				a.retryDrafts[id] = pending.draft
			} else {
				delete(a.retryDrafts, id)
			}
		})
		return err
	})
}

func (a *app) replay(id string) error {
	dir := a.cwd
	if r := a.index[id]; r.Cwd != "" {
		dir = r.Cwd
	}
	rows, err := a.h.Load(id, dir)
	if err != nil {
		return err
	}
	a.update(func() {
		a.selectSession(id, rows)
	})
	return nil
}

func (a *app) refresh() {
	id := a.sid
	if p := a.tabs[a.current].pages; p != nil && p.failure == "" && p.resumeError == "" {
		a.startHistory()
		a.task(func() error {
			if err := a.list(); err != nil {
				return err
			}
			a.update(func() { a.hook("refresh", id) })
			return nil
		})
		return
	}
	reload := id != "" && !a.history && a.caps.Load
	a.task(func() error {
		if reload {
			if err := a.replay(id); err != nil {
				return err
			}
		}
		if err := a.list(); err != nil {
			return err
		}
		a.update(func() { a.hook("refresh", id) })
		return nil
	})
}

func (a *app) chooseTurn() {
	a.tabs[a.current].editing = nil
	if a.turns != nil {
		a.turns = nil
		return
	}
	id := a.sid
	a.task(func() error {
		rows, err := a.editor.Turns(id)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return fmt.Errorf("no editable text prompts in this session")
		}
		a.update(func() { a.turns = rows })
		return nil
	})
}

func previousPrompt(events []acp.Event) int {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Role == "You" {
			return i
		}
	}
	return -1
}

func (a *app) regenerate(i int) {
	if a.busy || i < 0 || i >= len(a.messages) {
		return
	}
	if _, ok := a.filterEvent("regenerate", a.messages[i].MessageID); !ok {
		return
	}
	if j := previousPrompt(a.messages[:i+1]); j >= 0 {
		m := a.messages[j]
		a.fork(&m, a.laterMatches(j), m.Text)
		return
	}
	// A long response can fill multiple pages. Search behind the viewport
	// without changing the scroll position or inserting rows into the list.
	const missing = "No earlier text prompt found for this response."
	p := a.tabs[a.current].pages
	if p == nil {
		a.problem = missing
		return
	}
	for _, events := range p.ahead {
		if j := previousPrompt(events); j >= 0 {
			m := events[j]
			a.fork(&m, 0, m.Text)
			return
		}
	}
	cursor, dir, id := p.older, a.cwd, a.sid
	read := acp.Providers[a.key].History
	var prompt acp.Event
	a.taskThen(func() error {
		seen := map[string]bool{}
		for cursor != "" && !seen[cursor] {
			seen[cursor] = true
			page, err := read(a.ctx, dir, id, cursor)
			if err != nil {
				return err
			}
			if j := previousPrompt(page.Events); j >= 0 {
				prompt = page.Events[j]
				return nil
			}
			cursor = page.Older
		}
		return fmt.Errorf(missing)
	}, func() { a.fork(&prompt, 0, prompt.Text) })
}

func (a *app) laterMatches(i int) int {
	m := a.messages[i]
	skip := 0
	if m.MessageID == "" {
		for _, later := range a.messages[i+1:] {
			if later.Role == m.Role && later.Text == m.Text {
				skip++
			}
		}
	}
	return skip
}

func (a *app) branchAt(i int, edit bool) {
	if a.busy || i < 0 || i >= len(a.messages) {
		return
	}
	m := a.messages[i]
	skip := a.laterMatches(i)
	if edit {
		a.problem = ""
		key := i
		if p := a.tabs[a.current].pages; p != nil {
			key += p.base
		}
		a.tabs[a.current].editing = &inlineEdit{key: key, message: m, text: m.Text, skip: skip, focus: true}
		return
	}
	a.fork(&m, skip, "")
}

func (a *app) fork(m *acp.Event, skip int, replacement string) {
	if a.busy || a.sid == "" {
		return
	}
	parent, dir, editor, h := a.sid, a.cwd, a.editor, a.h
	if _, ok := a.filterEvent("beforeFork", parent); !ok {
		return
	}
	history := acp.Providers[a.key].History
	paged := a.caps.Resume && history != nil
	want := a.liveSelection(parent)
	var id string
	var page acp.Page
	var rows []acp.Event
	a.taskThen(func() error {
		var err error
		if m == nil {
			id, err = h.Fork(parent, dir)
		} else {
			id, err = editor.ForkMessage(parent, *m, replacement != "", skip)
		}
		if err != nil {
			return err
		}
		if paged {
			page, err = history(a.ctx, dir, id, "")
			if err == nil {
				err = h.Resume(id, dir)
			}
		} else if a.caps.Load {
			rows, err = h.Load(id, dir)
		}
		if err != nil {
			return fmt.Errorf("branch %s created but not opened: %w", id, err)
		}
		return nil
	}, func() {
		if a.parents == nil {
			a.parents = map[string]string{}
		}
		a.parents[id] = parent
		a.busy = true
		a.applySelection(a.connection, id, want, func(err error) {
			a.busy = false
			if err != nil {
				a.problem = fmt.Sprintf("Branch %s created: %v", id, err)
				return
			}
			if m == nil {
				a.visit(id)
			}
			t := &a.tabs[a.current]
			if p := t.pages; p != nil && p.cancel != nil {
				p.cancel()
			}
			*t = chatTab{key: t.key, dir: dir, choice: a.liveSelection(id), chips: t.chips, files: t.files, selectionStart: t.selectionStart, selectionEnd: t.selectionEnd}
			a.selectSession(id, rows)
			if paged {
				t.pages = &historyPages{loaded: true, ready: true, older: page.Older}
				t.usage = page.Usage
				a.messages = page.Events
			}
			a.hook("fork", id)
			if replacement != "" && replacement == m.Text {
				// The recorded prompt already includes the Lua prompt transform.
				a.sendPrompt(replacement)
			} else if replacement != "" {
				a.submit(replacement, false)
			} else {
				a.task(a.list)
			}
		})
	})
}
