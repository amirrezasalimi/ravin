package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ravin/internal/background"
)

type object = map[string]any
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type MCPServer struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Env     []EnvVar `json:"env"`
}
type acp struct {
	servers  []MCPServer
	cmd      *exec.Cmd
	input    io.WriteCloser
	output   *bufio.Scanner
	incoming chan packet
	readErr  error
	done     chan struct{}
	closed   sync.Once
	dead     atomic.Bool
	active   atomic.Pointer[callWatch]
	mu       sync.Mutex // cancel and permission replies may run alongside a prompt
	rpc      sync.Mutex // background resume shares the response stream with foreground calls
	id       int
	caps     Capabilities
	replay   []Event
	emit     func(Event)
}

func (spec Provider) Connect(ctx context.Context, cwd string, emit func(Event)) (Harness, error) {
	cmd := background.CommandContext(ctx, spec.command, spec.args...)
	cmd.Dir = cwd
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	a := &acp{cmd: cmd, input: in, output: bufio.NewScanner(out), emit: emit}
	a.servers = append([]MCPServer{}, spec.MCPServers...)
	a.output.Buffer(nil, 32<<20)
	a.incoming = make(chan packet, 16)
	a.done = make(chan struct{})
	go a.readLoop()
	var init struct {
		AgentCapabilities struct {
			LoadSession         bool
			PromptCapabilities  struct{ Image, EmbeddedContext bool }
			SessionCapabilities struct{ List, Fork, Resume *struct{} }
		}
	}
	clientCaps := object{"elicitation": object{"form": object{}}}
	if err = a.call("initialize", object{"protocolVersion": 1, "clientCapabilities": clientCaps, "clientInfo": object{"name": "ravin", "version": "0.1"}}, &init); err != nil {
		a.Close()
		return nil, err
	}
	c := init.AgentCapabilities
	a.caps = Capabilities{List: c.SessionCapabilities.List != nil, Load: c.LoadSession, Fork: c.SessionCapabilities.Fork != nil, Resume: c.SessionCapabilities.Resume != nil}
	a.caps.Image = c.PromptCapabilities.Image
	a.caps.EmbeddedContext = c.PromptCapabilities.EmbeddedContext
	return a, nil
}

func (a *acp) Capabilities() Capabilities { return a.caps }

func (a *acp) Disconnected() bool { return a.dead.Load() }

func (a *acp) Close() {
	a.closed.Do(func() {
		a.dead.Store(true)
		close(a.done)
		a.cmd.Process.Kill()
		a.input.Close()
		a.cmd.Wait()
	})
}

func (a *acp) write(msg object) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	msg["jsonrpc"] = "2.0"
	return json.NewEncoder(a.input).Encode(msg)
}

func (a *acp) List(cwd string) ([]Session, error) {
	p := object{}
	if cwd != "" {
		p["cwd"] = cwd
	}
	var rows []Session
	seen := map[string]bool{}
	for {
		var r struct {
			Sessions   []Session
			NextCursor string
		}
		if err := a.call("session/list", p, &r); err != nil {
			return nil, err
		}
		rows = append(rows, r.Sessions...)
		if r.NextCursor == "" {
			return rows, nil
		}
		if seen[r.NextCursor] {
			return nil, fmt.Errorf("repeated session cursor")
		}
		seen[r.NextCursor] = true
		p["cursor"] = r.NextCursor
	}
}

func (a *acp) New(cwd string) (string, error) { return a.create("session/new", "", cwd) }

func (a *acp) Fork(id, cwd string) (string, error) { return a.create("session/fork", id, cwd) }

func (a *acp) Resume(id, cwd string) error {
	var result configuration
	if err := a.call("session/resume", object{"sessionId": id, "cwd": cwd, "mcpServers": a.servers}, &result); err != nil {
		return err
	}
	a.publish(id, result)
	return nil
}

func (a *acp) Load(id, cwd string) ([]Event, error) {
	a.replay = nil
	var result configuration
	err := a.call("session/load", object{"sessionId": id, "cwd": cwd, "mcpServers": a.servers}, &result)
	if err == nil {
		a.publish(id, result)
	}
	events := a.replay
	a.replay = nil
	return events, err
}

func (a *acp) create(method, id, cwd string) (string, error) {
	p := object{"cwd": cwd, "mcpServers": a.servers}
	if id != "" {
		p["sessionId"] = id
	}
	var r struct {
		SessionID string
		configuration
	}
	if err := a.call(method, p, &r); err != nil {
		return "", err
	}
	if r.SessionID == "" || r.SessionID == id {
		return "", fmt.Errorf("%s: expected a new session ID", method)
	}
	a.publish(r.SessionID, r.configuration)
	return r.SessionID, nil
}

func (a *acp) Prompt(id, text string, files []Attachment) (Generation, error) {
	var result struct {
		StopReason string
		Usage      struct{ OutputTokens int64 }
	}
	blocks, err := a.promptBlocks(text, files)
	if err != nil {
		return Generation{}, err
	}
	if err := a.call("session/prompt", object{"sessionId": id, "prompt": blocks}, &result); err != nil {
		return Generation{}, err
	}
	switch result.StopReason {
	case "cancelled":
		return Generation{}, context.Canceled
	case "end_turn", "":
		return Generation{OutputTokens: result.Usage.OutputTokens, Turn: true}, nil
	default:
		return Generation{}, fmt.Errorf("turn stopped: %s", result.StopReason)
	}
}

func (a *acp) Cancel(id string) error {
	if w := a.active.Load(); w != nil && w.id == id {
		w.signal(w.cancel)
	}
	return a.write(object{"method": "session/cancel", "params": object{"sessionId": id}})
}

// One active call per connection. Handle interleaved agent requests before the response.
func (a *acp) call(method string, p object, result any) (err error) {
	a.rpc.Lock()
	defer a.rpc.Unlock()
	if a.dead.Load() {
		return fmt.Errorf("ACP %s: agent disconnected", method)
	}
	id, _ := p["sessionId"].(string)
	idle := 2 * time.Minute
	if method == "session/prompt" {
		idle = 5 * time.Minute
	}
	w := newCallWatch(id)
	a.active.Store(w)
	go w.run(idle, a.Close)
	defer func() {
		a.active.Store(nil)
		close(w.stop)
		if elapsed := <-w.finished; elapsed > 0 {
			err = fmt.Errorf("ACP %s timed out after %s without a response: %w", method, elapsed, context.DeadlineExceeded)
		} else if err != nil {
			err = fmt.Errorf("ACP %s: %w", method, err)
		}
	}()
	a.id++
	if err := a.write(object{"method": method, "params": p, "id": a.id}); err != nil {
		return err
	}
	for m := range a.incoming {
		switch m.Method {
		case "session/update":
			if m.Params.SessionID != p["sessionId"] || (method != "session/load" && method != "session/prompt") {
				continue
			}
			emit := a.emit
			if method == "session/load" {
				emit = func(e Event) { a.replay = append(a.replay, e) }
			}
			u := m.Params.Update
			if u.SessionUpdate == "tool_call" || u.SessionUpdate == "tool_call_update" {
				emit(Event{Role: "Tool", Text: u.Title, Tool: u.toolUpdate.tool()})
				continue
			}
			var c struct{ Text string }
			json.Unmarshal(u.Content, &c)
			switch u.SessionUpdate {
			case "user_message_chunk":
				emit(Event{Role: "You", Text: c.Text, MessageID: u.MessageID})
			case "agent_message_chunk":
				emit(Event{Role: "Agent", Text: c.Text, MessageID: u.MessageID})
			case "agent_thought_chunk":
				emit(Event{Role: "Thought", Text: c.Text})
			}
		case "elicitation/create":
			form := parseForm(m.Params.RequestedSchema)
			if form == nil || (m.Params.Mode != "" && m.Params.Mode != "form") || method != "session/prompt" || m.Params.SessionID != id {
				if err := a.write(object{"id": m.ID, "result": object{"action": "decline"}}); err != nil {
					return err
				}
				continue
			}
			w.signal(w.pause)
			form.Message = m.Params.Message
			form.ToolCallID = m.Params.ToolCallID
			form.Reply = func(content map[string]any) {
				result := object{"action": "decline"}
				if content != nil {
					result = object{"action": "accept", "content": content}
				}
				w.signal(w.resume)
				if err := a.write(object{"id": m.ID, "result": result}); err != nil {
					a.Close()
				}
			}
			a.emit(Event{SessionID: id, Role: "Question", Form: form})
		case "session/request_permission":
			w.signal(w.pause)
			id := m.ID
			t := m.Params.ToolCall
			a.emit(Event{Role: "Permission", Text: t.Title + "\n" + string(t.RawInput), Options: m.Params.Options, Answer: func(selected string) {
				outcome := object{"outcome": "cancelled"}
				if selected != "" {
					outcome = object{"outcome": "selected", "optionId": selected}
				}
				w.signal(w.resume)
				if err := a.write(object{"id": id, "result": object{"outcome": outcome}}); err != nil {
					a.Close()
				}
			}})
		case "":
			if string(m.ID) != fmt.Sprint(a.id) {
				continue
			}
			if m.Error != nil {
				return m.Error
			}
			if result != nil {
				return json.Unmarshal(m.Result, result)
			}
			return nil
		default:
			if m.ID != nil {
				a.write(object{"id": m.ID, "error": object{"code": -32601, "message": "Unsupported method"}})
			}
		}
	}
	return a.readErr
}

type packet struct {
	ID, Result json.RawMessage
	Method     string
	Error      *rpcError
	Params     struct {
		Mode, Message, ToolCallID string
		RequestedSchema           json.RawMessage
		SessionID                 string
		Options                   []Option
		ToolCall                  struct {
			Title    string
			RawInput json.RawMessage
		}
		Update struct {
			MessageID  string
			Used, Size int64
			configuration
			AvailableCommands []Command
			SessionUpdate     string
			toolUpdate
		}
	}
}

type rpcError struct {
	Code    int
	Message string
	Data    json.RawMessage
}

func AuthRequired(err error) bool {
	var rpc *rpcError
	return errors.As(err, &rpc) && rpc.Code == -32000
}

func (e *rpcError) Error() string {
	var detail string
	if json.Unmarshal(e.Data, &detail) != nil {
		var d struct{ Message, Details, Reason string }
		json.Unmarshal(e.Data, &d)
		for _, s := range []string{d.Message, d.Details, d.Reason} {
			if strings.TrimSpace(s) != "" {
				detail = s
				break
			}
		}
	}
	msg := strings.TrimSpace(e.Message)
	if detail != "" && !strings.Contains(msg, detail) {
		if msg != "" {
			msg += ": "
		}
		msg += detail
	}
	if msg == "" {
		msg = "Request failed"
	}
	return fmt.Sprintf("%s (code %d)", msg, e.Code)
}

// Command and configuration updates may arrive after the RPC returns.
// Keep reading while idle; preserve ordering for replay and prompt events.
func (a *acp) readLoop() {
	defer close(a.incoming)
	defer a.dead.Store(true)
	for a.output.Scan() {
		var m packet
		if err := json.Unmarshal(a.output.Bytes(), &m); err != nil {
			a.readErr = err
			return
		}
		if m.Method == "session/update" {
			if w := a.active.Load(); w != nil && w.id == m.Params.SessionID {
				select {
				case w.activity <- struct{}{}:
				default:
				}
			}
			u := m.Params.Update
			switch u.SessionUpdate {
			case "usage_update":
				a.emit(Event{SessionID: m.Params.SessionID, Usage: &Usage{Used: u.Used, Size: u.Size, Reported: true}})
				continue
			case "available_commands_update":
				a.emit(Event{SessionID: m.Params.SessionID, Commands: append([]Command{}, u.AvailableCommands...)})
				continue
			case "config_option_update":
				a.publish(m.Params.SessionID, u.configuration)
				continue
			case "user_message_chunk", "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update":
				// Forward transcript events to the active prompt or replay.
			default:
				continue
			}
		}
		if m.Method != "" && m.Method != "session/update" && m.ID == nil {
			continue
		}
		select {
		case a.incoming <- m:
		case <-a.done:
			return
		}
	}
	a.readErr = a.output.Err()
	if a.readErr == nil {
		a.readErr = fmt.Errorf("ACP agent disconnected")
	}
}
