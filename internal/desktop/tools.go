package desktop

import (
	"context"
	"encoding/json"
	"errors"
)

func (a *app) publishTools() {
	runtime := a.lua
	a.bridge.Replace(runtime.Tools, func(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
		type reply struct {
			value json.RawMessage
			err   error
		}
		done := make(chan reply, 1)
		// A pending client call must never enter a replaced VM.
		a.update(func() {
			if ctx.Err() != nil || a.ctx.Err() != nil {
				return
			}
			if runtime != a.lua || len(a.tabs) == 0 || runtime.Revoked(a.configDir) {
				done <- reply{err: errors.New("plugin unavailable or reloading")}
				return
			}
			snapshot, err := a.snapshot(runtime, a.windowWidth)
			if err != nil {
				done <- reply{err: err}
				return
			}
			value, err := runtime.CallTool(name, args, snapshot, a.applyAction)
			done <- reply{value, err}
		})
		select {
		case r := <-done:
			return r.value, r.err
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-a.ctx.Done():
			return nil, a.ctx.Err()
		}
	})
}
