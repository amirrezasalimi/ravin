package bridge

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"ravin/docs"
	"ravin/internal/plugins"
)

const instructions = "Ravin is the desktop client. For desktop customization, first call plugin_guide and list_plugins. Use propose_plugin for new or updated Lua packages, manage_plugin to request changes, and plugin_status to verify activation. Never grant permissions yourself."

type Review func(context.Context, string, *plugins.Proposal, string) (map[string]any, error)

type guideArgs struct {
	Topic string `json:"topic,omitempty" jsonschema:"Omit for the Ravin skill, use index for API topics or an exact topic heading."`
}

type statusArgs struct {
	ID string `json:"id"`
}

type manageArgs struct {
	ID     string `json:"id"`
	Action string `json:"action" jsonschema:"One of enable, disable, permissions, update, archive, delete. Opens a native request; the user makes the change."`
}

func registerAuthoring(s *mcp.Server, review Review) {
	s.AddResource(&mcp.Resource{URI: "ravin://skills/ravin/SKILL.md", Name: "Ravin plugin authoring", MIMEType: "text/markdown"},
		func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: req.Params.URI, MIMEType: "text/markdown", Text: docs.Skill}}}, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "plugin_guide", Description: "Load the Ravin skill before creating or changing desktop plugins, commands, UI, tools or activation. Includes the running version's Lua API by topic."},
		func(_ context.Context, _ *mcp.CallToolRequest, args guideArgs) (*mcp.CallToolResult, any, error) {
			text, err := guide(strings.TrimSpace(args.Topic))
			if err != nil {
				return nil, nil, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "propose_plugin", Description: "Submit complete Lua source for a new or updated Ravin package. Opens native review; only the user can install and enable it."},
		func(ctx context.Context, _ *mcp.CallToolRequest, p plugins.Proposal) (*mcp.CallToolResult, any, error) {
			if err := p.Validate(); err != nil {
				return nil, nil, err
			}
			result, err := review(ctx, p.ID, &p, "install")
			return nil, result, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "list_plugins", Description: "List current Ravin packages, local source and manifest paths, versions, states, grants, dependencies, bundled plugins, loose scripts, commands, published tools and pending proposals."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			result, err := review(ctx, "", nil, "list")
			return nil, result, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "plugin_status", Description: "Get a Ravin package's local source and manifest paths, review, activation, dependency and grant status by ID."},
		func(ctx context.Context, _ *mcp.CallToolRequest, args statusArgs) (*mcp.CallToolResult, any, error) {
			result, err := review(ctx, args.ID, nil, "status")
			return nil, result, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "manage_plugin", Description: "Request user action on an installed Ravin package in Settings. Use propose_plugin instead for updates from generated source."},
		func(ctx context.Context, _ *mcp.CallToolRequest, args manageArgs) (*mcp.CallToolResult, any, error) {
			if args.Action == "list" || args.Action == "status" {
				return nil, nil, fmt.Errorf("use list_plugins or plugin_status for inspection")
			}
			result, err := review(ctx, args.ID, nil, args.Action)
			return nil, result, err
		})
}

func guide(topic string) (string, error) {
	if topic == "" || topic == "skill" {
		return docs.Skill, nil
	}
	var headings []string
	var section strings.Builder
	found := false
	for line := range strings.SplitAfterSeq(docs.PluginAPI, "\n") {
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			if found {
				break
			}
			name := strings.TrimSpace(strings.TrimLeft(line, "#"))
			headings = append(headings, name)
			found = strings.EqualFold(name, topic)
		}
		if found {
			section.WriteString(line)
		}
	}
	if found {
		return section.String(), nil
	}
	if topic == "index" {
		return strings.Join(headings, "\n"), nil
	}
	return "", fmt.Errorf("unknown topic; choose one of: %s", strings.Join(headings, ", "))
}
