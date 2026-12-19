package desktop

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

// Leaves are ordinary workspace chats. Use their stable keys, never a slice
// index or a pointer into tabs: both change on reorder and append.
type chatGroup struct {
	root  *chatSplit
	focus int
}

type chatSplit struct {
	key           int
	first, second *chatSplit
	vertical      bool
	percent       float32
}

type draggedSession string
type draggedPane int

func (n *chatSplit) count() int {
	if n.first == nil {
		return 1
	}
	return n.first.count() + n.second.count()
}

func (n *chatSplit) leaf(key int) *chatSplit {
	if n.first == nil {
		if n.key == key {
			return n
		}
		return nil
	}
	if leaf := n.first.leaf(key); leaf != nil {
		return leaf
	}
	return n.second.leaf(key)
}

func (n *chatSplit) without(key int) *chatSplit {
	if n.first == nil {
		if n.key == key {
			return nil
		}
		return n
	}
	n.first, n.second = n.first.without(key), n.second.without(key)
	if n.first == nil {
		return n.second
	}
	if n.second == nil {
		return n.first
	}
	return n
}

func (a *app) chatIndex(key int) int {
	for i := range a.tabs {
		if a.tabs[i].key == key {
			return i
		}
	}
	return -1
}

func (a *app) detachChat(i int) {
	g := a.tabs[i].group
	if g == nil {
		return
	}
	a.workspaceDirty = true
	a.tabs[i].group = nil
	g.root = g.root.without(a.tabs[i].key)
	if g.root.first == nil {
		a.tabs[a.chatIndex(g.root.key)].group = nil
	} else if g.focus == a.tabs[i].key {
		n := g.root
		for n.first != nil {
			n = n.first
		}
		g.focus = n.key
	}
}

func (a *app) openSide(side, id string) {
	stack := a.panelSet().side(side)
	if stack.active == nil {
		stack.visible = false
	}
	a.splitChat(a.tabs[a.current].key, side, id, -1)
}

func (a *app) splitChat(target int, side, id string, key int) {
	at := a.chatIndex(target)
	if at < 0 || a.tabsLocked() || a.tabs[at].kind != "" {
		return
	}
	i := a.chatIndex(key)
	if key < 0 && id != "" {
		i = a.findTab(id)
	}
	if i == at || i >= 0 && a.tabs[i].kind != "" {
		return
	}
	g := a.tabs[at].group
	if g != nil && g.root.count() >= 6 && (i < 0 || a.tabs[i].group != g) {
		a.notice, a.noticeUntil = "A tab can hold up to six chats", time.Now().Add(3*time.Second)
		return
	}
	if i < 0 {
		if key >= 0 {
			return
		}
		dir := a.tabs[at].dir
		if id != "" {
			if _, ok := a.filterEvent("navigate", id); !ok {
				return
			}
			if path := a.index[id].Cwd; path != "" {
				dir = path
			}
		}
		a.serial++
		i = len(a.tabs)
		a.tabs = append(a.tabs, chatTab{key: a.serial, id: id, dir: dir, cold: id != "", draft: a.retryDrafts[id]})
		a.takeDraft(&a.tabs[i])
		a.hook("tab.open", fmt.Sprint(a.serial))
	}
	a.detachChat(i)
	key = a.tabs[i].key
	g = a.tabs[at].group
	if g == nil {
		g = &chatGroup{root: &chatSplit{key: target}}
		a.tabs[at].group = g
	}
	leaf := g.root.leaf(target)
	first, second := &chatSplit{key: target}, &chatSplit{key: key}
	if side == "left" || side == "top" {
		first, second = second, first
	}
	*leaf = chatSplit{first: first, second: second, percent: 50, vertical: side == "top" || side == "bottom"}
	a.tabs[i].group, g.focus = g, key
	a.workspaceDirty = true
	a.page, a.preferences = "", false
	a.activate(i)
	a.focusPrompt = true
}

// Defer tree edits until both branches have finished building this frame.
func (a *app) chatDrop(c *ui.Context, box ui.Element, target int, side string) {
	if a.tabsLocked() {
		return
	}
	session, over := ui.DragOver[draggedSession](box)
	s, drop := ui.Drop[draggedSession](box)
	if drop {
		session = s
	}
	tab, tabOver := ui.DragOver[draggedTab](box)
	t, tabDrop := ui.Drop[draggedTab](box)
	if tabDrop {
		tab = t
	}
	if pane, ok := ui.DragOver[draggedPane](box); ok {
		tab, tabOver = draggedTab(pane), true
	}
	if pane, ok := ui.Drop[draggedPane](box); ok {
		tab, tabDrop = draggedTab(pane), true
	}
	if !over && !drop && !tabOver && !tabDrop {
		return
	}
	key := -1
	if tabOver || tabDrop {
		key = int(tab)
		if key == target {
			return
		}
	} else if i := a.findTab(string(session)); i >= 0 && a.tabs[i].key == target {
		return
	}
	if side == "" {
		x, y, _ := box.PointerPosition()
		r := box.Bounds()
		x, y = x/max(1, r.W), y/max(1, r.H)
		switch min(x, 1-x, y, 1-y) {
		case x:
			side = "left"
		case y:
			side = "top"
		case 1 - y:
			side = "bottom"
		default:
			side = "right"
		}
	}
	accent := c.Theme().Accent
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if side == "left" || side == "right" {
			r.W /= 2
			if side == "right" {
				r.X += r.W
			}
		} else {
			r.H /= 2
			if side == "bottom" {
				r.Y += r.H
			}
		}
		r.X += 4
		r.Y += 4
		r.W -= 8
		r.H -= 8
		p.Fill(r, accent.Alpha(.22), 10)
	})
	if drop || tabDrop {
		a.splitChange = func() { a.splitChat(target, side, string(session), key) }
		c.After(0)
	}
}

func (a *app) splitView(c *ui.Context, n *chatSplit) {
	if n.first != nil {
		split := ui.SplitPercent
		if n.vertical {
			split = ui.SplitVerticalPercent
		}
		if split(c.Key(n), &n.percent, func() { a.splitView(c, n.first) }, func() { a.splitView(c, n.second) }).SplitGap(4).SplitReset(50).SplitLimits(ui.SplitLimits{FirstMin: 150, SecondMin: 150}).Fill().Changed() {
			a.workspaceDirty = true
		}
		return
	}
	i := a.chatIndex(n.key)
	if i < 0 {
		return
	}
	// Zeron inset.active/inactive: focus changes the fill, not the outline.
	focused := i == a.current
	fill, outline := ink.Alpha(.035), ui.RGBA(255, 255, 255, .04)
	if focused {
		fill = ink.Alpha(.06)
	}
	if a.opts.Light {
		fill, outline = canvas.Alpha(.55), ui.RGBA(0, 0, 0, .09)
		if focused {
			fill = canvas.Alpha(.85)
		}
	}
	// MyGo's Selected state paints the accent over the pane's custom fill.
	box := ui.Column(c.Key(fmt.Sprintf("chat:%d", n.key))).Fill().MinWidth(0).MinHeight(0).Clip().Padding(8, 12, 7).Background(fill).Radius(12).Border(1, outline)
	if box.PressedInside() && !a.tabsLocked() && !focused {
		a.splitChange = func() { a.activate(i) }
		c.After(0)
	}
	a.chatDrop(c, box, n.key, "")
	a.panelDrop(c, box, "")
	a.zoom.target(box, &a.tabs[i].zoom)
	box.Children(func() {
		zoomContent(c, a.tabs[i].zoom, func() { a.chatPane(c, i) })
		a.chatHandle(c, box, i)
	})
}

func (a *app) chatHandle(c *ui.Context, box ui.Element, i int) {
	_, y, inside := box.PointerPosition()
	t := a.tabs[i]
	w := min(158, max(40, box.Bounds().W-12))
	handle := ui.Row(c.Key("handle")).Absolute().Top(3).Left((box.Bounds().W-w)/2).Size(w, 26).Center().Gap(5).Radius(9).ZIndex(5)
	if (!inside || y > 35) && !handle.Dragging() || a.tabsLocked() {
		handle.Size(0, 0)
		return
	}
	handle.Background(glass).PaddingX(6).Cursor(ui.CursorPointer).Drag(draggedPane(t.key)).Label("Move chat").Tooltip("Drag to move chat")
	handle.Children(func() {
		a.badge(c, t.dir, 16)
		fadingTitle(c, a.title(t.id), ink)
		a.zoomReset(c, &a.tabs[i].zoom)
		if t.group != nil && iconAction(c, "close", "Remove from split", false, 18, 12) {
			a.splitChange = func() {
				a.detachChat(i)
			}
			c.After(0)
		}
	})
}

func (a *app) visibleChats() []int {
	var indices []int
	seen := map[*chatGroup]bool{}
	for i, t := range a.tabs {
		if g := t.group; g != nil {
			if seen[g] {
				continue
			}
			seen[g] = true
			i = a.chatIndex(g.focus)
		}
		indices = append(indices, i)
	}
	return indices
}

func (t chatTab) face() int {
	if t.group != nil {
		return t.group.focus
	}
	return t.key
}

func (a *app) moveChatTab(from, to int) {
	if from == to || a.tabsLocked() {
		return
	}
	if a.tabs[from].group == nil && a.tabs[to].group == nil {
		a.moveTab(from, to)
		return
	}
	order := a.visibleChats()
	start, end := slices.Index(order, from), slices.Index(order, to)
	if start < 0 || end < 0 {
		return
	}
	order = slices.Delete(order, start, start+1)
	order = slices.Insert(order, end, from)
	rank := map[int]int{}
	for pos, i := range order {
		rank[a.tabs[i].key] = pos
	}
	active := a.tabs[a.current].key
	slices.SortStableFunc(a.tabs, func(x, y chatTab) int { return rank[x.face()] - rank[y.face()] })
	a.current = a.chatIndex(active)
	a.workspaceDirty = true
}

func (a *app) closeChatTab(i int) {
	a.closeChatKeys([]int{a.tabs[i].face()}, nil)
}

func (a *app) closeChatKeys(keys []int, before func()) {
	conn := a.connection
	close := func() {
		if a.connection != conn || a.tabsLocked() {
			return
		}
		if before != nil {
			before()
		}
		for _, key := range keys {
			if i := a.chatIndex(key); i >= 0 {
				a.finishCloseChatTab(i)
			}
		}
	}
	for _, t := range a.tabs {
		if (slices.Contains(keys, t.key) || slices.Contains(keys, t.face())) && t.panels.busyTerminal() {
			a.confirmTerminal("Close", close)
			return
		}
	}
	close()
}

func (a *app) finishCloseChatTab(i int) {
	if a.tabsLocked() {
		return
	}
	if a.tabs[i].group == nil {
		a.finishCloseTab(i)
		return
	}
	face := a.tabs[i].face()
	var keys []int
	for j, t := range a.tabs {
		if t.face() != face {
			continue
		}
		if t.panels.dirty() || a.running(j) {
			a.notice, a.noticeUntil = "Finish the prompt and save file edits before closing this tab", time.Now().Add(4*time.Second)
			return
		}
		keys = append(keys, t.key)
	}
	// Remove inactive members first so closing never starts a history
	// load on a chat which is about to disappear.
	for _, key := range keys {
		if key != face {
			a.removeTab(a.chatIndex(key))
		}
	}
	a.finishCloseTab(a.chatIndex(face))
}

func (a *app) tabBadge(c *ui.Context, t chatTab) {
	if t.group == nil {
		a.badge(c, t.dir, 20)
		return
	}
	dirs := []string{t.dir}
	for _, other := range a.tabs {
		if other.group == t.group && other.key != t.key && len(dirs) < 3 {
			dirs = append(dirs, other.dir)
		}
	}
	offsets := []float32{0, 6, 10}
	angles := []float32{-3, 3, 7}
	ui.Row(c).Size(20+offsets[len(dirs)-1], 20).Children(func() {
		for i := len(dirs) - 1; i >= 0; i-- {
			ui.Row(c.Key(i)).Absolute().Left(offsets[i]).Size(20, 20).Radius(4).Rotate(angles[i]).Background(canvas).Children(func() { a.badge(c, dirs[i], 20) })
		}
	})
}

// Only the focused pane owns ACP commands. Inactive panes use the same
// transcript and composer against their own draft, permissions and list.
func (a *app) chatPane(c *ui.Context, i int) {
	if i != a.current {
		current, dir, p, busy := a.current, a.cwd, a.presentation, a.busy
		follow, focus, picker, latest := a.follow, a.focusPrompt, a.picker, a.syncLatest
		a.switchState(i)
		a.cwd, a.follow, a.focusPrompt, a.picker, a.syncLatest = a.tabs[i].dir, false, false, "", nil
		a.passiveChat = true
		if a.tabs[i].cold && a.h != nil && a.caps.Resume && acp.Providers[a.key].History != nil {
			a.warmTab()
		}
		if frame, err := a.frame(a.lua, a.windowWidth); err == nil {
			a.presentation = frame
		}
		defer func() {
			if _, err := a.lua.Run(`ravin.end_pane()`, "pane", ""); err != nil {
				a.scriptError = err.Error()
			}
			a.passiveChat = false
			a.switchState(current)
			a.cwd, a.presentation, a.busy = dir, p, busy
			a.follow, a.focusPrompt, a.picker, a.syncLatest = follow, focus, picker, latest
		}()
	}
	screen := "conversation"
	if a.sid == "" {
		screen = "home"
	}
	a.surface(c, screen, nil, func() { a.content(c) })
}
