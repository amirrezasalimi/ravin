package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"ravin/internal/acp"
	"ravin/internal/plugins"
)

// All turn fields are accessed on the UI thread. Never let a delayed cancel
// or steer reach a subsequent prompt.
type activeTurn struct {
	key                    int
	id                     string
	done, stopped, pending bool
	err                    error
}

// Run a synchronous UI-thread callback against the prompt's tab without
// navigating, changing project, or firing activation hooks. Slice positions
// and pointers can both change when tabs are reordered, added or closed.
func (a *app) updateTurn(turn *activeTurn, apply func()) {
	a.update(func() {
		if turn != a.turn {
			return
		}
		if a.running(a.current) {
			apply()
			return
		}
		i := a.turnIndex()
		if i < 0 {
			return
		}
		current, dir := a.current, a.cwd
		follow, focus, picker, latest := a.follow, a.focusPrompt, a.picker, a.syncLatest
		a.switchState(i)
		a.cwd, a.syncLatest = a.tabs[i].dir, nil
		apply()
		a.switchState(current)
		a.cwd, a.follow, a.focusPrompt, a.picker, a.syncLatest = dir, follow, focus, picker, latest
		if a.turn == nil {
			a.warmTab()
		}
	})
}

func (a *app) turnIndex() int {
	if a.running(a.current) {
		return a.current
	}
	for i := range a.tabs {
		if a.running(i) {
			return i
		}
	}
	return -1
}

func (a *app) awaitingApproval() bool {
	if i := a.turnIndex(); i >= 0 && i != a.current {
		return len(a.tabs[i].permissions) > 0
	}
	return len(a.permissions) > 0
}

func (a *app) finishTurn() {
	t := a.turn
	if t == nil || !t.done || t.pending {
		return
	}
	a.turn = nil
	a.busy = false
	a.permissions = nil
	// ACP text streams can omit automatic compaction records.
	if acp.Providers[a.key].Compact != nil && a.syncLatest == nil {
		a.scheduleLatest()
		if q := a.syncLatest; q != nil {
			q.compactionOnly = a.tabs[a.current].compactUntil.IsZero()
		}
	}
	switch {
	case t.stopped && !a.disconnected() || t.err == context.Canceled:
		a.queueDo("stopped")
	case t.err != nil:
		if i := previousPrompt(a.messages); i >= 0 {
			a.messages[i].FailedPrompt = true
		}
		a.problem = t.err.Error()
		a.queueDo("failed")
	default:
		a.queueDo("finish")
	}
}

func (a *app) queueMode() string {
	if a.opts.Queue == "" {
		return "Queue"
	}
	return a.opts.Queue
}

type queueCommand struct {
	Op    string          `json:"op"`
	ID    int             `json:"id,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

type queueDraft struct {
	Files []string    `json:"files,omitempty"`
	Text  string      `json:"text"`
	Chips []draftChip `json:"chips,omitempty"`
	Start int         `json:"start,omitempty"`
	End   int         `json:"end,omitempty"`
}

func (a *app) transferQueue(next *plugins.Runtime) error {
	raw, err := a.lua.Run(`return ravin.queueSnapshot(...)`, "queue export", "")
	if err == nil {
		_, err = next.Run(`ravin.queueSnapshot(...)`, "queue import", raw)
	}
	return err
}

func (a *app) closeQueue(id string) {
	if id == "" {
		return
	}
	raw, _ := json.Marshal(props{"op": "close", "provider": a.key, "session": id})
	if _, err := a.lua.Run(`ravin.queueEvent(...)`, "queue close", string(raw)); err != nil {
		a.scriptError = err.Error()
	}
}

func (a *app) queueDo(op string) {
	if err := a.queueEvent(queueCommand{Op: op}); err != nil {
		a.scriptError = err.Error()
	}
}

func (a *app) queueEvent(cmd queueCommand) error {
	if a.turn != nil && !a.running(a.current) {
		return fmt.Errorf("another chat is working")
	}
	tab := &a.tabs[a.current]
	if tab.kind != "" || a.sid == "" {
		return fmt.Errorf("queue needs an active chat")
	}
	if cmd.Op == "add" {
		if a.queueMode() == "Off" {
			return fmt.Errorf("queue disabled")
		}
		var d queueDraft
		if err := json.Unmarshal(cmd.Value, &d); err != nil {
			return err
		}
		if len(d.Files) > 0 {
			return fmt.Errorf("attachments must be added in the composer")
		}
		var check chatTab
		for _, chip := range d.Chips {
			if err := check.addChip(chip); err != nil {
				return err
			}
		}
	}
	ready := a.h != nil && a.turns == nil && (tab.pages == nil || tab.pages.ready && tab.pages.loaded)
	if ready && !a.busy && (cmd.Op == "submit" || cmd.Op == "resume" || cmd.Op == "finish") && !a.modelReady() {
		ready = false
	}
	steer, canSteer := a.h.(acp.Steerer)
	if (cmd.Op == "interrupt" || cmd.Op == "steer" || cmd.Op == "submit") && a.turn != nil && (a.turn.pending || a.turn.stopped) {
		return nil
	}
	event := props{
		"op": cmd.Op, "value": cmd.Value,
		"provider": a.key, "session": a.sid, "mode": a.queueMode(), "ready": ready,
		"busy": a.busy, "asking": a.asking, "canSteer": canSteer,
		"draft": queueDraft{Text: a.draft, Chips: tab.chips, Start: tab.selectionStart, End: tab.selectionEnd, Files: tab.files.active},
	}
	if cmd.ID > 0 {
		event["id"] = cmd.ID
	}
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	result, err := a.lua.Run(`return ravin.queueEvent(...)`, "queue", string(raw))
	if err != nil {
		return err
	}
	var effect struct {
		Draft, Deliver, Steer *queueDraft
		Retained              []string
		Interrupt             bool
		Notice                string
	}
	if err = json.Unmarshal([]byte(result), &effect); err != nil {
		return err
	}
	tab.files.queued = effect.Retained
	defer tab.files.prune()
	if effect.Notice != "" {
		a.notice, a.noticeUntil = effect.Notice, time.Now().Add(4*time.Second)
	}
	if d := effect.Draft; d != nil {
		a.draft, tab.chips = d.Text, d.Chips
		tab.files.active = d.Files
		tab.files.previous = d.Text
		tab.selectionStart, tab.selectionEnd = d.Start, d.End
		if cmd.Op == "edit" {
			tab.selectionStart = utf8.RuneCountInString(d.Text)
			tab.selectionEnd = tab.selectionStart
		}
		tab.restoreCaret, a.focusPrompt = true, true
	}
	if effect.Interrupt {
		a.stop()
	}
	d := effect.Deliver
	if effect.Steer != nil {
		d = effect.Steer
	}
	if d == nil {
		return nil
	}
	draft := chatTab{chips: d.Chips, files: draftFiles{active: d.Files, items: tab.files.items}}
	text, ok := a.filterEvent("prompt", draft.withContext(draft.promptText(d.Text)))
	if !ok || strings.TrimSpace(text) == "" {
		if effect.Steer != nil {
			a.queueDo("steerFailed")
		} else {
			a.queueDo("failed")
		}
		return nil
	}
	if effect.Steer != nil {
		turn, id := a.turn, a.sid
		if !canSteer || turn == nil || !a.asking {
			a.queueDo("steerFailed")
			return nil
		}
		turn.pending = true
		go func() {
			err := steer.Steer(id, text)
			a.updateTurn(turn, func() {
				turn.pending = false
				if err != nil {
					a.problem = err.Error()
					a.queueDo("steerFailed")
				} else {
					a.queueDo("steered")
					a.receive(acp.Event{Role: "You", Text: text})
				}
				a.finishTurn()
			})
		}()
	} else if ready && !a.busy {
		a.sendPrompt(text, tab.files.resolve(d.Files, text)...)
	} else {
		a.queueDo("failed")
	}
	return nil
}
