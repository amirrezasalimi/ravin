package desktop

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
	"ravin/internal/bridge"
	"ravin/internal/plugins"
	"ravin/internal/theme"
)

type app struct {
	zoom                           panelZoom
	splitChange                    func()
	passiveChat                    bool
	panelSerial                    int
	panelReady                     bool
	panelActions                   map[string][]string
	updates                        updateState
	windowControls                 func(*ui.Context)
	quota                          *quotaState
	syncLatest                     *latestCheck
	sessionLink                    string
	syntax                         syntaxTheme
	terminals                      map[string]*terminalView
	terminalFocused, focusTerminal bool
	turn                           *activeTurn
	interruptTurn                  *activeTurn
	interruptUntil                 time.Time
	activeTurns                    map[string]*activeTurn
	bridge                         *bridge.Bridge
	proposal                       *plugins.Proposal
	reviewID                       string
	reviewAction                   string
	installing                     bool
	windowWidth                    float32
	pictures                       map[string]*ui.Bitmap
	lightbox                       string
	previewFile                    *draftFile
	previewImage                   *ui.Bitmap
	presentation                   presentation
	widgetTrees                    map[string]*widget
	favorites                      map[string]bool
	starredOnly                    bool
	selectorMenu                   string
	loading                        *chatTab
	lastPrefs                      preferences
	saveAt                         time.Time
	workspace
	*connection
	ctx                                 context.Context
	connections                         map[string]*connection
	update                              func(func())
	lua                                 *plugins.Runtime
	sky                                 *ui.Bitmap
	skyLoading                          bool
	problem, scriptError, picker, query string
	busy, asking, history, follow       bool
	custom                              []theme.Family
	themeMessage                        string
	mine                                bool
}

// Each harness owns its own tabs and live session state.
type connection struct {
	closedDrafts    map[string]*savedDraft
	lastDraft       string
	lastChips       []draftChip
	lastAttachments []string
	compactModel    *compactModelState
	sessionSidebar
	defaults                          selection
	resuming                          *historyPages
	sidebarRows                       []sessionItem
	sidebarQuery                      string
	sidebarReveal                     string
	sidebarWake                       int64
	sidebarSearch                     []string
	retryDrafts                       map[string]string
	key, name, cwd, sid, draft, scope string
	h                                 acp.Harness
	settings                          map[string][]acp.Selector
	commands                          map[string][]acp.Command
	models                            map[string][]acp.Choice
	index                             map[string]acp.Session
	projects                          []string
	tabs                              []chatTab
	current, serial, cursor           int
	trail                             []int
	pinned                            map[string]bool
	caps                              acp.Capabilities
	editor                            acp.Editor
	turns                             []acp.Turn
	parents                           map[string]string
	sessions                          []acp.Session
	messages                          []acp.Event
	permissions                       []acp.Event
}

func (a *app) reload(s *plugins.Runtime, err error) {
	a.widgetTrees = nil
	// A watcher update can already be queued when the window closes its VM.
	if a.ctx.Err() != nil {
		s.Close()
		return
	}
	old := a.lua
	defer func() {
		if a.lua != old && a.bridge != nil {
			a.publishTools()
		}
	}()
	defer func() {
		if err == nil || !a.lua.Revoked(a.configDir) {
			return
		}
		// Only an explicit grant change overrides last-known-good hot reload.
		base, loadErr := plugins.New()
		if loadErr != nil {
			a.scriptError = loadErr.Error()
			return
		}
		loadErr = a.transferQueue(base)
		a.lua.Close()
		a.lua = base
		a.pictures = nil
		a.lightbox = ""
		a.scriptError = err.Error() + " · Plugins paused after approval changed"
		if loadErr != nil {
			a.scriptError += " · " + loadErr.Error()
		}
	}()
	if err != nil {
		a.scriptError = err.Error()
		return
	}
	if _, err = s.Run(`ravin.cwd=...;ravin.emit('ready',...)`, "ready", a.cwd); err != nil {
		s.Close()
		a.scriptError = err.Error()
		return
	}
	a.initWorkspace()
	if err = a.transferQueue(s); err != nil {
		s.Close()
		a.scriptError = err.Error()
		return
	}
	if _, err = a.frame(s, 0); err != nil {
		s.Close()
		a.scriptError = err.Error()
		return
	}
	if s.Sidebar != a.lua.Sidebar {
		a.sideWidth = 0
		a.sideDragged = false
	}
	if s.Files != a.lua.Files {
		a.fileWidth = s.Files
	}
	a.hook("unload", "")
	a.lua.Close()
	a.pictures = nil
	a.lightbox = ""
	a.lua = s
	a.scriptError = ""
}

func (a *app) receive(e acp.Event) {
	if e.Usage != nil {
		if i := a.findTab(e.SessionID); i >= 0 {
			a.tabs[i].usage = *e.Usage
			a.tabs[i].usageRevision++
		}
		return
	}
	if e.Commands != nil {
		if a.commands == nil {
			a.commands = make(map[string][]acp.Command)
		}
		a.commands[e.SessionID] = e.Commands
		return
	}
	if e.Settings != nil {
		if a.settings == nil {
			a.settings = map[string][]acp.Selector{}
		}
		a.settings[e.SessionID] = e.Settings
		if i := a.findTab(e.SessionID); i >= 0 {
			t := &a.tabs[i]
			if !t.cold && (t.pages == nil || t.pages.ready) {
				t.choice = a.liveSelection(e.SessionID)
				a.workspaceDirty = true
			}
		}
		return
	}
	var background *chatTab
	if e.SessionID == "" {
		e.SessionID = a.sid
	}
	if turn := a.activeTurns[e.SessionID]; turn != nil && e.Role == "You" && turn.steered[e.MessageID] {
		return
	}
	if e.SessionID != a.sid {
		turn := a.activeTurns[e.SessionID]
		if turn == nil {
			return
		}
		i := a.chatIndex(turn.key)
		if i < 0 {
			return
		}
		background = &a.tabs[i]
	}
	if e.Answer != nil || e.Form != nil {
		if e.Form != nil && e.Form.Source == "" {
			e.Form.Source = a.name
		}
		if background != nil {
			background.permissions = append(background.permissions, e)
			a.notice, a.noticeUntil = a.title(e.SessionID)+" needs your input", time.Now().Add(5*time.Second)
			return
		}
		a.preferences = false
		a.page = ""
		a.permissions = append(a.permissions, e)
		return
	}
	messages, asking := a.messages, a.asking
	if background != nil {
		messages, asking = background.messages, background.asking
	}
	a.notify("stream", props{"session": e.SessionID, "id": e.MessageID, "role": e.Role, "text": e.Text, "tool": e.Tool, "replay": !asking})
	if e.Tool != nil {
		for i := len(messages) - 1; i >= 0 && e.Tool.ID != ""; i-- {
			prev := &messages[i]
			if prev.Role == "You" {
				break
			}
			if prev.Tool != nil && prev.Tool.ID == e.Tool.ID {
				prev.Tool.Merge(e.Tool)
				if e.Text != "" {
					prev.Text = e.Text
				}
				a.hook("tool_update", prev.Tool.Status)
				return
			}
		}
		if e.Text == "" {
			e.Text = "Tool call"
		}
	}
	if e.Text == "" {
		return
	}
	if e.Role == "You" && background == nil {
		a.follow = true
	}
	a.hook(strings.ToLower(e.Role), e.Text)
	n := len(messages)
	if n > 0 && e.Role != "Tool" && messages[n-1].Role == e.Role && messages[n-1].MessageID == e.MessageID && (e.Role != "You" || e.MessageID != "") {
		messages[n-1].Text += e.Text
		return
	}
	if e.At.IsZero() && asking {
		e.At = time.Now()
	}
	if background != nil {
		background.messages = append(messages, e)
	} else {
		a.messages = append(messages, e)
	}
}

func (a *app) task(work func() error) {
	a.taskThen(work, nil)
}

func (a *app) taskThen(work func() error, done func()) {
	a.busy = true
	a.problem = ""
	go func() {
		err := work()
		a.update(func() {
			a.busy = false
			a.asking = false
			a.permissions = nil
			if err != nil {
				a.problem = err.Error()
			} else if done != nil {
				done()
			}
		})
	}()
}

func (a *app) list() error {
	if !a.caps.List {
		return nil
	}
	rows, err := a.h.List(a.scope)
	if err == nil {
		a.update(func() { a.installList(rows) })
	}
	return err
}

func (a *app) compactSession() {
	id, dir, compact := a.sid, a.cwd, acp.Providers[a.key].Compact
	if time.Now().Before(a.tabs[a.current].compactUntil) {
		a.notice, a.noticeUntil = "Compaction already in progress", time.Now().Add(4*time.Second)
		return
	}
	if a.busy || a.turn != nil || a.resuming != nil || a.loading != nil || len(a.permissions) > 0 || a.presentation.Queue.Editing {
		a.notice, a.noticeUntil = "Wait for the agent to be idle before compacting", time.Now().Add(4*time.Second)
		return
	}
	if id == "" || a.h == nil || len(a.messages) == 0 {
		a.notice, a.noticeUntil = "Send a message before compacting", time.Now().Add(4*time.Second)
		return
	}
	a.draft, a.focusPrompt = "", true
	a.cancelLatest()
	var created time.Time
	a.taskThen(func() error {
		var err error
		created, err = compact(a.ctx, dir, id)
		return err
	}, func() {
		if a.sid != id || a.cwd != dir {
			return
		}
		t := &a.tabs[a.current]
		t.compactSince, t.compactUntil = created, time.Now().Add(5*time.Minute)
		a.follow = true
		a.scheduleLatest()
	})
}

func (a *app) send() {
	if a.tabs[a.current].access.saving {
		a.notice, a.noticeUntil = "Waiting for permission changes", time.Now().Add(2*time.Second)
		return
	}
	if a.tabs[a.current].kind != "" || a.disconnected() {
		return
	}
	tab := &a.tabs[a.current]
	if len(tab.files.pending) > 0 {
		return
	}
	if run := a.harnessCommand(strings.TrimSpace(a.draft)); run != nil && len(tab.files.active) == 0 {
		run()
		return
	}
	if name := strings.TrimSpace(a.draft); commandQuery(name) && !strings.HasPrefix(name, "/:") {
		var action func()
		a.slashItems(false, func(item completion) {
			if item.label == name && item.run != nil {
				action = item.run
			}
		})
		if action != nil {
			a.draft = ""
			action()
			return
		}
	}
	if !a.busy && !a.presentation.Queue.Editing && strings.HasPrefix(a.draft, "/:") {
		slug, arg, _ := strings.Cut(a.draft[2:], " ")
		for _, name := range a.lua.Commands {
			if strings.ReplaceAll(name, " ", "-") == slug {
				a.runExtension(nil, props{"command": name, "draft": arg})
				return
			}
		}
		a.scriptError = "Unknown plugin command"
		return
	}
	if a.presentation.Queue.Editing || (a.queueMode() != "Off" && (a.turn != nil || !a.busy && a.presentation.Queue.Count > 0)) {
		if a.hasPrompt() {
			a.queueDo("submit")
		}
		return
	}
	if a.busy || a.h == nil || a.turns != nil || !a.hasPrompt() {
		return
	}
	if p := a.tabs[a.current].pages; p != nil && (!p.ready || !p.loaded) {
		if p.resumeError == "" && (p.loaded || p.failure == "") {
			p.queued = tab.promptText(a.draft)
		}
		return
	}
	if a.sid == "" {
		if !a.modelReady() {
			return
		}
		draft := tab.promptText(a.draft)
		a.createSession(a.defaults, func() {
			if a.tabs[a.current].promptText(a.draft) == draft {
				a.send()
			}
		})
		return
	}
	a.submit(tab.withContext(tab.promptText(a.draft)), true)
}

func (a *app) submit(prompt string, clearDraft bool) {
	if !a.modelReady() {
		return
	}
	text, ok := a.filterEvent("prompt", prompt)
	if !ok || text == "" {
		return
	}
	var files []acp.Attachment
	if clearDraft {
		d := &a.tabs[a.current].files
		files = d.resolve(d.active, text)
		d.active = nil
		d.prune()
		a.draft = ""
		a.tabs[a.current].chips = nil
	}
	a.sendPrompt(text, files...)
}

func (a *app) sendPrompt(text string, files ...acp.Attachment) {
	if a.sid == "" || a.activeTurns[a.sid] != nil {
		return
	}
	a.cancelLatest()
	id := a.sid
	usageRevision := a.tabs[a.current].usageRevision
	a.history = false
	turn := &activeTurn{key: a.tabs[a.current].key, id: id}
	if a.activeTurns == nil {
		a.activeTurns = make(map[string]*activeTurn)
	}
	a.activeTurns[id] = turn
	a.turn = turn
	a.asking, a.busy, a.problem = true, true, ""
	a.receive(acp.Event{Role: "You", Text: text})
	h := a.h
	scope, canList := a.scope, a.caps.List
	dir, authFailure := a.cwd, acp.Providers[a.key].AuthFailure
	go func() {
		start := time.Now()
		generation, err := h.Prompt(id, text, files)
		if authFailure != nil && acp.AuthRequired(err) {
			if detail := authFailure(a.ctx, dir, id, start); detail != "" {
				err = errors.New(detail)
			}
		}
		if generation.ElapsedMS <= 0 {
			generation.ElapsedMS = time.Since(start).Milliseconds()
			generation.Turn = true
		}
		a.updateTurn(turn, func() {
			a.asking = false
			if err != nil && err != context.Canceled {
				a.hook("error", err.Error())
			} else if err == nil {
				if canList && (scope == "" || scope == dir) {
					a.showNewSession(id, dir)
				}
				a.invalidateChanges(dir)
				a.hook("done", "")
				var stats *acp.Generation
				if n := len(a.messages); n > 0 && a.messages[n-1].Role == "Agent" {
					stats = &generation
					a.messages[n-1].Generation = stats
				}
				refresh := a.tabs[a.current].usageRevision == usageRevision
				if refresh || stats != nil {
					a.refreshUsage(stats, refresh)
				}
			}
		})
		var rows []acp.Session
		var listErr error
		if err == nil && canList {
			rows, listErr = h.List(scope)
		}
		a.updateTurn(turn, func() {
			if listErr != nil {
				a.problem = listErr.Error()
			} else if err == nil && canList && a.scope == scope {
				a.installList(rows)
				if scope == "" || scope == dir {
					a.showNewSession(id, dir)
				}
			}
			turn.done, turn.err = true, err
			a.finishTurn()
		})
	}()
}
