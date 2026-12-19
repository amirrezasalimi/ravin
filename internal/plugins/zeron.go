package plugins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// InspectZeron performs the same read-only preflight as Install. It never
// executes the entry point, a bundled SDK or a service.
func InspectZeron(src string) error {
	_, _, err := inspectZeron(src)
	return err
}

func readZeronFile(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 128 << 10
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit || len(bytes.TrimSpace(b)) == 0 || bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return nil, fmt.Errorf("expected nonempty %s up to 128 KiB without NUL bytes", name)
	}
	return b, nil
}

func inspectZeron(src string) (Package, []byte, error) {
	var pkg Package
	root, err := os.OpenRoot(src)
	if err != nil {
		return pkg, nil, err
	}
	defer root.Close()
	b, err := readZeronFile(root, "zeron-plugin.json")
	if err != nil {
		return pkg, nil, err
	}
	var fields map[string]json.RawMessage
	var m struct {
		ID, Version, Entry, Service string
		Runtime                     string
		Permissions                 []string
		UI                          map[string]json.RawMessage
	}
	if err = json.Unmarshal(b, &fields); err != nil {
		return pkg, nil, err
	}
	if err = json.Unmarshal(b, &m); err != nil {
		return pkg, nil, err
	}
	_, issues := settingSchema(b)
	isolated := m.Runtime == "luau"
	if _, ok := fields["runtime"]; ok && !isolated {
		issues = append(issues, "expected runtime: luau")
	}
	if isolated && (!slices.Contains(m.Permissions, "ui.add") || len(m.Permissions) != 1 || fields["settings"] != nil || m.Service != "") {
		issues = append(issues, "isolated toolbar requires only ui.add and no settings or service")
	}
	if !packageName.MatchString(m.ID) || m.Version == "" {
		issues = append(issues, "invalid id or version")
	}
	if m.Entry != "" && m.Entry != "init.luau" {
		issues = append(issues, "only init.luau is supported")
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		switch key {
		case "id", "name", "description", "author", "version", "entry", "permissions", "ui", "settings", "settings_description", "service", "runtime", "tools", "assets":
		default:
			issues = append(issues, "unsupported manifest field: "+key)
		}
	}
	for _, grant := range m.Permissions {
		switch grant {
		case "ui.add", "ui.change", "panel.tabs", "sessions.read", "messages.read", "service", "compose", "settings", "db", "tools", "accounts.read", "usage.read", "events":
			if grant == "ui.change" && m.UI["change"] == nil {
				issues = append(issues, "declare replacement selectors in ui.change")
			}
		default:
			issues = append(issues, "unsupported permission: "+grant)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(m.UI)) {
		if key != "change" {
			issues = append(issues, "unsupported ui."+key)
			continue
		}
		var targets []string
		if json.Unmarshal(m.UI[key], &targets) != nil || targets == nil {
			issues = append(issues, "expected ui.change selector array")
			continue
		}
		if len(targets) > 0 && !slices.Contains(m.Permissions, "ui.change") {
			issues = append(issues, "ui.change permission required")
		}
		for _, at := range targets {
			if at == "#page-title" || at == "#titlebar-actions" {
				issues = append(issues, "only insertions are supported at "+at)
			} else if !zeronSelector(at) {
				issues = append(issues, "unsupported selector: "+at)
			}
		}
	}
	modules := make(map[string]string)
	assets, assetErr := stageAssets(root, fields["assets"])
	if assetErr != nil {
		issues = append(issues, assetErr.Error())
	}
	if fields["tools"] != nil {
		if !slices.Contains(m.Permissions, "tools") {
			issues = append(issues, "tools permission required")
		}
		if err := validateZeronTools(fields["tools"]); err != nil {
			issues = append(issues, err.Error())
		}
	}
	var serviceCode []byte
	if m.Service != "" || slices.Contains(m.Permissions, "service") {
		if m.Service != "service.luau" || !slices.Contains(m.Permissions, "service") {
			issues = append(issues, "expected service.luau and service permission")
		} else {
			serviceCode, err = readZeronFile(root, m.Service)
			if err == nil {
				_, err = startService(Package{ID: m.ID, Service: string(serviceCode)}, true)
			}
			if err != nil {
				issues = append(issues, "service.luau: "+err.Error())
			}
		}
	}
	code, err := readZeronFile(root, "init.luau")
	if err != nil {
		issues = append(issues, err.Error())
	} else if isolated {
		var imports []string
		issues = append(issues, inspectZeronSource(bytes.Clone(code), &imports)...)
		if len(imports) > 0 {
			issues = append(issues, "isolated UI supports only ./zeron")
		}
		if _, err = startWorker(m.ID, string(code), true, true); err != nil {
			issues = append(issues, err.Error())
		}
	} else {
		issues = append(issues, inspectZeronModules(root, code, modules)...)
	}
	if len(issues) > 0 {
		return pkg, nil, fmt.Errorf("Zeron import blocked:\n- %s", strings.Join(issues, "\n- "))
	}
	pkg = Package{ID: m.ID, Version: m.Version, API: 1, Origin: "Zeron panel import", Permissions: m.Permissions, Zeron: b, Modules: modules, Service: string(serviceCode)}
	pkg.IsolatedUI = isolated
	pkg.Assets = assets
	return pkg, code, nil
}

// Only literal package-relative dependencies are staged. Keeping their source
// in the reviewed manifest binds it to the same digest as the entry point.
var relativeModule = regexp.MustCompile(`^\./[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*(\.luau)?$`)

func inspectZeronModules(root *os.Root, entry []byte, modules map[string]string) []string {
	var issues []string
	visiting := map[string]bool{}
	total, count := len(entry), 0
	var visit func(string, []byte)
	visit = func(file string, code []byte) {
		visiting[file] = true
		defer delete(visiting, file)
		imports := []string{}
		for _, issue := range inspectZeronSource(code, &imports) {
			issues = append(issues, file+": "+issue)
		}
		if err := checkPackageSyntax(string(code)); err != nil {
			issues = append(issues, file+" needs LuaJIT-compatible syntax: "+err.Error())
		}
		for _, name := range imports {
			if count >= 64 || total > 1<<20 {
				return
			}
			key := path.Join(path.Dir(file), strings.TrimSuffix(name, ".luau")+".luau")
			if visiting[key] {
				issues = append(issues, file+": circular import: "+key)
				continue
			}
			if _, ok := modules[key]; ok {
				continue
			}
			count++
			body, err := readZeronFile(root, key)
			if err != nil {
				issues = append(issues, file+": "+err.Error())
				continue
			}
			total += len(body)
			if total > 1<<20 {
				issues = append(issues, "package source exceeds 1 MiB")
				return
			}
			visit(key, body)
			modules[key] = string(body)
		}
	}
	visit("init.luau", entry)
	if count >= 64 {
		issues = append(issues, "package exceeds 63 module imports")
	}
	return issues
}

var languageSelector = regexp.MustCompile(`^\.md-code\.lang-[a-zA-Z0-9_+#-]+$`)

func zeronSelector(at string) bool {
	switch at {
	case "#page-title", "#titlebar-actions", ".panel-tab", ".file-tab", ".file-row", "#sidebar", ".session-row", "#session-header", "#chat-composer", "#new-chat-background", ".message", ".message-user", ".message-assistant", ".md-code", "slot:zeron.panel.branch", "slot:git.commit", "#panel-home-actions", "#panel-home-open":
		return true
	}
	return languageSelector.MatchString(at)
}

// Only recognize literal calls. Skip comments and quoted text, including
// long brackets, so examples in Markdown strings aren't parsed as code.
var zeronToken = regexp.MustCompile(`--|\[=*\[|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[a-zA-Z_]\w*|\S`)

var mapAnnotation = regexp.MustCompile(`^:\s*\{\s*\[\s*string\s*\]\s*:\s*string\s*\}\s*=`)
var resultAnnotation = regexp.MustCompile(`^:\s*(Node|string|number|boolean)\b`)

func inspectZeronSource(code []byte, imports *[]string) []string {
	var issues []string
	seen := map[string]bool{}
	report := func(s string) {
		if !seen[s] {
			issues = append(issues, s)
			seen[s] = true
		}
	}
	var prev [5]string
	for pos := 0; pos < len(code); {
		loc := zeronToken.FindIndex(code[pos:])
		if loc == nil {
			break
		}
		start := pos + loc[0]
		pos += loc[1]
		tok := string(code[start:pos])
		comment := tok == "--"
		if comment {
			open := zeronToken.FindIndex(code[pos:])
			if open == nil {
				break
			}
			if open[0] != 0 || open[1] < 2 || code[pos] != '[' {
				n := bytes.IndexByte(code[pos:], '\n')
				if n < 0 {
					break
				}
				pos += n + 1
				continue
			}
			tok = string(code[pos : pos+open[1]])
			pos += open[1]
		}
		if len(tok) >= 2 && tok[0] == '[' {
			close := []byte("]" + tok[1:len(tok)-1] + "]")
			n := bytes.Index(code[pos:], close)
			if n < 0 {
				break
			}
			pos += n + len(close)
			if comment {
				continue
			}
			tok = "<string>"
		}
		// A simple anonymous callback return type has no runtime effect.
		// Blank only this exact token sequence; keep source line numbers.
		if tok == ":" {
			var annotation []byte
			if prev[2] == "function" && prev[3] == "(" && prev[4] == ")" {
				annotation = resultAnnotation.Find(code[start:])
			}
			if prev[3] == "local" {
				annotation = bytes.TrimSuffix(mapAnnotation.Find(code[start:]), []byte("="))
			}
			if len(annotation) > 0 {
				pos = start + len(annotation)
				for i := start; i < pos; i++ {
					if code[i] != '\n' {
						code[i] = ' '
					}
				}
				continue
			}
		}
		if len(tok) >= 2 && (tok[0] == '"' || tok[0] == '\'') {
			value := tok[1 : len(tok)-1]
			if prev[4] == "require" || prev[3] == "require" && prev[4] == "(" {
				switch value {
				case "./zeron", "@ds/button", "@ds/text", "@ds/markdown":
				default:
					if relativeModule.MatchString(value) && value != "./zeron.luau" {
						*imports = append(*imports, value)
					} else {
						report("unsupported module: " + value)
					}
				}
			}
			if prev[3] == "at" && prev[4] == "=" && (prev[2] == "{" || prev[2] == ",") && !zeronSelector(value) {
				report("unsupported selector: " + value)
			}
		}
		if (tok == "(" || tok == "{") && prev[3] == "." {
			switch prev[2] {
			case "zeron":
				switch prev[4] {
				case "get", "read", "context", "context_of", "live", "need", "place", "tab", "setting", "on_setting", "set_status", "service", "window", "sessions", "toast", "compose", "every", "store", "tool", "accounts", "usage", "on":
				default:
					report("unsupported API: zeron." + prev[4])
				}
			case "ui":
				switch prev[4] {
				case "text", "markdown", "icon", "heading", "column", "row", "scroll", "div", "button", "shared", "after", "on_cleanup", "image", "badge", "toggle", "switch", "input", "progress", "divider", "spacer", "animation":
				default:
					report("unsupported API: ui." + prev[4])
				}
			}
		}
		copy(prev[:], prev[1:])
		prev[4] = tok
	}
	return issues
}
