package acp

import (
	"context"
	"fmt"
	"time"

	"ravin/internal/plugins"
)

type Provider struct {
	SessionAccess   func(ctx context.Context, dir, id, current, next string) (string, error)
	InstallQuota    func() error
	Quota           func(context.Context, string, string) (Quota, error)
	ActivateAccount func(context.Context, string, string, string) error
	AuthFailure     func(context.Context, string, string, time.Time) string
	RenameAccount   func(context.Context, string, string, string) error
	CompactModel    func(*string) (string, error)
	Compact         func(context.Context, string, string, func(string)) (time.Time, error)
	StopCompact     func(context.Context, string, string) (bool, error)
	canSteer        func(context.Context, string) bool
	Steer           func(ctx context.Context, dir, sessionID, text string) (messageID string, err error)
	Reload          func(context.Context, string) error
	Manage          func(context.Context, string, string, string, string) ([]Session, error)
	MCPServers      []MCPServer
	Name, command   string
	args            []string
	Edit            func(context.Context, string) Editor
	Models          func(context.Context, string) ([]Choice, error)
	History         func(context.Context, string, string, string) (Page, error)
	Usage           func(context.Context, string, string) (Usage, error)
}

type Quota struct {
	UsageURL       string
	Provider, Note string
	Accounts       []Account
	Meters         []Meter
}

type Account struct {
	Note             string
	Meters           []Meter
	ID, Label        string
	Active, ReadOnly bool
}

type Meter struct {
	Label     string  `json:"label"`
	Remaining float64 `json:"remaining"`
	ResetsAt  int64   `json:"resetsAt"`
}

const Default = "opencode"

// Register executable names here. Only the bundled startup manifest can
// advertise process arguments and extensions, never a hot-reloaded UI VM.
var Providers = map[string]Provider{}

func Register(runtime *plugins.Runtime) error {
	for key, command := range map[string]string{Default: "opencode"} {
		spec, ok := runtime.Adapters[key]
		if !ok || spec.Name == "" {
			return fmt.Errorf("missing bundled adapter %q", key)
		}
		p := scriptedProvider(key, command, spec)
		if key == Default && p.Compact != nil {
			p.CompactModel = openCodeCompactModel
			p.InstallQuota = InstallQuotaPlugin
		}
		Providers[key] = p
	}
	return nil
}

type Page struct {
	Usage  Usage
	Events []Event
	Older  string
}
type Generation struct {
	OutputTokens int64 `json:"outputTokens"`
	ElapsedMS    int64 `json:"elapsedMs"`
	Turn         bool  `json:"turn,omitempty"`
}
type Usage struct {
	Generation *Generation
	Used, Size int64
	Model      string
	Reported   bool
	Estimated  bool
}
type Capabilities struct{ List, Load, Fork, Resume, Image, EmbeddedContext, Steer bool }
type Turn struct{ ID, Text string }
type Editor interface {
	Turns(sessionID string) ([]Turn, error)
	ForkMessage(sessionID string, message Event, skip int) (string, error)
	RevertMessage(sessionID string, message Event, skip int) error
}

type Session struct{ SessionID, Title, Cwd, UpdatedAt string }
type Option struct{ Name, OptionID, Kind string }
type Command struct {
	Name, Description string
	Input             *struct{ Hint string }
}
type Event struct {
	SessionInfo  *Session
	Form         *Form
	FailedPrompt bool
	Compaction   string
	Generation   *Generation
	Usage        *Usage
	At           time.Time
	MessageID    string
	NextID       string
	Tool         *Tool
	Commands     []Command
	Settings     []Selector
	SessionID    string
	Role, Text   string
	Options      []Option
	Answer       func(string)
}

type Harness interface {
	Configure(string, Selector, string) error
	Capabilities() Capabilities
	List(cwd string) ([]Session, error)
	New(cwd string) (string, error)
	Load(id, cwd string) ([]Event, error)
	Resume(id, cwd string) error
	Fork(id, cwd string) (string, error)
	Prompt(string, string, []Attachment) (Generation, error)
	Cancel(string) error
	Close()
}
