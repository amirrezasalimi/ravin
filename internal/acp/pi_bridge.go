package acp

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

//go:embed pi-bridge.ts
var piBridge []byte

type ExtensionUpdate struct {
	Lengths                         ContextLengths
	Account                         *AccountEvent
	Servers                         *ServerPanel
	Session, Kind, Key, Text, Token string
	Styled                          string `json:"-"`
}

type ContextLengths struct{ System, Schemas, CacheRead, CacheInput int64 }

type AccountEvent struct {
	Options                   []struct{ ID, Label string }
	State, URL, Code, Message string
	Providers                 []AccountProvider
}
type AccountProvider struct {
	ID, Name             string
	OAuth, APIKey, Saved bool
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

func (a *acp) finishRewind(u ExtensionUpdate) {
	if ch, ok := a.rewinds.LoadAndDelete(u.Session + ":" + u.Token); ok {
		ch.(chan string) <- u.Key
	}
}

// Match on the active branch without copying the prompt into bridge events.
func (a *acp) RewindPrompt(id, text string, skip int) error {
	token := "rewind:" + rand.Text()
	key := id + ":" + token
	ch := make(chan string, 1)
	a.rewinds.Store(key, ch)
	defer a.rewinds.Delete(key)
	if !a.ExtensionInput(id, token, fmt.Sprintf("%d:%x", skip, sha256.Sum256([]byte(text)))) {
		return fmt.Errorf("Pi session is unavailable")
	}
	select {
	case status := <-ch:
		if status == "ok" {
			return nil
		}
		return fmt.Errorf("Pi couldn't rewind this prompt. Refresh the chat and try a text-only message.")
	case <-a.done:
		return fmt.Errorf("Pi disconnected during rewind")
	case <-time.After(15 * time.Second):
		return fmt.Errorf("Pi didn't confirm the rewind. Refresh before sending.")
	}
}

// Input uses a separate inherited pipe, never an ACP prompt or shell command.
func (a *acp) ExtensionInput(id, token, key string) bool {
	if a.piKeys == nil || id == "" || token == "" || len(key) > 16384 || len(key) > 256 && !strings.HasPrefix(token, "account:") {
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
		case "reset", "status", "widget", "draft", "footer", "custom", "keys", "account", "rewind", "context":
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
