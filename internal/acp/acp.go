package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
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
	rewinds sync.Map
	piKeys  chan []string
	cleanup func()
	servers []MCPServer
	cmd     *exec.Cmd
	input   io.WriteCloser
	output  *bufio.Scanner
	pending map[string]*pendingCall
	streams map[string]*pendingCall
	readErr error
	done    chan struct{}
	closed  sync.Once
	dead    atomic.Bool
	mu      sync.Mutex // cancel and permission replies may run alongside a prompt
	rpc     sync.Mutex // protects call registration, IDs and disconnect
	id      int
	caps    Capabilities
	emit    func(Event)
}

type pendingCall struct {
	*callWatch
	incoming chan packet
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
	a := &acp{cmd: cmd, input: in, output: bufio.NewScanner(out), emit: emit}
	var cleanup func()
	var keyWriter *os.File
	if spec.piUI {
		cleanup, err = attachPiBridge(cmd, func(e Event) {
			if u := e.Extension; u != nil && u.Kind == "rewind" {
				a.finishRewind(*u)
				return
			}
			emit(e)
		})
		if err != nil {
			return nil, err
		}
		cmd.WaitDelay = time.Second
		reader, writer, e := os.Pipe()
		if e != nil {
			cleanup()
			return nil, e
		}
		defer reader.Close()
		cmd.ExtraFiles = append(cmd.ExtraFiles, reader)
		keyWriter = writer
		remove := cleanup
		cleanup = func() { writer.Close(); remove() }
	}
	if err = cmd.Start(); err != nil {
		if cleanup != nil {
			cleanup()
		}
		return nil, err
	}
	a.cleanup = cleanup
	a.servers = append([]MCPServer{}, spec.MCPServers...)
	a.output.Buffer(nil, 32<<20)
	a.pending = make(map[string]*pendingCall)
	a.streams = make(map[string]*pendingCall)
	a.done = make(chan struct{})
	if keyWriter != nil {
		a.piKeys = make(chan []string, 32)
		go func() {
			enc := json.NewEncoder(keyWriter)
			for {
				select {
				case <-a.done:
					return
				case input := <-a.piKeys:
					if enc.Encode(input) != nil {
						return
					}
				}
			}
		}()
	}
	go a.readLoop()
	var init struct {
		AgentCapabilities struct {
			LoadSession         bool
			PromptCapabilities  struct{ Image, EmbeddedContext bool }
			SessionCapabilities struct{ List, Fork, Resume, Delete *struct{} }
		}
	}
	clientCaps := object{"elicitation": object{"form": object{}}, "session": object{"compaction": object{}, "notices": object{}}}
	if err = a.call("initialize", object{"protocolVersion": 1, "clientCapabilities": clientCaps, "clientInfo": object{"name": "ravin", "version": "0.1"}}, &init); err != nil {
		a.Close()
		return nil, err
	}
	c := init.AgentCapabilities
	a.caps = Capabilities{List: c.SessionCapabilities.List != nil, Load: c.LoadSession, Fork: c.SessionCapabilities.Fork != nil, Resume: c.SessionCapabilities.Resume != nil}
	a.caps.Image = c.PromptCapabilities.Image
	a.caps.Delete = c.SessionCapabilities.Delete != nil
	a.caps.EmbeddedContext = c.PromptCapabilities.EmbeddedContext
	if spec.canSteer != nil {
		a.caps.Steer = spec.canSteer(ctx, cwd)
	}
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
		if a.cleanup != nil {
			a.cleanup()
		}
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

func (a *acp) Delete(id string) error {
	return a.call("session/delete", object{"sessionId": id}, nil)
}

func (a *acp) Resume(id, cwd string) error {
	var result configuration
	if err := a.call("session/resume", object{"sessionId": id, "cwd": cwd, "mcpServers": a.servers}, &result); err != nil {
		return err
	}
	a.publish(id, result)
	return nil
}

func (a *acp) Load(id, cwd string) ([]Event, error) {
	var events []Event
	var result configuration
	err := a.request("session/load", object{"sessionId": id, "cwd": cwd, "mcpServers": a.servers}, &result, func(e Event) { events = append(events, e) })
	if err == nil {
		a.publish(id, result)
	}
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

// ReloadSession keeps command output out of the transcript. Selector and
// command updates still travel through the normal session update channel.
func (a *acp) ReloadSession(id, command string) error {
	var result struct{ StopReason string }
	err := a.request("session/prompt", object{"sessionId": id, "prompt": []object{{"type": "text", "text": "/" + command}}}, &result, func(e Event) {
		if e.Role != "Agent" && e.Role != "You" {
			a.emit(e)
		}
	})
	if err == nil && result.StopReason != "end_turn" && result.StopReason != "" {
		return fmt.Errorf("Reload stopped: %s", result.StopReason)
	}
	return err
}

func (a *acp) Cancel(id string) error {
	a.rpc.Lock()
	w := a.streams[id]
	a.rpc.Unlock()
	if w != nil {
		w.signal(w.cancel)
	}
	return a.write(object{"method": "session/cancel", "params": object{"sessionId": id}})
}

func (a *acp) call(method string, p object, result any) error {
	return a.request(method, p, result, a.emit)
}

// Responses carry request IDs, but transcript updates carry only session IDs.
// Keep one ordered stream per session, including during history replay.
func (a *acp) request(method string, p object, result any, emit func(Event)) (err error) {
	id, _ := p["sessionId"].(string)
	stream := method == "session/load" || method == "session/prompt"
	a.rpc.Lock()
	if a.dead.Load() {
		a.rpc.Unlock()
		return fmt.Errorf("ACP %s: agent disconnected", method)
	}
	if stream && a.streams[id] != nil {
		a.rpc.Unlock()
		return fmt.Errorf("ACP %s: session already active", method)
	}
	a.id++
	number := a.id
	key := fmt.Sprint(number)
	w := &pendingCall{newCallWatch(id), make(chan packet, 16)}
	a.pending[key] = w
	if stream {
		a.streams[id] = w
	}
	a.rpc.Unlock()
	idle := 2 * time.Minute
	if method == "session/prompt" {
		idle = 5 * time.Minute
	}
	go w.run(idle, a.Close)
	defer func() {
		a.rpc.Lock()
		delete(a.pending, key)
		if stream {
			delete(a.streams, id)
		}
		a.rpc.Unlock()
		close(w.stop)
		if elapsed := <-w.finished; elapsed > 0 {
			err = fmt.Errorf("ACP %s timed out after %s without a response: %w", method, elapsed, context.DeadlineExceeded)
		} else if err != nil {
			err = fmt.Errorf("ACP %s: %w", method, err)
		}
	}()
	if err := a.write(object{"method": method, "params": p, "id": number}); err != nil {
		return err
	}
	for m := range w.incoming {
		switch m.Method {
		case "session/update":
			u := m.Params.Update
			if u.SessionUpdate == "tool_call" || u.SessionUpdate == "tool_call_update" {
				emit(Event{SessionID: id, Role: "Tool", Text: u.Title, Tool: u.toolUpdate.tool()})
				continue
			}
			var c struct{ Text string }
			json.Unmarshal(u.Content, &c)
			switch u.SessionUpdate {
			case "compaction_update":
				e := Event{SessionID: id, Role: "Compaction", MessageID: u.CompactionID, Compaction: u.Status}
				switch u.Status {
				case "in_progress":
					e.Compaction = "running"
				case "completed":
					for _, block := range u.Summary {
						e.Text += block.Text
					}
				case "failed", "cancelled":
					e.Text = u.Error
				default:
					continue
				}
				emit(e)
			case "user_message_chunk":
				emit(Event{SessionID: id, Role: "You", Text: c.Text, MessageID: u.MessageID})
			case "agent_message_chunk":
				emit(Event{SessionID: id, Role: "Agent", Text: c.Text, MessageID: u.MessageID})
			case "agent_thought_chunk":
				emit(Event{SessionID: id, Role: "Thought", Text: c.Text})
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
			requestID := m.ID
			t := m.Params.ToolCall
			detail := string(t.RawInput)
			if detail == "null" || detail == "{}" {
				detail = ""
			}
			for _, block := range t.Content {
				if block.Content.Type == "text" {
					detail = strings.TrimSpace(detail + "\n" + block.Content.Text)
				}
			}
			a.emit(Event{SessionID: id, Role: "Permission", Text: t.Title + "\n" + detail, Options: m.Params.Options, Answer: func(selected string) {
				outcome := object{"outcome": "cancelled"}
				if selected != "" {
					outcome = object{"outcome": "selected", "optionId": selected}
				}
				w.signal(w.resume)
				if err := a.write(object{"id": requestID, "result": object{"outcome": outcome}}); err != nil {
					a.Close()
				}
			}})
		case "":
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
			Content  []struct{ Content struct{ Type, Text string } }
			Title    string
			RawInput json.RawMessage
		}
		Update struct {
			MessageID                        string
			Used, Size                       int64
			Cost                             *Cost
			CompactionID, Error, Description string
			Summary                          []struct{ Text string }
			configuration
			AvailableCommands []Command
			SessionUpdate     string
			UpdatedAt         string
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
	defer func() {
		a.rpc.Lock()
		a.dead.Store(true)
		for _, w := range a.pending {
			close(w.incoming)
		}
		a.rpc.Unlock()
	}()
	for a.output.Scan() {
		var m packet
		if err := json.Unmarshal(a.output.Bytes(), &m); err != nil {
			a.readErr = err
			return
		}
		a.rpc.Lock()
		w := a.streams[m.Params.SessionID]
		if m.Method == "" {
			w = a.pending[string(m.ID)]
		}
		a.rpc.Unlock()
		if m.Method == "session/update" {
			if w != nil {
				select {
				case w.activity <- struct{}{}:
				default:
				}
			}
			u := m.Params.Update
			switch u.SessionUpdate {
			case "notice":
				a.emit(Event{SessionID: m.Params.SessionID, Role: "Notice", Text: strings.TrimSpace(u.Title + "\n" + u.Description)})
				continue
			case "session_info_update":
				id := m.Params.SessionID
				a.emit(Event{SessionID: id, SessionInfo: &Session{SessionID: id, Title: u.Title, UpdatedAt: u.UpdatedAt}})
				continue
			case "usage_update":
				a.emit(Event{SessionID: m.Params.SessionID, Usage: &Usage{Used: u.Used, Size: u.Size, Cost: u.Cost, Reported: true}})
				continue
			case "available_commands_update":
				a.emit(Event{SessionID: m.Params.SessionID, Commands: append([]Command{}, u.AvailableCommands...)})
				continue
			case "config_option_update":
				a.publish(m.Params.SessionID, u.configuration)
				continue
			case "user_message_chunk", "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update", "compaction_update":
				// Forward transcript events to the active prompt or replay.
			default:
				continue
			}
		}
		if m.Method != "" && m.Method != "session/update" && m.ID == nil {
			continue
		}
		if w == nil {
			if m.Method != "" && m.ID != nil {
				a.write(object{"id": m.ID, "error": object{"code": -32601, "message": "No active session for request"}})
			}
			continue
		}
		select {
		case w.incoming <- m:
		case <-w.stop:
		case <-a.done:
			a.readErr = context.Canceled
			return
		}
	}
	a.readErr = a.output.Err()
	if a.readErr == nil {
		a.readErr = fmt.Errorf("ACP agent disconnected")
	}
}
