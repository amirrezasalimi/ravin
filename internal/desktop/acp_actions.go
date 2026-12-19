package desktop

import (
	"context"
	"fmt"
	"strings"

	"ravin/internal/acp"
	"ravin/internal/bridge"
)

func (a *app) acpCapabilities() props {
	spec := acp.Providers[a.key]
	return props{"list": a.caps.List, "load": a.caps.Load, "fork": a.caps.Fork,
		"quota": spec.Quota != nil, "activateAccount": spec.ActivateAccount != nil, "renameAccount": spec.RenameAccount != nil,
		"resume": a.caps.Resume, "steer": a.caps.Steer, "history": spec.History != nil, "usage": spec.Usage != nil,
		"models": spec.Models != nil, "edit": a.editor != nil, "manage": spec.Manage != nil}
}

func (a *app) controlACP(ctx context.Context, req *bridge.ACPAction, sessions bool) (map[string]any, error) {
	return a.desktopCall(ctx, func() (map[string]any, error) {
		if len(a.tabs) == 0 {
			return nil, fmt.Errorf("workspace not ready")
		}
		if req != nil {
			if err := a.acpAction(*req); err != nil {
				return nil, err
			}
			return props{"accepted": req.Action}, nil
		}
		result := props{"provider": a.key, "agent": a.name, "session": a.sid, "tab": a.tabs[a.current].key,
			"cwd": a.cwd, "connected": a.h != nil, "busy": a.busy, "asking": a.asking, "capabilities": a.acpCapabilities(),
			"commands": a.commands[a.sid]}
		selectors := []props{}
		for _, s := range a.settings[a.sid] {
			choices := []props{}
			for _, o := range s.Options {
				choices = append(choices, props{"name": o.Name, "value": o.Value})
			}
			selectors = append(selectors, props{"id": s.ID, "name": s.Name, "value": s.CurrentValue, "choices": choices})
		}
		result["selectors"] = selectors
		if sessions {
			rows := []props{}
			for _, s := range a.sessions {
				if s.Cwd == a.cwd || s.Cwd == "" {
					rows = append(rows, props{"id": s.SessionID, "title": s.Title, "updatedAt": s.UpdatedAt})
				}
			}
			result["sessions"] = rows
		}
		return result, nil
	})
}

func (a *app) configureChoice(id, value string) error {
	if a.busy || a.h == nil || a.sid == "" {
		return fmt.Errorf("agent not ready")
	}
	for _, s := range a.settings[a.sid] {
		if s.ID == id {
			for _, o := range s.Options {
				if o.Value == value {
					a.configure(s, o)
					return nil
				}
			}
		}
	}
	return fmt.Errorf("unavailable selector or choice")
}

func (a *app) acpAction(req bridge.ACPAction) error {
	tab := &a.tabs[a.current]
	if req.Provider != a.key || req.Tab != tab.key || req.Session != a.sid || tab.kind != "" {
		return fmt.Errorf("expected the active chat; recheck ACP status")
	}
	if a.h == nil {
		return fmt.Errorf("ACP disconnected")
	}
	if req.Action == "cancel" {
		if !a.asking && tab.compact == nil {
			return fmt.Errorf("no running prompt")
		}
		a.stop()
		return nil
	}
	if a.busy || tab.compact != nil || a.loading != nil || a.turn != nil || a.turns != nil || a.dialog != "" {
		return fmt.Errorf("workspace busy")
	}
	if p := tab.pages; p != nil && (!p.ready || !p.loaded) && req.Action != "refresh" {
		return fmt.Errorf("session not ready")
	}
	switch req.Action {
	case "rename", "archive", "delete":
		if a.sid == "" || acp.Providers[a.key].Manage == nil {
			return fmt.Errorf("session management unavailable")
		}
		title := []rune(strings.TrimSpace(req.Text))
		if req.Action == "rename" && (len(title) == 0 || len(title) > 200) {
			return fmt.Errorf("expected title with 1–200 characters")
		}
		if req.Action == "delete" {
			a.askDelete([]string{a.sid})
		} else {
			a.changeSessions(req.Action, []string{a.sid}, string(title))
		}
	case "new":
		a.newTab()
		a.createSession(a.defaults, func() {})
	case "open":
		s, ok := a.index[req.ID]
		if !ok || req.ID == "" || s.Cwd != "" && s.Cwd != a.cwd || !(a.caps.Load || a.caps.Resume && acp.Providers[a.key].History != nil) {
			return fmt.Errorf("session unavailable in this project")
		}
		a.open(req.ID)
	case "refresh":
		if !a.caps.List && !(a.sid != "" && a.caps.Load) {
			return fmt.Errorf("refresh unavailable")
		}
		a.refresh()
	case "fork":
		if a.sid == "" || !a.caps.Fork {
			return fmt.Errorf("fork unavailable")
		}
		a.fork(nil, 0)
	case "configure":
		return a.configureChoice(req.ID, req.Value)
	case "prompt":
		if strings.TrimSpace(req.Text) == "" || a.presentation.Queue.Count > 0 || a.presentation.Queue.Editing {
			return fmt.Errorf("expected nonempty prompt and empty queue")
		}
		if a.sid == "" {
			a.createSession(a.defaults, func() { a.submit(req.Text, false) })
		} else {
			a.submit(req.Text, false)
		}
	default:
		return fmt.Errorf("unknown ACP action %q", req.Action)
	}
	return nil
}
