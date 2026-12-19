// Package bridge exposes trusted desktop plugin tools to local MCP clients.
package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"ravin/internal/plugins"
)

type Bridge struct {
	Socket string
	server *mcp.Server
	names  []string
}

func Start(ctx context.Context, root string, review Review, control Control) (*Bridge, error) {
	dir, err := os.MkdirTemp(root, "mcp-")
	if err != nil {
		return nil, err
	}
	b := &Bridge{Socket: filepath.Join(dir, "tools.sock"), server: mcp.NewServer(&mcp.Implementation{Name: "ravin", Version: "1"}, &mcp.ServerOptions{Instructions: instructions})}
	registerAuthoring(b.server, review)
	registerACP(b.server, control)
	l, err := net.Listen("unix", b.Socket)
	if err != nil {
		os.Remove(dir)
		return nil, err
	}
	go func() { <-ctx.Done(); l.Close(); os.Remove(dir) }()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				b.server.Run(ctx, &mcp.IOTransport{Reader: c, Writer: c, MaxLineLength: 1 << 20})
			}()
		}
	}()
	return b, nil
}

type Call func(context.Context, string, map[string]any) (json.RawMessage, error)

// Replace also notifies connected clients that their tool catalogs are stale.
func (b *Bridge) Replace(tools []plugins.Tool, call Call) {
	if len(b.names) > 0 {
		b.server.RemoveTools(b.names...)
	}
	b.names = nil
	for _, tool := range tools {
		fields := map[string]any{}
		required := []string{}
		for _, arg := range tool.Input {
			fields[arg.Name] = map[string]string{"type": arg.Kind}
			required = append(required, arg.Name)
		}
		sort.Strings(required)
		schema := map[string]any{"type": "object", "properties": fields, "required": required, "additionalProperties": false}
		if tool.Schema != nil {
			schema = tool.Schema
		}
		mcp.AddTool(b.server, &mcp.Tool{Name: tool.Name, Description: tool.Description, InputSchema: schema},
			func(ctx context.Context, _ *mcp.CallToolRequest, args map[string]any) (*mcp.CallToolResult, any, error) {
				value, err := call(ctx, tool.Name, args)
				if err != nil {
					return nil, nil, err
				}
				if len(value) > 0 && value[0] == '{' {
					return nil, value, nil
				}
				return nil, map[string]any{"value": value}, nil
			})
		b.names = append(b.names, tool.Name)
	}
}

// Relay is the stdio entry point. ACP launches it with an explicit instance;
// a standalone client can omit the socket when one desktop is running.
func Relay(root, path string) error {
	paths := []string{path}
	if path == "" {
		paths, _ = filepath.Glob(filepath.Join(root, "mcp-*", "tools.sock"))
	}
	var conn net.Conn
	for _, p := range paths {
		c, err := net.Dial("unix", p)
		if err != nil {
			continue
		}
		defer c.Close()
		if conn != nil {
			return fmt.Errorf("multiple Ravin instances: specify the socket after -mcp")
		}
		conn = c
	}
	if conn == nil {
		return fmt.Errorf("no running Ravin tool bridge")
	}
	go func() { io.Copy(conn, os.Stdin); conn.(*net.UnixConn).CloseWrite() }()
	_, err := io.Copy(os.Stdout, conn)
	return err
}
