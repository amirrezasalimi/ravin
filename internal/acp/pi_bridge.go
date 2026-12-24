package acp

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

//go:embed pi-bridge.ts
var piBridge []byte

type ExtensionUpdate struct {
	Servers                         *ServerPanel
	Session, Kind, Key, Text, Token string
	Styled                          string `json:"-"`
}

type ServerPanel struct {
	Rows                                []ServerRow
	Dirty, Discard, AuthOnly, CanImport bool
	Notice, Info                        string
}
type ServerRow struct {
	Server, Tool, Status, Detail       string
	Direct, Disabled, Expanded, Cached bool
	Count, DirectCount                 int
}

// Input uses a separate inherited pipe, never an ACP prompt or shell command.
func (a *acp) ExtensionInput(id, token, key string) bool {
	if a.piKeys == nil || id == "" || token == "" || len(key) > 256 {
		return false
	}
	select {
	case <-a.done:
		return false
	case a.piKeys <- []string{id, token, key}:
		return true
	default:
		return false
	}
}

// Keep provider diagnostics separate from the ACP stream. A diagnostic without
// a newline must never block the child or grow the buffer indefinitely.
type piOutput struct {
	line []byte
	emit func(Event)
}

func (p *piOutput) Write(data []byte) (int, error) {
	n := len(data)
	for len(data) > 0 {
		part, rest, end := bytes.Cut(data, []byte{'\n'})
		data = rest
		if len(p.line)+len(part) <= 64<<10 {
			p.line = append(p.line, part...)
		} else {
			p.line = []byte{'!'}
		}
		if !end {
			break
		}
		raw, ok := bytes.CutPrefix(p.line, []byte("RAVIN_PI_UI "))
		p.line = p.line[:0]
		var u ExtensionUpdate
		if !ok || json.Unmarshal(raw, &u) != nil || u.Session == "" || len(u.Session) > 128 || len(u.Key) > 512 || len(u.Text) > 32768 {
			continue
		}
		switch u.Kind {
		case "reset", "status", "widget", "draft", "footer", "custom", "keys":
		default:
			continue
		}
		u.Key = strings.TrimSpace(ansi.Strip(u.Key))
		if u.Kind == "custom" || u.Kind == "widget" || u.Kind == "footer" {
			u.Styled = u.Text
		}
		u.Text = ansi.Strip(u.Text)
		p.emit(Event{SessionID: u.Session, Extension: &u})
	}
	return n, nil
}

func attachPiBridge(cmd *exec.Cmd, emit func(Event)) (func(), error) {
	dir, err := os.MkdirTemp("", "ravin-pi-*")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "ravin.ts")
	clean := func() { _ = os.Remove(path); _ = os.Remove(dir) }
	if err = os.WriteFile(path, piBridge, 0600); err != nil {
		clean()
		return nil, err
	}
	cmd.Args = append(cmd.Args, "--extension", path)
	cmd.Stderr = &piOutput{emit: emit}
	return clean, nil
}
