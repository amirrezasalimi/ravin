package acp

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"ravin/internal/background"
	"regexp"
	"strings"
)

var npmExtension = regexp.MustCompile(`^npm:(@[a-zA-Z0-9][a-zA-Z0-9._-]*/)?[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
var gitExtension = regexp.MustCompile(`^git:github\.com/[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

func PiExtensionSource(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	var source string
	switch u.Host {
	case "pi.dev":
		if name, ok := strings.CutPrefix(u.Path, "/packages/"); ok {
			source = "npm:" + name
		}
	case "www.npmjs.com", "npmjs.com", "npmx.dev":
		if name, ok := strings.CutPrefix(u.Path, "/package/"); ok {
			source = "npm:" + name
		}
	case "github.com":
		source = "git:github.com" + strings.TrimSuffix(u.Path, "/")
	}
	if npmExtension.MatchString(source) || gitExtension.MatchString(source) {
		return source
	}
	return ""
}

func PiManagers() []string {
	var available []string
	for _, name := range []string{"npm", "bun", "pnpm"} {
		if _, err := exec.LookPath(name); err == nil {
			available = append(available, name)
		}
	}
	return available
}

func (p Package) installPiExtension(ctx context.Context, source, manager string) error {
	return p.changePiExtension(ctx, "install", source, manager)
}

func (p Package) removePiExtension(ctx context.Context, source string) error {
	return p.changePiExtension(ctx, "remove", source, "")
}

func (p Package) changePiExtension(ctx context.Context, action, source, manager string) error {
	if !npmExtension.MatchString(source) && !gitExtension.MatchString(source) {
		return fmt.Errorf("Invalid Pi package source")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	flag := "--no-approve"
	if manager != "" {
		if !npmExtension.MatchString(source) || (manager != "npm" && manager != "bun" && manager != "pnpm") {
			return fmt.Errorf("Unsupported package manager")
		}
		if _, err := exec.LookPath(manager); err != nil {
			return err
		}
		// Pi reads npmCommand only from trusted settings. Scope the confirmed
		// choice to a fresh private directory, never the user's project.
		home, err = os.MkdirTemp("", "ravin-pi-install-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(home)
		config := filepath.Join(home, ".pi")
		if err := os.Mkdir(config, 0700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(config, "settings.json"), []byte(fmt.Sprintf(`{"npmCommand":[%q]}`, manager)), 0600); err != nil {
			return err
		}
		flag = "--approve"
	}
	cmd := background.CommandContext(ctx, p.command, action, source, flag)
	cmd.Dir = home
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	cache = filepath.Join(cache, "ravin", "npm")
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	cmd.Env = append(cmd.Environ(), "npm_config_cache="+cache, "NPM_CONFIG_CACHE="+cache)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		message := strings.TrimSpace(string(out))
		if len(message) > 500 {
			message = message[len(message)-500:]
		}
		return fmt.Errorf("%w: %s", err, message)
	}
	return nil
}
