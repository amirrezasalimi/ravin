package acp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/tailscale/hujson"
)

type ResourceConfig struct {
	roots func(string, string) (string, string, error)
	pi    bool
	Hint  string
}

var resourceConfigs = map[string]ResourceConfig{
	Default: {roots: func(home, dir string) (string, string, error) {
		path, err := openCodeConfigPath()
		return filepath.Dir(path), filepath.Join(dir, ".opencode"), err
	}, Hint: "OpenCode watches configuration changes. Use /mcps in OpenCode to sign in."},
	"pi-bolt": {pi: true, roots: func(home, dir string) (string, string, error) {
		user := os.Getenv("PI_CODING_AGENT_DIR")
		if user == "" {
			user = filepath.Join(home, ".pi", "agent")
		}
		if strings.HasPrefix(user, "~/") {
			user = filepath.Join(home, user[2:])
		}
		return user, filepath.Join(dir, ".pi"), nil
	}, Hint: "Pi-Bolt uses trusted projects only. Start a new session after changes. Use /mcp in Pi-Bolt to sign in."},
}

type Resource struct {
	Name, Detail, Path string
	Enabled, Shared    bool
	marker             string
	info               os.FileInfo
}

type ResourceList struct {
	projectDir string
	Items      []Resource
	Target     string
	Skills     bool
	config     ResourceConfig
}

func (cfg ResourceConfig) List(dir string, project, skills bool) (ResourceList, error) {
	l := ResourceList{Skills: skills, config: cfg}
	if cfg.roots == nil {
		return l, errors.New("Provider does not expose local settings")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return l, err
	}
	user, local, err := cfg.roots(home, dir)
	if err != nil {
		return l, err
	}
	root, base := user, home
	if project {
		root, base = local, dir
		l.projectDir = dir
	}
	if !filepath.IsAbs(root) {
		return l, errors.New("Expected an absolute settings directory")
	}
	if skills {
		l.Target = filepath.Join(root, "skills")
		paths := []string{l.Target, filepath.Join(base, ".agents", "skills")}
		if !cfg.pi {
			paths = append(paths, filepath.Join(base, ".claude", "skills"))
		}
		for _, p := range paths {
			if err := l.scanSkills(p); err != nil {
				return l, err
			}
		}
		return l, nil
	}
	paths := []string{filepath.Join(root, "mcp.json")}
	if !cfg.pi {
		paths = nil
		dirs := []string{root}
		if project {
			dirs = append(dirs, dir)
		}
		for _, d := range dirs {
			p := filepath.Join(d, "opencode.json")
			paths = append(paths, p+"c", p)
		}
	}
	l.Target = paths[0]
	if !cfg.pi {
		l.Target = paths[1]
	}
	found := false
	for _, path := range paths {
		doc, err := readServers(path, cfg.pi)
		if err != nil {
			return l, err
		}
		if doc.missing {
			continue
		}
		if !found {
			l.Target = path
			found = true
		}
		for name, server := range doc.servers {
			kind := "Override"
			if server.Command != nil {
				kind = "Local"
			} else if server.URL != "" {
				kind = "Remote"
			}
			on := !server.Disabled
			if doc.flag == "enabled" {
				on = server.Enabled == nil || *server.Enabled
			}
			l.Items = append(l.Items, Resource{Name: name, Path: path, Detail: kind, Enabled: on, marker: doc.marker()})
		}
	}
	slices.SortStableFunc(l.Items, func(a, b Resource) int { return strings.Compare(a.Name, b.Name) })
	return l, nil
}

type serverEntry struct {
	Command   any
	URL, Type string
	Disabled  bool
	Enabled   *bool
}
type serverFile struct {
	doc          hujson.Value
	old          []byte
	missing      bool
	prefix, flag string
	servers      map[string]serverEntry
}

func (f serverFile) marker() string { return fmt.Sprintf("%x", sha256.Sum256(f.old)) }

func readServers(path string, pi bool) (serverFile, error) {
	f := serverFile{prefix: "/mcp/servers", flag: "disabled"}
	if pi {
		f.prefix, f.flag = "/mcpServers", "enabled"
	}
	var err error
	f.old, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		f.missing = true
		f.old = []byte("{}")
	} else if err != nil {
		return f, err
	}
	f.doc, err = hujson.Parse(f.old)
	if err != nil {
		return f, fmt.Errorf("Invalid JSON in %s", path)
	}
	if !pi && f.doc.Find("/mcp") != nil && f.doc.Find(f.prefix) == nil {
		// Legacy OpenCode stores server objects directly under mcp.
		obj, ok := f.doc.Find("/mcp").Value.(*hujson.Object)
		if !ok {
			return f, fmt.Errorf("Invalid mcp object in %s", path)
		}
		for _, m := range obj.Members {
			if _, ok := m.Value.Value.(*hujson.Object); ok {
				f.prefix, f.flag = "/mcp", "enabled"
				break
			}
		}
	}
	if node := f.doc.Find(f.prefix); node != nil {
		v := node.Clone()
		v.Standardize()
		if json.Unmarshal(v.Pack(), &f.servers) != nil || f.servers == nil {
			return f, fmt.Errorf("Invalid MCP servers in %s", path)
		}
	}
	return f, nil
}

func (f serverFile) patch(path, name, op, suffix string, value any) error {
	key := strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
	change := map[string]any{"op": op, "path": f.prefix + "/" + key + suffix}
	if op != "remove" {
		change["value"] = value
		if f.doc.Find(f.prefix) == nil {
			change["path"], change["value"] = f.prefix, map[string]any{name: value}
			if f.prefix == "/mcp/servers" && f.doc.Find("/mcp") == nil {
				change["path"], change["value"] = "/mcp", map[string]any{"servers": change["value"]}
			}
		}
	}
	data, err := json.Marshal([]any{change})
	if err != nil {
		return err
	}
	if err = f.doc.Patch(data); err != nil {
		return err
	}
	return writeOpenCodeConfig(path, f.old, f.missing, f.doc)
}

var resourceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`)

// A checkout must not redirect project changes into global settings via links.
func (l ResourceList) checkPath(path string) error {
	if l.projectDir == "" {
		return nil
	}
	rel, err := filepath.Rel(l.projectDir, path)
	if err != nil || !filepath.IsLocal(rel) {
		return errors.New("Expected a path inside the project")
	}
	p := l.projectDir
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		p = filepath.Join(p, part)
		st, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("Cannot edit linked project path: %s", p)
		}
	}
	return nil
}

func (l ResourceList) Add(name, body string) error {
	if err := l.checkPath(l.Target); err != nil {
		return err
	}
	if !resourceName.MatchString(name) {
		return errors.New("Use a short name with letters, digits, dots, underscores or hyphens")
	}
	for _, r := range l.Items {
		if r.Name == name {
			return errors.New("That name is already installed")
		}
	}
	if l.Skills {
		return l.installSkill(name, body)
	}
	f, err := readServers(l.Target, l.config.pi)
	if err != nil {
		return err
	}
	if _, ok := f.servers[name]; ok {
		return errors.New("Server already exists")
	}
	var entry serverEntry
	if json.Unmarshal([]byte(body), &entry) != nil {
		return errors.New("Enter a single JSON server object")
	}
	remote := entry.URL != ""
	if remote {
		u, err := url.Parse(entry.URL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || entry.Command != nil {
			return errors.New("Provide an HTTP(S) URL without a command")
		}
	} else if l.config.pi {
		if cmd, ok := entry.Command.(string); !ok || cmd == "" {
			return errors.New("Enter a command string or URL")
		}
	} else {
		args, ok := entry.Command.([]any)
		if !ok || len(args) == 0 {
			return errors.New("Enter a command array or URL")
		}
		for _, arg := range args {
			if _, ok := arg.(string); !ok {
				return errors.New("Command arguments must be strings")
			}
		}
	}
	if !l.config.pi && ((remote && entry.Type != "remote") || (!remote && entry.Type != "local")) {
		return errors.New("Set type to remote for URLs or local for commands")
	}
	return f.patch(l.Target, name, "add", "", json.RawMessage(body))
}

func (l ResourceList) RemoteDefinition(endpoint string) string {
	entry := map[string]string{"url": endpoint}
	if !l.config.pi {
		entry["type"] = "remote"
	}
	body, _ := json.MarshalIndent(entry, "", "  ")
	return string(body)
}

func (l ResourceList) Example(remote bool) string {
	if l.Skills {
		return "---\nname: my-skill\ndescription: Describe when to use this skill\n---\n\n"
	}
	if l.config.pi {
		if remote {
			return `{"url":"https://example.com/mcp"}`
		}
		return `{"command":"my-server","args":[]}`
	}
	if remote {
		return `{"type":"remote","url":"https://example.com/mcp"}`
	}
	return `{"type":"local","command":["my-server"]}`
}

func (l ResourceList) Change(r Resource, remove bool, trash func(string) error) error {
	if l.Skills {
		if err := l.checkPath(filepath.Dir(r.Path)); err != nil {
			return err
		}
		if !remove {
			if err := l.checkPath(filepath.Dir(r.marker)); err != nil {
				return err
			}
		}
		return r.changeSkill(remove, trash)
	}
	if err := l.checkPath(r.Path); err != nil {
		return err
	}
	f, err := readServers(r.Path, l.config.pi)
	if err != nil {
		return err
	}
	if f.marker() != r.marker {
		return errors.New("Configuration changed. Refresh before editing.")
	}
	if remove {
		return f.patch(r.Path, r.Name, "remove", "", nil)
	}
	value := !r.Enabled
	if f.flag == "disabled" {
		value = r.Enabled
	}
	return f.patch(r.Path, r.Name, "add", "/"+f.flag, value)
}
