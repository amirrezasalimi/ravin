package plugins

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"ravin/internal/background"
)

type service struct {
	lock   chan struct{}
	cancel context.CancelFunc
	input  io.WriteCloser
	output *bufio.Scanner
}

func startService(p Package, check bool) (*service, error) {
	return startWorker(p.ID, p.Service, false, check)
}

// Resolve only inside the installation, never from the project or PATH.
func startWorker(id, source string, ui, check bool) (*service, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	name := "ravin-luau"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir := filepath.Dir(exe)
	if runtime.GOOS == "darwin" && filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
		dir = filepath.Join(filepath.Dir(dir), "Resources")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := background.CommandContext(ctx, filepath.Join(dir, name))
	cmd.Env = []string{}
	cmd.Dir = filepath.Dir(exe)
	w := &service{lock: make(chan struct{}, 1), cancel: cancel}
	if w.input, err = cmd.StdinPipe(); err != nil {
		cancel()
		return nil, err
	}
	out, writer, err := os.Pipe()
	if err != nil {
		cancel()
		w.input.Close()
		return nil, err
	}
	w.output = bufio.NewScanner(out)
	cmd.Stdout = writer
	w.output.Buffer(nil, 128<<10)
	if err = cmd.Start(); err != nil {
		cancel()
		w.input.Close()
		out.Close()
		writer.Close()
		return nil, fmt.Errorf("install %s beside Ravin: %w", name, err)
	}
	// Reap even if the worker exits between requests. A separate pipe keeps
	// Wait from closing stdout before the final diagnostic has been read.
	writer.Close()
	go func() { cmd.Wait(); w.input.Close() }()
	go func() { <-ctx.Done(); out.Close() }()
	startup, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	_, err = w.exchange(startup, map[string]any{"id": id, "source": source, "ui": ui, "check": check})
	if err != nil || check {
		cancel()
		return nil, err
	}
	return w, nil
}

func (w *service) exchange(ctx context.Context, msg any) (string, error) {
	select {
	case w.lock <- struct{}{}:
		defer func() { <-w.lock }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	stop := context.AfterFunc(ctx, w.cancel)
	defer stop()
	if err := json.NewEncoder(w.input).Encode(msg); err != nil {
		w.cancel()
		return "", err
	}
	if !w.output.Scan() {
		w.cancel()
		return "", fmt.Errorf("Luau service stopped or exceeded its deadline")
	}
	var res struct {
		Value json.RawMessage
		Error string
	}
	if err := json.Unmarshal(w.output.Bytes(), &res); err != nil {
		w.cancel()
		return "", err
	}
	if res.Error != "" {
		return "", fmt.Errorf("Luau service: %s", res.Error)
	}
	if len(res.Value) == 0 {
		return "null", nil
	}
	return string(res.Value), nil
}

func (w *service) call(ctx context.Context, r request) (string, error) {
	if w == nil || !packageName.MatchString(r.Path) || len(r.Value) > 64<<10 {
		return "", fmt.Errorf("service unavailable or invalid arguments")
	}
	var args map[string]any
	if len(r.Value) > 0 && string(r.Value) != "[]" {
		if err := json.Unmarshal(r.Value, &args); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return w.exchange(ctx, map[string]any{"name": r.Path, "args": args})
}
