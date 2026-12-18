package desktop

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The visible element owns the subscription. Switching tabs, moving a split
// or closing the window cancels it, including any queued callbacks.
type fileWatch struct {
	path   string
	cancel context.CancelFunc
}

func (w *fileWatch) Close() error {
	if w.cancel != nil {
		w.cancel()
	}
	return nil
}

func (a *app) listenFiles(owner ui.Element, path string, changed func(force bool)) {
	if a.ctx == nil || a.update == nil || path == "" {
		return
	}
	state := ui.Local(owner, "file-watch", func() fileWatch { return fileWatch{} })
	if state.path == path {
		return
	}
	state.Close()
	ctx, cancel := context.WithCancel(a.ctx)
	state.path, state.cancel = path, cancel
	update := a.update
	go func() {
		notify := func(force bool) {
			update(func() {
				if ctx.Err() == nil {
					changed(force)
				}
			})
		}
		for ctx.Err() == nil {
			w, err := mygo.WatchFiles(ctx, path, mygo.FileWatchOptions{PollInterval: time.Second})
			if err == nil {
				notify(false) // check for changes during registration without decoding media twice
				for {
					events, err := w.Next(ctx)
					if err != nil {
						break
					}
					for _, event := range events {
						if event.Op != mygo.FileWrite || event.Path == "." {
							notify(true)
							break
						}
					}
				}
				w.Close()
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				notify(false) // missing parent, unsupported filesystem or watch limit
			}
		}
	}()
}

// Search only after a previously loaded path disappears. Check siblings
// first, then make one bounded pass inside the project for cross-folder moves.
func movedDocument(dir, path string, previous os.FileInfo) string {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer root.Close()
	parent, err := filepath.Rel(dir, filepath.Dir(path))
	if err != nil || !filepath.IsLocal(parent) {
		return ""
	}
	var found string
	for _, base := range []string{filepath.ToSlash(parent), "."} {
		remaining := 8192
		fs.WalkDir(root.FS(), base, func(name string, e fs.DirEntry, err error) error {
			remaining--
			if remaining < 0 {
				return fs.SkipAll
			}
			if err != nil || name == base || e.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if e.IsDir() == previous.IsDir() {
				if info, err := e.Info(); err == nil && os.SameFile(previous, info) {
					found = filepath.Join(dir, filepath.FromSlash(name))
					return fs.SkipAll
				}
			}
			if e.IsDir() && (base != "." || e.Name() == ".git" || e.Name() == "node_modules") {
				return fs.SkipDir
			}
			return nil
		})
		if found != "" || base == "." {
			break
		}
	}
	return found
}
