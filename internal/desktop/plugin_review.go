package desktop

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"ravin/internal/plugins"
)

// MCP clients can propose source and request review, but only native clicks
// install a package or grant it capabilities.
func (a *app) reviewPlugin(ctx context.Context, id string, proposal *plugins.Proposal, action string) (map[string]any, error) {
	return a.desktopCall(ctx, func() (map[string]any, error) {
		return a.pluginRequest(id, proposal, action)
	})
}

func (a *app) desktopCall(ctx context.Context, run func() (map[string]any, error)) (map[string]any, error) {
	type reply struct {
		data map[string]any
		err  error
	}
	done := make(chan reply, 1)
	a.update(func() {
		if ctx.Err() != nil || a.ctx.Err() != nil {
			return
		}
		data, err := run()
		done <- reply{data, err}
	})
	select {
	case r := <-done:
		return r.data, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-a.ctx.Done():
		return nil, a.ctx.Err()
	}
}

func (a *app) pluginRequest(id string, proposal *plugins.Proposal, action string) (map[string]any, error) {
	data := map[string]any{"id": id, "state": "not_installed"}
	root := filepath.Join(a.configDir, "plugins")
	packages := make([]map[string]any, 0, len(a.lua.Packages))
	for _, pkg := range a.lua.Packages {
		if action != "list" && pkg.ID != id {
			continue
		}
		item := pkg.Info(filepath.Join(root, pkg.ID))
		if action == "list" {
			packages = append(packages, item)
			continue
		}
		data = item
		break
	}
	switch action {
	case "list":
		tools := make([]string, 0, len(a.lua.Tools))
		for _, tool := range a.lua.Tools {
			tools = append(tools, tool.Name)
		}
		data = map[string]any{"pluginsPath": root, "packages": packages, "bundled": a.lua.Bundled, "looseScripts": a.lua.Loose, "commands": a.lua.Commands, "tools": tools}
		if p := a.proposal; p != nil {
			data["pending"] = map[string]string{"id": p.ID, "version": p.Version}
		}
	case "status":
	case "enable", "disable", "permissions", "update", "archive", "delete", "install":
		if action == "install" && proposal == nil {
			return nil, errors.New("use a source proposal for installation")
		}
		if a.proposal != nil || a.installing {
			return nil, errors.New("a plugin is already awaiting review; ask the user to install or dismiss it first")
		}
		if proposal == nil && data["state"] == "not_installed" {
			return nil, errors.New("expected an installed package ID from list_plugins; bundled plugins and loose scripts are not managed packages")
		}
		if action == "enable" && data["state"] != "disabled" || action == "disable" && data["state"] == "disabled" {
			return data, nil
		}
		a.proposal = proposal
		a.preferences, a.section, a.reviewID, a.reviewAction = true, "Plugins", id, action
		data["reviewRequested"] = action
	default:
		return nil, errors.New("expected enable, disable, permissions, update, archive or delete")
	}
	if p := a.proposal; p != nil && p.ID == id {
		data["state"], data["proposedVersion"] = "pending_review", p.Version
	}
	return data, nil
}

func (a *app) proposalView(c *ui.Context, p *plugins.Proposal) {
	label, replace := "Install", ""
	if slices.ContainsFunc(a.lua.Packages, func(pkg plugins.Package) bool { return pkg.ID == p.ID }) {
		label, replace = "Update", p.ID
	}
	desc := "Agent proposal · Review before installing. Activation is separate."
	if len(p.Permissions) > 0 {
		desc += "\nRequests: " + strings.Join(p.Permissions, ", ")
	}
	if len(p.Requires) > 0 {
		desc += "\nRequires: " + strings.Join(p.Requires, ", ")
	}
	setting(c, p.ID+" "+p.Version, desc, func() {
		if chip(c.Key("dismiss"), "Dismiss").Disabled(a.installing).Clicked() {
			a.proposal, a.reviewID = nil, ""
		}
		if chip(c.Key("install"), label).Disabled(a.installing).Clicked() {
			a.installing = true
			dir := a.configDir
			go func() {
				err := p.Install(dir, replace)
				a.update(func() {
					a.installing = false
					if err != nil {
						a.scriptError = err.Error()
						return
					}
					a.proposal = nil
					a.reviewAction = "enable"
				})
			}()
		}
	})
	ui.Scroll(c.Key("source")).FillWidth().MaxHeight(220).Padding(12).Background(canvas).Children(func() {
		ui.Text(c, p.MainLua).Direction(ui.LeftToRight).Selectable().Font("Menlo").FontSize(12).FillWidth().Shrink(0).TextColor(ink)
	})
}
