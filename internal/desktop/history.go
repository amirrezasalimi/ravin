package desktop

import (
	"context"
	"slices"
	"time"

	"ravin/internal/acp"
)

// Page requests belong to a tab, not the current selection. The pointer
// survives tab slice growth and distinguishes refreshes of the same session.
type historyPages struct {
	ahead                               [][]acp.Event
	older, failure, resumeError, queued string
	loaded, ready, fetching             bool
	base                                int
	activityKeys                        map[int]int
	cancel                              context.CancelFunc
}

func (a *app) startHistory() {
	tab := &a.tabs[a.current]
	p := &historyPages{}
	if old := tab.pages; old != nil {
		if old.cancel != nil {
			old.cancel()
		}
		p.ready = old.ready
		p.base = old.base
	}
	tab.pages = p
	a.fetchHistory(p)
}

func (a *app) fetchHistory(p *historyPages) {
	if p.fetching || p.loaded && p.older == "" {
		return
	}
	conn, id, dir, cursor := a.connection, a.sid, a.cwd, p.older
	read := acp.Providers[conn.key].History
	ctx, cancel := context.WithCancel(a.ctx)
	p.cancel, p.fetching, p.failure = cancel, true, ""
	go func() {
		defer cancel()
		page, err := read(ctx, dir, id, cursor)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(350 * time.Millisecond):
				page, err = read(ctx, dir, id, cursor)
			}
		}
		a.update(func() {
			if !slices.ContainsFunc(conn.tabs, func(t chatTab) bool { return t.pages == p }) {
				return
			}
			p.cancel, p.fetching = nil, false
			if err != nil {
				p.failure = err.Error()
				if !p.loaded {
					p.queued = ""
				}
				return
			}
			if conn == a.connection {
				a.notify("history.page", props{"session": id, "count": len(page.Events), "replay": true, "older": p.loaded})
			}
			if p.loaded {
				p.ahead = append(p.ahead, page.Events)
				p.older = page.Older
				return
			}
			for i := range conn.tabs {
				tab := &conn.tabs[i]
				if tab.pages != p {
					continue
				}
				current := i == conn.current
				tab.editing = nil
				tab.activity, tab.list = nil, nil
				tab.messages = page.Events
				if tab.usageRevision == 0 || !tab.usage.Reported {
					tab.usage = page.Usage
				}
				if current && conn == a.connection {
					a.follow = true
				}
				p.base = 0
				tab.layout = transcriptLayout{}
				if current {
					conn.messages = tab.messages
				}
				p.older, p.loaded = page.Older, true
				if current && conn == a.connection {
					a.trackCompaction(page.Events)
				}
				return
			}
		})
	}()
}

// Keep two pages decoded ahead of the viewport. Only insert them when
// needed, so idle tabs don't lay out or download an entire conversation.
func (a *app) bufferHistory(p *historyPages) {
	tab := &a.tabs[a.current]
	if len(p.ahead) > 0 {
		near := len(a.messages) == 0
		if tab.list != nil {
			first, last := tab.list.Visible()
			near = last < 0 || first == 0 || first <= 5 && !tab.list.AtEnd()
		}
		if near {
			events := p.ahead[0]
			p.ahead[0] = nil
			p.ahead = p.ahead[1:]
			if len(events) > 0 {
				// A group crossing the page boundary grows at its front. Preserve
				// the existing list anchor and disclosure identity as it grows.
				if len(a.messages) > 0 && activityEvent(a.messages[0]) && activityEvent(events[len(events)-1]) {
					n := 1
					for n < len(events) && activityEvent(events[len(events)-n-1]) {
						n++
					}
					if p.activityKeys == nil {
						p.activityKeys = map[int]int{}
					}
					key := p.rowKey(p.base)
					delete(p.activityKeys, p.base)
					p.activityKeys[p.base-n] = key
				}
				p.base -= len(events)
				a.messages = append(events, a.messages...)
				tab.messages = a.messages
				tab.layout = transcriptLayout{}
			}
		}
	}
	if len(p.ahead) < 2 && p.failure == "" && p.older != "" {
		a.fetchHistory(p)
	}
}

func (p *historyPages) rowKey(index int) int {
	if p != nil {
		if key, ok := p.activityKeys[index]; ok {
			return key
		}
	}
	return index
}

// Only warm the selected tab. If the user clicks through several chats
// during a cold resume, skip intermediate tabs instead of queuing RPCs.
func (a *app) prepareHistory(p *historyPages) {
	if p.loaded {
		a.bufferHistory(p)
	}
	if p.queued != a.tabs[a.current].promptText(a.draft) {
		p.queued = ""
	}
	if a.busy {
		p.queued = ""
		return
	}
	if p.ready {
		if p.loaded && p.queued != "" {
			p.queued = ""
			a.send()
		}
		return
	}
	if a.h == nil || a.disconnected() || a.resuming != nil || p.resumeError != "" {
		return
	}
	conn, id, dir := a.connection, a.sid, a.cwd
	want := a.tabs[a.current].choice
	conn.resuming = p
	go func() {
		err := conn.h.Resume(id, dir)
		a.update(func() {
			if err != nil {
				conn.resuming = nil
				p.resumeError = err.Error()
				p.queued = ""
				return
			}
			a.applySelection(conn, id, want, func(err error) {
				conn.resuming = nil
				p.ready = true
				if conn == a.connection && id == a.sid && !a.modelReady() {
					p.queued = ""
					return
				}
				if err != nil {
					p.queued = ""
					if conn == a.connection && id == a.sid {
						a.problem = err.Error()
					}
				}
				if conn == a.connection {
					if i := a.findTab(id); i >= 0 && a.tabs[i].pages == p {
						a.tabs[i].choice = a.liveSelection(id)
						a.workspaceDirty = true
					}
				}
			})
		})
	}()
}
