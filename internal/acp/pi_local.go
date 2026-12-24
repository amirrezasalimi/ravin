package acp

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"ravin/internal/background"
	"regexp"
	"slices"
	"strings"
)

type LocalExtension struct {
	Removable          bool
	Name, Source       string
	Commands, Features []string
}

var commandLiteral = regexp.MustCompile(`\.registerCommand\s*\(\s*["']([\w:.-]+)["']`)
var uiCall = regexp.MustCompile(`\.(registerShortcut|setWidget|setStatus|setFooter|custom|setEditorText|registerTool)\s*\(`)

// Static hints only: runtime registration can depend on configuration. Never
// import package modules or treat a literal as an available session command.
func inspectPi(ctx context.Context, root string, x *LocalExtension) {
	budget := int64(4 << 20)
	files := 0
	features := map[string]string{"registerShortcut": "Shortcuts", "setWidget": "Widgets", "setStatus": "Status", "setFooter": "Footer", "custom": "Custom UI", "setEditorText": "Editor", "registerTool": "Tools"}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		files++
		if ctx.Err() != nil || files > 500 || budget <= 0 {
			return fs.SkipAll
		}
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "test" || d.Name() == "examples") {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !piScript(path) {
			return nil
		}
		f, e := os.Open(path)
		if e != nil {
			return nil
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, min(budget, 1<<20)))
		budget -= int64(len(b))
		if e != nil {
			return nil
		}
		for _, m := range commandLiteral.FindAllSubmatch(b, 128) {
			x.Commands = append(x.Commands, string(m[1]))
		}
		for _, m := range uiCall.FindAllSubmatch(b, 128) {
			x.Features = append(x.Features, features[string(m[1])])
		}
		return nil
	})
	slices.Sort(x.Commands)
	x.Commands = slices.Compact(x.Commands)
	slices.Sort(x.Features)
	x.Features = slices.Compact(x.Features)
}

func piScript(path string) bool {
	return !strings.HasSuffix(path, ".d.ts") && slices.Contains([]string{".js", ".ts", ".mjs", ".mts"}, filepath.Ext(path))
}

func (p Package) piExtensions(ctx context.Context) ([]LocalExtension, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	user, _, err := resourceConfigs["pi-bolt"].roots(home, home)
	if err != nil {
		return nil, err
	}
	cmd := background.CommandContext(ctx, p.command, "list", "--no-approve")
	cmd.Dir = home
	out, listErr := cmd.Output()
	var result []LocalExtension
	var source string
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.HasPrefix(line, "    ") && source != "" {
			root := strings.TrimSpace(line)
			if !filepath.IsAbs(root) {
				continue
			}
			name := strings.TrimPrefix(source, "npm:")
			if i := strings.LastIndex(name, "@"); i > 0 && strings.HasPrefix(source, "npm:") {
				name = name[:i]
				source = "npm:" + name
			}
			x := LocalExtension{Name: name, Source: source, Removable: npmExtension.MatchString(source) || gitExtension.MatchString(source)}
			inspectPi(ctx, root, &x)
			result = append(result, x)
			source = ""
		} else if strings.HasPrefix(line, "  ") {
			source = strings.TrimSpace(line)
		}
	}
	dir := filepath.Join(user, "extensions")
	files, e := os.ReadDir(dir)
	if e != nil && !os.IsNotExist(e) {
		return result, e
	}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".") || (!f.IsDir() && !piScript(f.Name())) {
			continue
		}
		x := LocalExtension{Name: f.Name(), Source: "Local file"}
		inspectPi(ctx, filepath.Join(dir, f.Name()), &x)
		result = append(result, x)
	}
	return result, listErr
}
