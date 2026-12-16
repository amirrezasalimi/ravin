package acp

import (
	"bytes"
	"encoding/json"
	"strings"
)

type Tool struct {
	ID, Kind, Status, Input, Output string
}

type toolUpdate struct {
	ToolCallID, Title, Kind, Status string
	Content, RawInput, RawOutput    json.RawMessage
}

func formatValue(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var buf bytes.Buffer
	if json.Indent(&buf, raw, "", "  ") != nil {
		return ""
	}
	return buf.String()
}

func (u toolUpdate) tool() *Tool {
	t := &Tool{ID: u.ToolCallID, Kind: u.Kind, Status: u.Status, Input: formatValue(u.RawInput)}
	var call struct{ Command string }
	if json.Unmarshal(u.RawInput, &call) == nil && call.Command != "" {
		t.Input = call.Command
	}
	var parts []struct {
		Type, Path, OldText, NewText string
		Content                      struct{ Text string }
	}
	var lines []string
	if json.Unmarshal(u.Content, &parts) == nil {
		for _, part := range parts {
			switch part.Type {
			case "content":
				if part.Content.Text != "" {
					lines = append(lines, part.Content.Text)
				}
			case "diff":
				lines = append(lines, part.Path+"\n- "+strings.ReplaceAll(part.OldText, "\n", "\n- ")+"\n+ "+strings.ReplaceAll(part.NewText, "\n", "\n+ "))
			}
		}
	}
	t.Output = strings.Join(lines, "\n")
	if t.Output == "" {
		t.Output = formatValue(u.RawOutput)
	}
	return t
}

func (t *Tool) Merge(update *Tool) {
	if update.Kind != "" {
		t.Kind = update.Kind
	}
	if update.Status != "" {
		t.Status = update.Status
	}
	if update.Input != "" {
		t.Input = update.Input
	}
	if update.Output != "" {
		t.Output = update.Output
	}
}
