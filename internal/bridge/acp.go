package bridge

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type ACPAction struct {
	Action   string `json:"action" jsonschema:"new, open, refresh, fork, prompt, cancel, configure, rename, archive or delete. Delete opens native confirmation."`
	Provider string `json:"provider"`
	Tab      int    `json:"tab"`
	Session  string `json:"session"`
	ID       string `json:"id,omitempty" jsonschema:"Destination session for open or selector ID for configure"`
	Value    string `json:"value,omitempty" jsonschema:"Choice value for configure"`
	Text     string `json:"text,omitempty" jsonschema:"Prompt text or new session title for rename"`
}

type Control func(context.Context, *ACPAction, bool) (map[string]any, error)

func registerACP(server *mcp.Server, control Control) {
	mcp.AddTool(server, &mcp.Tool{Name: "acp_status", Description: "Inspect the active Ravin tab, ACP connection, capabilities, commands and selector choices. Optionally include cached session metadata for this project."},
		func(ctx context.Context, _ *mcp.CallToolRequest, args struct {
			Sessions bool `json:"sessions,omitempty"`
		}) (*mcp.CallToolResult, any, error) {
			result, err := control(ctx, nil, args.Sessions)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "acp_action", Description: "Control the active Ravin chat. Copy provider, tab and session from acp_status. Use only on user request. Accepted means dispatched; check status for completion."},
		func(ctx context.Context, _ *mcp.CallToolRequest, args ACPAction) (*mcp.CallToolResult, any, error) {
			if args.Action == "" {
				return nil, nil, fmt.Errorf("expected an ACP action")
			}
			result, err := control(ctx, &args, false)
			return nil, result, err
		})
}
