package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"time"

	"ravin/internal/background"
)

// Subscribe before POST: deltas aren't replayed. History still owns the
// final summary and status if the CLI doesn't support streaming or drops out.
func watchCompaction(parent context.Context, command, dir, id string, delta func(string)) context.CancelFunc {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	ready := make(chan struct{}, 1)
	go func() {
		defer cancel()
		cmd := background.CommandContext(ctx, command, "api", "get", "/api/event?types=session.compaction.delta&types=session.compaction.ended&types=session.compaction.failed")
		cmd.Dir = dir
		out, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			return
		}
		defer cmd.Wait()
		defer cancel()
		s := bufio.NewScanner(out)
		s.Buffer(nil, 4<<20)
		for s.Scan() {
			line, ok := bytes.CutPrefix(s.Bytes(), []byte("data:"))
			var event struct {
				Type string
				Data struct{ SessionID, Text string }
			}
			if !ok || json.Unmarshal(line, &event) != nil {
				continue
			}
			if event.Type == "server.connected" {
				select {
				case ready <- struct{}{}:
				default:
				}
			}
			if event.Data.SessionID != id {
				continue
			}
			switch event.Type {
			case "session.compaction.delta":
				delta(event.Data.Text)
			case "session.compaction.ended", "session.compaction.failed":
				return
			}
		}
	}()
	select {
	case <-ready:
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
	}
	return cancel
}
