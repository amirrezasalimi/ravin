package desktop

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

// Only the foreground chat needs a check. The request identity also guards
// against an old reply arriving after switching away and back to the same tab.
type latestCheck struct {
	compactionOnly bool
	conn           *connection
	key            int
	id, dir        string
	pages          *historyPages
	due            time.Time
	cancel         context.CancelFunc
}

func (a *app) cancelLatest() {
	if q := a.syncLatest; q != nil && q.cancel != nil {
		q.cancel()
	}
	a.syncLatest = nil
}

func (a *app) scheduleLatest() {
	a.cancelLatest()
	if len(a.tabs) == 0 {
		return
	}
	t := &a.tabs[a.current]
	if a.sid == "" || t.kind != "" || t.cold || a.running(a.current) || a.h == nil ||
		acp.Providers[a.key].History == nil || t.pages != nil && !t.pages.loaded {
		return // Cold tabs already fetch the newest page.
	}
	a.syncLatest = &latestCheck{conn: a.connection, key: t.key, id: a.sid, dir: a.cwd, pages: t.pages,
		due: time.Now().Add(180 * time.Millisecond)}
}

func (a *app) currentCheck(q *latestCheck) bool {
	if a.syncLatest != q || a.connection != q.conn || a.sid != q.id || a.cwd != q.dir || !a.focused {
		return false
	}
	t := &a.tabs[a.current]
	return t.key == q.key && t.pages == q.pages && !t.cold
}

func (a *app) syncBlocked() bool {
	return a.busy || a.loading != nil || a.turns != nil || a.tabs[a.current].editing != nil ||
		a.resuming != nil || len(a.permissions) != 0
}

func (a *app) checkLatest(c *ui.Context) {
	q := a.syncLatest
	if q == nil {
		return
	}
	if !a.currentCheck(q) {
		a.cancelLatest()
		return
	}
	if q.cancel != nil || a.syncBlocked() {
		return
	}
	if left := time.Until(q.due); left > 0 {
		c.After(left)
		return
	}
	read := acp.Providers[a.key].History
	ctx, cancel := context.WithCancel(a.ctx)
	q.cancel = cancel
	go func() {
		defer cancel()
		page, err := read(ctx, q.dir, q.id, "")
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if !a.currentCheck(q) {
				return
			}
			a.syncLatest = nil
			if err != nil {
				a.notice, a.noticeUntil = "Couldn’t sync chat: "+err.Error(), time.Now().Add(4*time.Second)
				a.trackCompaction(nil)
				return
			}
			if a.syncBlocked() {
				a.scheduleLatest()
				return
			}
			if q.compactionOnly && !a.hasNewCompaction(page.Events) {
				return // Keep the live turn's timing, usage and activity state.
			}
			a.mergeLatest(page)
			a.trackCompaction(page.Events)
		})
	}()
}

func (a *app) hasNewCompaction(events []acp.Event) bool {
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Compaction == "" {
			continue
		}
		for j := len(a.messages) - 1; j >= 0; j-- {
			m := a.messages[j]
			if m.Compaction != "" {
				return e.MessageID != m.MessageID || e.Compaction != m.Compaction || e.Text != m.Text
			}
		}
		return true
	}
	return false
}

// Only follow an outstanding request or a running record seen in history.
// Switching tabs or losing focus suspends the normal latest-page check.
func (a *app) trackCompaction(events []acp.Event) {
	t := &a.tabs[a.current]
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Compaction == "" {
			continue
		}
		if t.compact != nil && e.At.Before(t.compact.since) {
			break
		}
		if e.Compaction != "running" {
			if t.compact != nil {
				t.compact = nil
				if e.Compaction == "completed" {
					a.queueDo("compacted")
				} else {
					a.queueDo("failed")
				}
			}
			return
		}
		if t.compact == nil {
			t.compact = &compaction{since: e.At, until: time.Now().Add(5 * time.Minute)}
		}
		break
	}
	if t.compact == nil {
		return
	}
	if time.Now().After(t.compact.until) {
		t.compact = nil
		a.queueDo("failed")
		a.problem = "Compaction hasn’t been confirmed. Return to this tab to check again."
		return
	}
	a.scheduleLatest()
	if q := a.syncLatest; q != nil {
		q.due = time.Now().Add(2 * time.Second)
	}
}

func sameValue[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func sameHistoryEvent(a, b acp.Event) bool {
	return a.MessageID == b.MessageID && a.NextID == b.NextID && a.Role == b.Role && a.Compaction == b.Compaction &&
		a.Text == b.Text && a.At.Equal(b.At) && sameValue(a.Tool, b.Tool) && sameValue(a.Generation, b.Generation)
}

func (a *app) mergeLatest(page acp.Page) {
	t := &a.tabs[a.current]
	old, fresh := a.messages, page.Events
	start := 0
	// One message may produce multiple events (thoughts, tools, text).
	// Replace from the first event of the overlapping message, not the last.
	overlap := false
	if page.Older != "" && len(fresh) > 0 && fresh[0].MessageID != "" {
		for i := len(old) - 1; i >= 0; i-- {
			if old[i].MessageID == fresh[0].MessageID {
				start, overlap = i, true
			} else if overlap {
				break
			}
		}
	}
	if slices.EqualFunc(old[start:], fresh, sameHistoryEvent) {
		return
	}
	// The list indexes activity groups by event position. Text changes and
	// appended replies can reuse that index even in a long, expanded chat.
	for i := 0; i < min(len(old)-start, len(fresh)); i++ {
		if activityEvent(old[start+i]) != activityEvent(fresh[i]) {
			t.layout = transcriptLayout{}
			break
		}
	}
	atEnd := t.list == nil || t.list.AtEnd()
	if !overlap && (page.Older != "" || t.pages != nil && (t.pages.older != "" || len(t.pages.ahead) > 0)) {
		// A rewrite or a gap larger than one page needs a new cursor. Keep
		// pagination lazy instead of downloading the missing conversation.
		if t.pages != nil && t.pages.cancel != nil {
			t.pages.cancel()
		}
		ready := t.pages == nil || t.pages.ready
		t.pages = &historyPages{loaded: true, ready: ready, older: page.Older}
		if page.Older != "" {
			t.list, t.activity = nil, nil
		}
	}
	if start == 0 {
		a.messages = fresh
	} else {
		a.messages = slices.Replace(old, start, len(old), fresh...)
	}
	t.messages = a.messages
	if page.Usage.Reported || page.Usage.Estimated {
		if page.Usage.Estimated {
			page.Usage.Model, page.Usage.Size = t.usage.Model, t.usage.Size
		}
		t.usageRevision++
		t.usage = page.Usage
	}
	a.follow = atEnd
	a.notify("history.page", props{"session": a.sid, "count": len(fresh), "replay": true, "older": false})
}
