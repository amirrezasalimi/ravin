package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ravin/internal/background"
)

type Package struct {
	Assets                      map[string][]byte `json:",omitempty"`
	IsolatedUI                  bool              `json:",omitempty"`
	Service                     string            `json:",omitempty"`
	Settings                    []Setting         `json:"-"`
	Values                      map[string]any    `json:"-"`
	ID, Version, Author, Origin string
	API                         int
	Requires, Permissions       []string
	Zeron                       json.RawMessage   `json:",omitempty"`
	Modules                     map[string]string `json:",omitempty"`
	Digest                      string            `json:"-"`
	Enabled                     bool              `json:"-"`
	Blocked                     string            `json:"-"`
	Granted                     []string          `json:"-"`
	approval                    string
}

func (p Package) Info(dir string) map[string]any {
	item := map[string]any{
		"id": p.ID, "version": p.Version, "permissions": p.Permissions, "granted": p.Granted, "requires": p.Requires,
		"path": dir, "sourcePath": filepath.Join(dir, "main.lua"), "manifestPath": filepath.Join(dir, "plugin.json"),
	}
	switch {
	case p.Blocked != "":
		item["state"], item["reason"] = "blocked", p.Blocked
	case p.Enabled:
		item["state"] = "active"
	default:
		item["state"] = "disabled"
	}
	return item
}

var packageName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,79}$`)

// Proposals are held in memory until the user chooses Install or Update.
type Proposal struct {
	ID          string   `json:"id"`
	Version     string   `json:"version"`
	MainLua     string   `json:"mainLua" jsonschema:"Complete LuaJIT plugin source, up to 128 KiB."`
	Permissions []string `json:"permissions,omitempty"`
	Requires    []string `json:"requires,omitempty"`
}

func (p Proposal) Validate() error {
	if !packageName.MatchString(p.ID) || !packageName.MatchString(p.Version) {
		return fmt.Errorf("invalid package id or version")
	}
	if strings.TrimSpace(p.MainLua) == "" || len(p.MainLua) > 128<<10 || strings.ContainsRune(p.MainLua, 0) {
		return fmt.Errorf("expected nonempty Lua source up to 128 KiB")
	}
	for _, dep := range p.Requires {
		if !packageName.MatchString(dep) || dep == p.ID {
			return fmt.Errorf("invalid dependency: %q", dep)
		}
	}
	for _, grant := range p.Permissions {
		if !slices.Contains([]string{"tools", "callTools", "files.read", "settings", "panel.tabs"}, grant) &&
			!strings.HasPrefix(grant, "https:") && !strings.HasPrefix(grant, "process:/") {
			return fmt.Errorf("unknown permission: %q", grant)
		}
	}
	return checkPackageSyntax(p.MainLua)
}

func (p Proposal) Install(dir, replace string) error {
	manifest, err := json.MarshalIndent(map[string]any{
		"id": p.ID, "version": p.Version, "api": 1, "origin": "MCP proposal",
		"permissions": p.Permissions, "requires": p.Requires,
	}, "", "  ")
	if err != nil {
		return err
	}
	return installFiles(dir, replace, manifest, []byte(p.MainLua))
}

// Install only the two reviewed files. Keep replaced or removed packages
// outside the watched directory so users can recover their previous copy.
func Install(dir, src, replace string) error {
	b, err := os.ReadFile(filepath.Join(src, "plugin.json"))
	if os.IsNotExist(err) {
		p, code, err := inspectZeron(src)
		if err != nil {
			return err
		}
		manifest, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			return err
		}
		return installFiles(dir, replace, manifest, code)
	}
	if err != nil {
		return err
	}
	code, err := os.ReadFile(filepath.Join(src, "main.lua"))
	if err != nil {
		return err
	}
	return installFiles(dir, replace, b, code)
}

func installFiles(dir, replace string, b, code []byte) error {
	var p Package
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if !packageName.MatchString(p.ID) || p.API != 1 || p.Version == "" || replace != "" && replace != p.ID {
		return fmt.Errorf("invalid package id, version or API")
	}
	stage, err := os.MkdirTemp(dir, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = os.WriteFile(filepath.Join(stage, "plugin.json"), b, 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "main.lua"), code, 0600); err != nil {
		return err
	}
	dest := filepath.Join(dir, "plugins", p.ID)
	var backup string
	if replace != "" {
		backup, err = Archive(dir, replace)
		if err != nil {
			return err
		}
	} else if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("already installed; choose Update for %s", p.ID)
	}
	if err = os.Rename(stage, dest); err != nil && backup != "" {
		_ = os.Rename(backup, dest)
	}
	return err
}

// Remove from the watched tree and revoke approval before deleting files.
func Delete(dir, id string) error {
	path, err := Archive(dir, id)
	if err != nil {
		return err
	}
	return os.RemoveAll(path)
}

func Archive(dir, id string) (string, error) {
	if !packageName.MatchString(id) {
		return "", fmt.Errorf("invalid plugin id")
	}
	dst := filepath.Join(dir, "archived-plugins", fmt.Sprintf("%s-%d", id, time.Now().UnixNano()))
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return "", err
	}
	if err := os.Rename(filepath.Join(dir, "plugins", id), dst); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(dir, "grants", id))
	return dst, nil
}

func (p Package) Approve(dir string, enabled bool) error {
	if !packageName.MatchString(p.ID) {
		return fmt.Errorf("invalid plugin id")
	}
	path := filepath.Join(dir, "grants", p.ID)
	if !enabled {
		return os.Remove(path)
	}
	return p.Grant(dir, p.Permissions)
}

type approval struct {
	Digest      string
	Permissions []string
}

func (p Package) Grant(dir string, permissions []string) error {
	if !packageName.MatchString(p.ID) {
		return fmt.Errorf("invalid plugin id")
	}
	for _, key := range permissions {
		if !slices.Contains(p.Permissions, key) {
			return fmt.Errorf("undeclared capability %q", key)
		}
	}
	b, err := json.Marshal(approval{p.Digest, permissions})
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "grants", p.ID), b)
}

// A bad script must not keep a previously approved VM alive after revocation.
func (s *Runtime) Revoked(dir string) bool {
	for _, p := range s.Packages {
		if !p.Enabled || p.Blocked != "" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "grants", p.ID))
		if err != nil || string(b) != p.approval {
			return true
		}
	}
	return false
}

func atomicWrite(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Packages are trusted local code. Approval binds both the manifest and entry
// point; replacing either requires an explicit new decision.
func packages(dir string, files []source) ([]source, string, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*", "plugin.json"))
	if err != nil {
		return nil, "", err
	}
	var sig strings.Builder
	all := map[string]source{}
	var order []string
	for _, path := range names {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, "", err
		}
		var p Package
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
		if !packageName.MatchString(p.ID) || p.ID != filepath.Base(filepath.Dir(path)) || p.API != 1 || p.Version == "" {
			return nil, "", fmt.Errorf("%s: expected matching id, version and api 1", path)
		}
		entry := filepath.Join(filepath.Dir(path), "main.lua")
		code, err := os.ReadFile(entry)
		if err != nil {
			return nil, "", err
		}
		p.Digest = fmt.Sprintf("%x", sha256.Sum256(append(append(b, 0), code...)))
		grant, _ := os.ReadFile(filepath.Join(filepath.Dir(dir), "grants", p.ID))
		p.approval = string(grant)
		var decision approval
		if p.approval == p.Digest { // legacy all-capability grant
			p.Enabled, p.Granted = true, p.Permissions
		} else if json.Unmarshal(grant, &decision) == nil && decision.Digest == p.Digest {
			p.Enabled = true
			for _, key := range p.Permissions {
				if slices.Contains(decision.Permissions, key) {
					p.Granted = append(p.Granted, key)
				}
			}
		}
		if p.Enabled && len(p.Zeron) > 0 {
			if err := p.loadSettings(filepath.Dir(dir)); err != nil {
				return nil, "", err
			}
		}
		fmt.Fprint(&sig, p.Digest, p.approval)
		all[p.ID] = source{entry, string(code), &p}
		order = append(order, p.ID)
	}
	state := map[string]int{}
	var stack []string
	var visit func(string)
	visit = func(id string) {
		if state[id] == 2 {
			return
		}
		if state[id] == 1 {
			cycle := stack[slices.Index(stack, id):]
			reason := "Cyclic dependency: " + strings.Join(cycle, " → ") + " → " + id
			for _, member := range cycle {
				all[member].pkg.Blocked = reason
			}
			return
		}
		stack = append(stack, id)
		state[id] = 1
		f := all[id]
		if f.pkg.Enabled {
			for _, dep := range f.pkg.Requires {
				if d, ok := all[dep]; !ok || !d.pkg.Enabled {
					f.pkg.Blocked = "Requires enabled " + dep
					break
				}
				visit(dep)
				if all[dep].pkg.Blocked != "" {
					if f.pkg.Blocked == "" {
						f.pkg.Blocked = "Blocked dependency: " + dep
					}
					break
				}
			}
		}
		files = append(files, f)
		state[id] = 2
		stack = stack[:len(stack)-1]
	}
	for _, id := range order {
		visit(id)
	}
	return files, sig.String(), nil
}

type request struct {
	ID              int
	Owner, Op, Path string
	Args            []string
	Value           json.RawMessage
}

// Dispatch on the UI thread. Only immutable request data crosses to workers.
func (s *Runtime) Dispatch(parent context.Context, cwd, dir string, update func(func()), report func(error), putImage func(string, image.Image)) error {
	raw, err := s.Run(`return ravin.drain()`, "jobs", "")
	if err != nil || raw == "" {
		return err
	}
	var queue []request
	if err = json.Unmarshal([]byte(raw), &queue); err != nil {
		return err
	}
	if s.jobs == nil {
		s.jobs = map[int]context.CancelFunc{}
		var ctx context.Context
		ctx, s.cancel = context.WithCancel(parent)
		s.jobContext = ctx
	}
	cancelled := map[int]bool{}
	for _, r := range queue {
		if r.Op == "cancel" {
			cancelled[r.ID] = true
			if cancel := s.jobs[r.ID]; cancel != nil {
				cancel()
				delete(s.jobs, r.ID)
			}
		}
	}
	for _, r := range queue {
		if cancelled[r.ID] {
			continue
		}
		var grants []string
		var asset []byte
		for _, p := range s.Packages {
			if p.ID == r.Owner && p.Enabled && p.Blocked == "" {
				grants = p.Granted
				if r.Op == "asset" {
					asset = p.Assets[r.Path]
				}
			}
		}
		if len(s.jobs) >= 16 {
			b, _ := json.Marshal(map[string]any{"id": r.ID, "error": "too many plugin jobs"})
			if _, err := s.Run(`ravin.complete(...)`, "job", string(b)); err != nil {
				report(err)
			}
			continue
		}
		ctx, cancel := context.WithTimeout(s.jobContext, 15*time.Second)
		worker := s.services[r.Owner]
		if r.Op == "luauUI" {
			worker = s.uiWorkers[r.Owner]
		}
		s.jobs[r.ID] = cancel
		go func() {
			defer cancel()
			picture := r.Op == "image"
			if picture {
				r.Op = "read"
				if strings.HasPrefix(r.Path, "https://") {
					r.Op = "get"
				}
			}
			var text string
			var err error
			if r.Op == "asset" {
				picture = true
				if len(asset) == 0 || len(asset) > 512<<10 {
					err = fmt.Errorf("missing packaged image")
				} else {
					text = string(asset)
				}
			} else if r.Op == "luauUI" && slices.Contains(grants, "ui.add") && (r.Path == "render" || r.Path == "click") {
				text, err = worker.call(ctx, r)
			} else if r.Op == "service" && slices.Contains(grants, "service") {
				text, err = worker.call(ctx, r)
			} else {
				text, err = r.run(ctx, cwd, dir, grants)
			}
			var bitmap image.Image
			if picture && err == nil {
				var cfg image.Config
				cfg, _, err = image.DecodeConfig(strings.NewReader(text))
				if err == nil && (cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4000000) {
					err = fmt.Errorf("image too large")
				}
				if err == nil {
					bitmap, _, err = image.Decode(strings.NewReader(text))
				}
				text = fmt.Sprintf("%s:%d", r.Owner, r.ID)
			}
			reply := map[string]any{"id": r.ID, "text": text}
			if err != nil {
				reply["error"] = err.Error()
			}
			b, _ := json.Marshal(reply)
			update(func() {
				if s.vm == 0 || s.jobs[r.ID] == nil || s.jobContext.Err() != nil {
					return
				}
				delete(s.jobs, r.ID)
				if bitmap != nil && err == nil {
					putImage(text, bitmap)
				}
				if _, err := s.Run(`ravin.complete(...)`, "job", string(b)); err != nil {
					report(err)
				}
			})
		}()
	}
	return nil
}

const maxResult = 1 << 20

type boundedBuffer struct{ buf bytes.Buffer }

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > maxResult {
		return 0, fmt.Errorf("plugin output exceeds 1 MiB")
	}
	return b.buf.Write(p)
}
func readResult(r io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxResult+1))
	if len(b) > maxResult {
		return "", fmt.Errorf("plugin output exceeds 1 MiB")
	}
	return string(b), err
}
func (r request) run(ctx context.Context, cwd, dir string, grants []string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	switch r.Op {
	case "db":
		if slices.Contains(grants, "db") {
			return r.database(ctx, dir)
		}
	case "read", "stat":
		if !slices.Contains(grants, "files.read") {
			break
		}
		root, err := os.OpenRoot(cwd)
		if err != nil {
			return "", err
		}
		defer root.Close()
		info, err := root.Stat(r.Path)
		if err != nil {
			return "", err
		}
		if r.Op == "stat" {
			return fmt.Sprint(info.ModTime().UnixNano(), info.Size()), nil
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("not a regular file")
		}
		f, err := root.Open(r.Path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		return readResult(f)
	case "get":
		u, err := url.Parse(r.Path)
		if err != nil || u.Scheme != "https" || u.User != nil || !slices.Contains(grants, "https:"+u.Host) {
			break
		}
		req, err := http.NewRequestWithContext(ctx, "GET", r.Path, nil)
		if err != nil {
			return "", err
		}
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return "", fmt.Errorf("HTTP %s", res.Status)
		}
		return readResult(res.Body)
	case "process":
		if !filepath.IsAbs(r.Path) || !slices.Contains(grants, "process:"+r.Path) {
			break
		}
		cmd := background.CommandContext(ctx, r.Path, r.Args...)
		cmd.Dir = cwd
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=en_US.UTF-8"}
		cmd.WaitDelay = time.Second
		out := &boundedBuffer{}
		cmd.Stdout = out
		err := cmd.Run()
		return out.buf.String(), err
	case "load", "save":
		if !slices.Contains(grants, "settings") || !packageName.MatchString(r.Owner) || !packageName.MatchString(r.Path) {
			break
		}
		path := filepath.Join(dir, "plugin-settings", r.Owner, r.Path+".json")
		if r.Op == "load" {
			b, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				return "", nil
			}
			return string(b), err
		}
		if len(r.Value) == 0 || len(r.Value) > 8192 {
			return "", fmt.Errorf("invalid setting")
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return "", atomicWrite(path, r.Value)
	}
	return "", fmt.Errorf("plugin operation not granted: %s", r.Op)
}
