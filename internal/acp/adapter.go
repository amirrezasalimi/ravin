package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"ravin/internal/background"
	"ravin/internal/plugins"
)

// The bridge knows only Ravin's normalized operations, not provider endpoints
// or response formats. One operation may yield several CLI calls.
type adapter struct {
	key, command string
}

func scriptedProvider(key, command string, spec plugins.Adapter) Provider {
	a := adapter{key, command}
	p := Provider{Name: spec.Name, command: command, args: spec.Args}
	if slices.Contains(spec.Operations, "sessionAccess") {
		p.SessionAccess = func(ctx context.Context, dir, id, current, next string) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			var mode string
			err := a.call(ctx, dir, "sessionAccess", object{"id": id, "current": current, "next": next}, &mode)
			return mode, err
		}
	}
	if slices.Contains(spec.Operations, "authFailure") {
		p.AuthFailure = func(ctx context.Context, dir, id string, since time.Time) string {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			var detail string
			if err := a.call(ctx, dir, "authFailure", object{"id": id, "since": since.UnixMilli()}, &detail); err != nil {
				return ""
			}
			return detail
		}
	}
	if slices.Contains(spec.Operations, "quota") {
		p.Quota = func(ctx context.Context, dir, model string) (Quota, error) {
			var q Quota
			err := a.call(ctx, dir, "quota", object{"model": model}, &q)
			return q, err
		}
	}
	if slices.Contains(spec.Operations, "activateAccount") {
		p.ActivateAccount = func(ctx context.Context, dir, id, model string) error {
			var ok bool
			if err := a.call(ctx, dir, "activateAccount", object{"id": id, "model": model}, &ok); err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("provider did not confirm the account switch")
			}
			return nil
		}
	}
	if slices.Contains(spec.Operations, "renameAccount") {
		p.RenameAccount = func(ctx context.Context, dir, id, label string) error {
			var ok bool
			return a.call(ctx, dir, "renameAccount", object{"id": id, "label": label}, &ok)
		}
	}
	if slices.Contains(spec.Operations, "steer") && slices.Contains(spec.Operations, "canSteer") {
		p.canSteer = func(ctx context.Context, dir string) bool {
			ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			var supported bool
			return a.call(ctx, dir, "canSteer", nil, &supported) == nil && supported
		}
		p.Steer = func(ctx context.Context, dir, id, text string) (string, error) {
			var messageID string
			err := a.call(ctx, dir, "steer", object{"id": id, "text": text}, &messageID)
			return messageID, err
		}
	}
	if slices.Contains(spec.Operations, "compact") {
		p.Compact = func(ctx context.Context, dir, id string, delta func(string)) (time.Time, error) {
			stop := watchCompaction(ctx, command, dir, id, delta)
			var created int64
			err := a.call(ctx, dir, "compact", object{"id": id}, &created)
			if err != nil {
				stop()
			}
			return time.UnixMilli(created), err
		}
	}
	if slices.Contains(spec.Operations, "stopCompact") {
		p.StopCompact = func(ctx context.Context, dir, id string) (bool, error) {
			var stopped bool
			err := a.call(ctx, dir, "stopCompact", object{"id": id}, &stopped)
			return stopped, err
		}
	}
	if slices.Contains(spec.Operations, "reload") {
		p.Reload = func(ctx context.Context, dir string) error {
			var ok bool
			return a.call(ctx, dir, "reload", nil, &ok)
		}
	}
	if slices.Contains(spec.Operations, "manageSession") {
		p.Manage = a.manageSession
	}
	if slices.Contains(spec.Operations, "history") {
		p.History = a.history
	}
	if slices.Contains(spec.Operations, "models") {
		p.Models = a.models
	}
	if slices.Contains(spec.Operations, "usage") {
		p.Usage = a.usage
	}
	if slices.Contains(spec.Operations, "turns") && slices.Contains(spec.Operations, "forkMessage") && slices.Contains(spec.Operations, "revertMessage") {
		p.Edit = func(ctx context.Context, cwd string) Editor { return scriptEditor{a, ctx, cwd} }
	}
	return p
}

func (a adapter) manageSession(ctx context.Context, dir, action, id, value string) ([]Session, error) {
	var rows []struct {
		ID, Title, Cwd string
		Updated        int64
	}
	if err := a.call(ctx, dir, "manageSession", object{"action": action, "id": id, "value": value}, &rows); err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(rows))
	for _, r := range rows {
		out = append(out, Session{SessionID: r.ID, Title: r.Title, Cwd: r.Cwd, UpdatedAt: time.UnixMilli(r.Updated).UTC().Format(time.RFC3339)})
	}
	return out, nil
}

func (a adapter) call(ctx context.Context, dir, op string, params object, dst any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := plugins.Operation(a.key, op, params, func(args []string) ([]byte, error) {
		timeout := 20 * time.Second
		if op == "reload" {
			// Rebuilding all locations can include multiple MCP startup timeouts.
			timeout = 2 * time.Minute
		}
		call, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := background.CommandContext(call, a.command, args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if call.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("timed out after %s", timeout)
		}
		if call.Err() != nil {
			return nil, call.Err()
		}
		if exit, ok := err.(*exec.ExitError); ok {
			if detail := strings.TrimSpace(string(exit.Stderr)); detail != "" {
				return nil, fmt.Errorf("%w: %s", err, detail)
			}
		}
		return out, err
	}, dst)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", a.key, op, err)
	}
	return nil
}

func (a adapter) models(ctx context.Context, dir string) ([]Choice, error) {
	var rows []struct {
		Value, Name, Description string
		ContextWindow            int64
		Default                  bool
		Effort                   []Choice
	}
	if err := a.call(ctx, dir, "models", nil, &rows); err != nil {
		return nil, err
	}
	models := make([]Choice, 0, len(rows))
	for _, m := range rows {
		models = append(models, Choice{Value: m.Value, Name: m.Name, Description: m.Description, ContextWindow: m.ContextWindow, Default: m.Default, Effort: m.Effort})
	}
	return models, nil
}

func (a adapter) usage(ctx context.Context, dir, id string) (Usage, error) {
	var u Usage
	err := a.call(ctx, dir, "usage", object{"id": id}, &u)
	return u, err
}

func (a adapter) history(ctx context.Context, dir, id, cursor string) (Page, error) {
	var result struct {
		Older  string
		Usage  Usage
		Events []struct {
			FailedPrompt                  bool
			Compaction                    string
			Generation                    *Generation
			Role, Text, MessageID, NextID string
			Millis                        int64
			Tool                          *struct {
				ID, Kind, Status string
				Input, Output    json.RawMessage
			}
		}
	}
	if err := a.call(ctx, dir, "history", object{"id": id, "cursor": cursor}, &result); err != nil {
		return Page{}, err
	}
	page := Page{Older: result.Older, Usage: result.Usage, Events: make([]Event, 0, len(result.Events))}
	for _, item := range result.Events {
		e := Event{Role: item.Role, Text: item.Text, MessageID: item.MessageID, NextID: item.NextID, Generation: item.Generation, Compaction: item.Compaction}
		e.FailedPrompt = item.FailedPrompt
		if item.Millis > 0 {
			e.At = time.UnixMilli(item.Millis)
		}
		if t := item.Tool; t != nil {
			e.Tool = &Tool{ID: t.ID, Kind: t.Kind, Status: t.Status, Input: formatValue(t.Input), Output: formatValue(t.Output)}
		}
		page.Events = append(page.Events, e)
	}
	return page, nil
}

type scriptEditor struct {
	adapter
	ctx context.Context
	dir string
}

func (e scriptEditor) Turns(id string) ([]Turn, error) {
	var turns []Turn
	err := e.call(e.ctx, e.dir, "turns", object{"id": id}, &turns)
	return turns, err
}

func (e scriptEditor) ForkMessage(id string, m Event, skip int) (string, error) {
	var child string
	err := e.call(e.ctx, e.dir, "forkMessage", object{"id": id, "messageID": m.MessageID, "nextID": m.NextID,
		"text": m.Text, "role": m.Role, "skip": skip}, &child)
	return child, err
}

func (e scriptEditor) RevertMessage(id string, m Event, skip int) error {
	var ok bool
	return e.call(e.ctx, e.dir, "revertMessage", object{"id": id, "messageID": m.MessageID,
		"text": m.Text, "role": m.Role, "edit": true, "skip": skip, "failed": m.FailedPrompt, "sentAt": m.At.UnixMilli()}, &ok)
}
