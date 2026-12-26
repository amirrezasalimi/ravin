package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

type chatTab struct {
	zoom                         int
	group                        *chatGroup
	panels                       *panelSet
	compact                      *compaction
	summaries                    map[string]*summaryState
	selectionStart, selectionEnd int
	restoreCaret                 bool
	chips                        []draftChip
	files                        draftFiles
	kind, ref                    string
	data                         json.RawMessage
	editing                      *inlineEdit
	cold                         bool
	choice                       selection
	usage                        acp.Usage
	usageRevision                int
	usageOpen                    bool
	pages                        *historyPages
	layout                       transcriptLayout
	list                         *ui.ListState
	activity                     map[int]*activityState
	dir                          string
	key                          int
	id, draft                    string
	messages                     []acp.Event
	permissions                  []acp.Event
	access                       accessState
	asking                       bool
	problem                      string
	promptProblem                string
}
type workspace struct {
	grantDrafts                                map[string][]string
	notice                                     string
	report                                     *noticeReport
	noticeUntil                                time.Time
	focusPrompt                                bool
	inMarkdownRenderer                         bool
	paletteIndex                               int
	paletteEnter, paletteFocus                 bool
	windowHeight                               float32
	focused                                    bool
	reducedMotion                              bool
	palette                                    bool
	commandFilter                              string
	saved                                      savedWorkspace
	workspaceDirty, explicitDir                bool
	sideWidth, fileWidth                       float32
	sideDragged                                bool
	effort                                     float64
	dragEffort                                 bool
	launchDir, projectQuery                    string
	scopeRequest                               uint64
	sourceOpen, providerOpen, projectOpen      bool
	opts                                       preferences
	more, workOpen                             bool
	work                                       workMenu
	page, section, settingsFilter, themeFilter string
	ref, device                                string
	configDir                                  string
	hidden, files, searching, preferences      bool
	filter, folder                             string
	entries                                    []os.DirEntry
	reveal                                     bool
}

func (a *app) initWorkspace() {
	if len(a.tabs) > 0 {
		return
	}
	a.pinned = map[string]bool{}
	a.tabs = []chatTab{{id: a.sid, dir: a.cwd}}
	a.trail = []int{0}
}

func (a *app) findTab(id string) int {
	for i, t := range a.tabs {
		if t.id == id && t.kind == "" {
			return i
		}
	}
	return -1
}

func (a *app) bindSession(id string) {
	a.initWorkspace()
	if t := &a.tabs[a.current]; t.id != id {
		t.compact = nil
		t.summaries = nil
	}
	a.sid = id
	a.tabs[a.current].id = id
	a.workspaceDirty = true
}

func (a *app) title(id string) string {
	if id == "" {
		return "New chat"
	}
	if r := a.index[id]; r.Title != "" {
		return r.Title
	}
	if a.parents[id] != "" {
		return "Branch"
	}
	return "Untitled chat"
}

func (a *app) visit(id string) {
	dir := a.cwd
	if id == "" && a.scope != "" {
		dir = a.scope
	}
	if r := a.index[id]; r.Cwd != "" {
		dir = r.Cwd
	}
	a.visitIn(id, dir)
}

func (a *app) visitIn(id, dir string) {
	a.initWorkspace()
	a.serial++
	tab := chatTab{key: a.serial, id: id, dir: dir}
	a.takeDraft(&tab)
	a.tabs = append(a.tabs, tab)
	a.hook("tab.open", fmt.Sprint(a.serial))
	a.activate(len(a.tabs) - 1)
}

// Other ACP tasks still commit their results to the selected tab. Prompts
// have a stable owner, so they need not lock workspace navigation.
func (a *app) tabsLocked() bool {
	return a.busy && a.turn == nil
}

func (a *app) running(i int) bool {
	t := &a.tabs[i]
	turn := a.activeTurns[t.id]
	return turn != nil && turn.key == t.key
}

func (a *app) newTab() {
	if !a.tabsLocked() {
		a.page = ""
		a.preferences = false
		a.visit("")
	}
}

func (a *app) activate(i int) {
	if i == a.current {
		return
	}
	a.trail = append(a.trail[:a.cursor+1], a.tabs[i].key)
	a.cursor++
	a.restore(i)
}

func (a *app) switchState(i int) {
	locked := a.tabsLocked()
	old := &a.tabs[a.current]
	old.draft = a.draft
	old.messages = a.messages
	old.permissions, old.asking, old.problem = a.permissions, a.asking, a.problem
	t := &a.tabs[i]
	a.current = i
	a.sid, a.draft, a.messages = t.id, t.draft, t.messages
	a.turn = a.activeTurns[t.id]
	a.busy = locked || a.turn != nil
	a.permissions, a.asking, a.problem = t.permissions, t.asking, t.problem
}

func (a *app) restore(i int) {
	if q := a.quota; q != nil {
		q.open, q.focus, q.edit, q.label = false, false, "", ""
	}
	if p := a.tabs[a.current].pages; p != nil {
		p.queued = ""
	}
	a.switchState(i)
	t := a.tabs[i]
	if t.group != nil {
		t.group.focus = t.key
	}
	a.workspaceDirty = true
	if t.dir != "" && t.dir != a.cwd {
		a.changeDirectory(t.dir)
	}
	a.history = false
	a.turns = nil
	a.picker = ""
	a.dragEffort = false
	a.reveal = true
	a.follow = t.list == nil
	a.scheduleLatest()
	a.warmTab()
	a.notify("tab.activated", props{"key": t.key, "kind": t.kind, "cwd": t.dir, "session": t.id})
	a.hook("session", a.sid)
}

func (a *app) navigate(step int) {
	if a.tabsLocked() {
		return
	}
	n := a.cursor + step
	if n < 0 || n >= len(a.trail) {
		return
	}
	a.cursor = n
	for i, t := range a.tabs {
		if t.key == a.trail[n] {
			a.restore(i)
			return
		}
	}
}

func (a *app) closeTab(i int) {
	if a.tabs[i].panels.busyTerminal() {
		conn, key := a.connection, a.tabs[i].key
		a.confirmTerminal("Close", func() {
			if j := a.chatIndex(key); a.connection == conn && j >= 0 {
				a.finishCloseTab(j)
			}
		})
		return
	}
	a.finishCloseTab(i)
}

func (a *app) finishCloseTab(i int) {
	if a.tabs[i].panels.dirty() {
		a.notice, a.noticeUntil = "Save or discard file edits before closing this chat", time.Now().Add(4*time.Second)
		return
	}
	if a.tabsLocked() || a.running(i) {
		return
	}
	if i == a.current {
		if len(a.tabs) == 1 {
			a.newTab()
		} else if i+1 < len(a.tabs) {
			a.activate(i + 1)
		} else {
			a.activate(i - 1)
		}
	}
	a.removeTab(i)
}

// Close a range around keep without activating intermediate sessions.
func (a *app) closeAround(keep int, left, right bool) {
	if a.tabsLocked() {
		return
	}
	visible := a.visibleChats()
	pos := slices.Index(visible, keep)
	if pos < 0 {
		return
	}
	var keys []int
	for j, i := range visible {
		if left && j < pos || right && j > pos {
			keys = append(keys, a.tabs[i].key)
		}
	}
	keepKey := a.tabs[keep].key
	a.closeChatKeys(keys, func() {
		if j := a.chatIndex(keepKey); j >= 0 && slices.Contains(keys, a.tabs[a.current].key) && !a.running(a.current) {
			a.activate(j)
		}
		a.reveal = true
	})
}

func (a *app) removeTab(i int) {
	a.tabs[i].panels.stopTerminals()
	a.detachChat(i)
	t := &a.tabs[i]
	if t.id != "" && t.kind == "" {
		if d := t.saveDraft(t.draft); d != nil {
			if a.closedDrafts == nil {
				a.closedDrafts = map[string]*savedDraft{}
			}
			a.closedDrafts[t.id] = d
		}
	}
	key := a.tabs[i].key
	a.closeQueue(a.tabs[i].id)
	a.hook("tab.close", fmt.Sprint(key))
	if p := a.tabs[i].pages; p != nil && p.cancel != nil {
		p.cancel()
	}
	// Zero the vacated slot so a closed tab's transcript, previews and
	// editors aren't retained by the backing array.
	a.tabs = slices.Delete(a.tabs, i, i+1)
	a.workspaceDirty = true
	if i < a.current {
		a.current--
	}
	kept := a.trail[:0]
	pos := 0
	for j, k := range a.trail {
		if k != key {
			kept = append(kept, k)
			if j <= a.cursor {
				pos = len(kept) - 1
			}
		}
	}
	a.trail = kept
	a.cursor = pos
}

func (a *app) takeDraft(t *chatTab) {
	if d := a.closedDrafts[t.id]; d != nil {
		t.restoreDraft(d)
		delete(a.closedDrafts, t.id)
	}
}

func (a *app) browse(dir string) {
	items, err := os.ReadDir(dir)
	if err != nil {
		a.problem = err.Error()
		return
	}
	a.entries = items
	a.folder = dir
	a.files = true
}

func (a *app) refreshFolder() {
	conn, folder, cwd := a.connection, a.folder, a.cwd
	go func() {
		dir := folder
		items, err := os.ReadDir(dir)
		if os.IsNotExist(err) && dir != cwd {
			dir = cwd
			items, err = os.ReadDir(dir)
		}
		a.update(func() {
			if a.connection != conn || a.folder != folder || a.cwd != cwd || !a.files {
				return
			}
			a.folder, a.entries = dir, items
			if err != nil {
				a.problem = err.Error()
			}
		})
	}()
}

func (a *app) addPath(path string) {
	rel, err := filepath.Rel(a.cwd, path)
	if err != nil {
		a.problem = err.Error()
		return
	}
	if a.draft != "" && !strings.HasSuffix(a.draft, " ") {
		a.draft += " "
	}
	a.draft += "@" + rel + " "
}
