package acp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tailscale/hujson"
)

// OpenCode's config PATCH currently supports only the title agent. Edit the
// global document, never a repository file. nil reads; "" removes the override.
func openCodeConfigPath() (string, error) {
	root := os.Getenv("XDG_CONFIG_HOME")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".config")
	}
	dir := filepath.Join(root, "opencode")
	path := filepath.Join(dir, "opencode.json")
	if _, err := os.Lstat(path + "c"); err == nil {
		path += "c"
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return path, nil
}

func openCodeCompactModel(set *string) (string, error) {
	path, err := openCodeConfigPath()
	if err != nil {
		return "", err
	}
	old, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if missing {
		old = []byte("{}\n")
	} else if err != nil {
		return "", err
	}
	doc, err := hujson.Parse(old)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	const key = "/agents/compaction/model"
	var current string
	if v := doc.Find(key); v != nil {
		if err := json.Unmarshal(old[v.StartOffset:v.EndOffset], &current); err != nil {
			return "", fmt.Errorf("cannot read agents.compaction.model: %w", err)
		}
	}
	if set == nil || current == *set {
		return current, nil
	}
	patch := map[string]any{"op": "remove", "path": key}
	if *set != "" {
		provider, model, ok := strings.Cut(*set, "/")
		if !ok || provider == "" || model == "" {
			return "", fmt.Errorf("expected provider/model, got %q", *set)
		}
		patch["op"], patch["value"] = "add", *set
		if doc.Find("/agents") == nil {
			patch["path"], patch["value"] = "/agents", map[string]any{"compaction": map[string]string{"model": *set}}
		} else if doc.Find("/agents/compaction") == nil {
			patch["path"], patch["value"] = "/agents/compaction", map[string]string{"model": *set}
		}
	}
	data, _ := json.Marshal([]any{patch})
	if err := doc.Patch(data); err != nil {
		return "", err
	}
	return *set, writeOpenCodeConfig(path, old, missing, doc)
}

func writeOpenCodeConfig(path string, old []byte, missing bool, doc hujson.Value) error {
	dir := filepath.Dir(path)
	if missing {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		doc.Format()
	} else if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("cannot replace %s: expected a regular file", path)
	}
	tmp, err := os.CreateTemp(dir, ".ravin-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(doc.Pack())
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	now, err := os.ReadFile(path)
	if missing && !errors.Is(err, os.ErrNotExist) || !missing && (err != nil || !bytes.Equal(old, now)) {
		return fmt.Errorf("%s changed; refresh and try again", path)
	}
	return os.Rename(tmp.Name(), path)
}
