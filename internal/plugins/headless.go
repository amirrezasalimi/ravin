package plugins

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// This transport is private to the invoking user. For remote use, run this
// same command via SSH. No socket, discovery, stored credentials or UI VM.
func ServeStdio(id string, in io.Reader, out io.Writer) error {
	if !packageName.MatchString(id) {
		return fmt.Errorf("invalid package id")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(ConfigDir(home), "plugins")
	approved := func() (*Package, error) {
		files, _, err := packages(dir, nil)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			p := f.pkg
			if p != nil && p.ID == id && p.Enabled && p.Blocked == "" && p.Service != "" && slices.Contains(p.Granted, "service") {
				return p, nil
			}
		}
		return nil, fmt.Errorf("%s: no approved local service", id)
	}
	p, err := approved()
	if err != nil {
		return err
	}
	worker, err := startService(*p, false)
	if err != nil {
		return err
	}
	defer worker.cancel()
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 128<<10)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		current, e := approved()
		if e != nil {
			return e
		}
		if current.Digest != p.Digest || current.approval != p.approval {
			return fmt.Errorf("approval changed; restart service")
		}
		var req struct {
			Name, Version string
			Args          json.RawMessage
		}
		var res struct {
			Value json.RawMessage `json:"value,omitempty"`
			Error string          `json:"error,omitempty"`
		}
		if json.Unmarshal(scanner.Bytes(), &req) != nil || !packageName.MatchString(req.Name) {
			res.Error = "invalid_request"
		} else if req.Version != "" && req.Version != p.Version {
			res.Error = "version_mismatch"
		} else {
			value, e := worker.call(context.Background(), request{Owner: id, Path: req.Name, Value: req.Args})
			if e != nil {
				res.Error = e.Error()
			} else {
				res.Value = json.RawMessage(value)
			}
		}
		if err = encoder.Encode(res); err != nil {
			return err
		}
	}
	return scanner.Err()
}
