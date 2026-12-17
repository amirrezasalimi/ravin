package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

type chatTab struct {
	compactSince, compactUntil   time.Time
	summaries                    map[string]*bool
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
	pages                        *historyPages
	layout                       transcriptLayout
	list                         *ui.ListState
	activity                     map[int]*activityState
	dir                          string
	key                          int
	id, draft                    string
	messages                     []acp.Event
}
type workspace struct {
	grantDrafts                                map[string][]string
	notice                                     string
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
	providerOpen, projectOpen                  bool
	opts                                       preferences
	more, workOpen, addOpen                    bool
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
		t.compactSince, t.compactUntil = time.Time{}, time.Time{}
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
	a.initWorkspace()
	a.serial++
	dir := a.cwd
	if id == "" && a.scope != "" {
		dir = a.scope
	}
	if r := a.index[id]; r.Cwd != "" {
		dir = r.Cwd
	}
	a.tabs = append(a.tabs, chatTab{key: a.serial, id: id, dir: dir})
	a.hook("tab.open", fmt.Sprint(a.serial))
	a.activate(len(a.tabs) - 1)
}

func (a *app) newTab() {
	if !a.busy {
		a.page = ""
		a.preferences = false
		a.visit("")
	}
}

func (a *app) activate(i int) {
	if a.turn != nil {
		return
	}
	if i == a.current {
		return
	}
	a.trail = append(a.trail[:a.cursor+1], a.tabs[i].key)
	a.cursor++
	a.restore(i)
}

func (a *app) restore(i int) {
	old := &a.tabs[a.current]
	if old.pages != nil {
		old.pages.queued = ""
	}
	old.draft = a.draft
	old.messages = a.messages
	t := a.tabs[i]
	a.current = i
	a.workspaceDirty = true
	a.sid = t.id
	if t.dir != "" && t.dir != a.cwd {
		a.changeDirectory(t.dir)
	}
	a.draft = t.draft
	a.messages = t.messages
	a.history = false
	a.turns = nil
	a.picker = ""
	a.dragEffort = false
	a.problem = ""
	a.reveal = true
	a.follow = t.list == nil
	a.scheduleLatest()
	a.warmTab()
	a.notify("tab.activated", props{"key": t.key, "kind": t.kind, "cwd": t.dir, "session": t.id})
	a.hook("session", a.sid)
}

func (a *app) navigate(step int) {
	if a.busy {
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
	if a.busy || a.turn != nil {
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
	if a.busy || a.turn != nil {
		return
	}
	if (left && a.current < keep) || (right && a.current > keep) {
		a.activate(keep)
	}
	for i := len(a.tabs) - 1; i >= 0; i-- {
		if (left && i < keep) || (right && i > keep) {
			a.removeTab(i)
		}
	}
	a.reveal = true
}

func (a *app) removeTab(i int) {
	key := a.tabs[i].key
	a.closeQueue(a.tabs[i].id)
	a.hook("tab.close", fmt.Sprint(key))
	if p := a.tabs[i].pages; p != nil && p.cancel != nil {
		p.cancel()
	}
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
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
