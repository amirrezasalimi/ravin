// Package terminal runs an interactive local shell independently of the agent.
package terminal

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
)

type Size struct{ Cols, Rows int }

type Profile struct {
	Shell, Environment string
}

func (p Profile) Validate() error {
	if p.Shell != "" && !filepath.IsAbs(p.Shell) {
		return fmt.Errorf("enter an absolute shell path or leave it blank")
	}
	for line := range strings.Lines(p.Environment) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, _, ok := strings.Cut(line, "=")
		if !ok || name == "" || strings.ContainsAny(name, " \t") || strings.ContainsRune(line, 0) {
			return fmt.Errorf("use one NAME=value per line")
		}
	}
	return nil
}

type Frame struct {
	Size
	Cells                 []uv.Cell
	Title                 string
	X, Y, Offset, History int
	Cursor, Alt           bool
}

func Snapshot(v *cvt.Emulator, offset int) Frame {
	p := v.CursorPosition()
	f := Frame{Size: Size{v.Width(), v.Height()}, X: p.X, Y: p.Y, History: v.ScrollbackLen(), Alt: v.IsAltScreen()}
	if !f.Alt {
		f.Offset = min(max(0, offset), f.History)
	}
	f.Cursor = f.Offset == 0 && !v.CursorHidden()
	f.Cells = make([]uv.Cell, f.Rows*f.Cols)
	for y := 0; y < f.Rows; y++ {
		for x := 0; x < f.Cols; x++ {
			var cell *uv.Cell
			if y < f.Offset {
				cell = v.ScrollbackCellAt(x, f.History+y-f.Offset)
			} else {
				cell = v.CellAt(x, y-f.Offset)
			}
			if cell != nil {
				f.Cells[y*f.Cols+x] = *cell
			}
		}
	}
	return f
}

type Input struct {
	Key          cvt.KeyPressEvent
	Text         string
	Paste, Clear bool
	Scroll       int
	Size
}
type Session struct {
	Dir, Shell string
	target     Target
	Stop       context.CancelFunc
	input      chan Input
	mu         sync.Mutex
	console    console
}

// If startup or the status query is incomplete, ask before terminating.
func (s *Session) Busy() bool {
	if s.target != (Target{}) {
		// Closing a tmux client only detaches this viewer.
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.console == nil || s.console.busy()
}

func Start(parent context.Context, dir string, size Size, profile Profile, target Target, draw func(Frame), exit func(error)) *Session {
	ctx, cancel := context.WithCancel(parent)
	if target.Host != "" {
		profile = Profile{}
	}
	if profile.Shell == "" {
		profile.Shell = defaultShell()
	}
	s := &Session{Dir: dir, Shell: filepath.Base(profile.Shell), target: target, Stop: cancel, input: make(chan Input, 256)}
	if target != (Target{}) {
		s.Shell = target.Label()
	}
	go func() {
		defer cancel()
		err := profile.Validate()
		if err == nil {
			err = s.run(ctx, profile, size, draw)
		}
		if ctx.Err() == nil {
			exit(err)
		}
	}()
	return s
}

func (s *Session) Send(in Input) bool {
	select {
	case s.input <- in:
		return true
	default:
		return false
	}
}

type console interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
	busy() bool
}

func (p Profile) env(env []string) []string {
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=Ravin")
	for line := range strings.Lines(p.Environment) {
		if entry := strings.TrimSpace(line); entry != "" {
			env = append(env, entry)
		}
	}
	return env
}

// Only this worker touches the screen. The UI receives immutable copies at
// most once per tick, including when a command floods the PTY with output.
func (s *Session) run(ctx context.Context, profile Profile, size Size, draw func(Frame)) error {
	var command []string
	if s.target != (Target{}) {
		var err error
		command, err = s.target.command()
		if err != nil {
			return err
		}
	}
	master, waitShell, err := startShell(ctx, profile, command, s.Dir, size)
	if err != nil {
		return err
	}
	defer master.Close()
	s.mu.Lock()
	s.console = master
	s.mu.Unlock()
	v := cvt.NewEmulator(size.Cols, size.Rows)
	defer v.Close()
	var title string
	v.SetCallbacks(cvt.Callbacks{Title: func(value string) {
		title = strings.Join(strings.Fields(value), " ")
	}})
	publish := func(offset int) int {
		frame := Snapshot(v, offset)
		frame.Title = title
		draw(frame)
		return frame.Offset
	}
	v.SetScrollbackSize(3000)
	// Drain even after a failed write so an emulator response cannot wedge shutdown.
	go func() { io.Copy(master, v); io.Copy(io.Discard, v) }()
	output := make(chan []byte, 8)
	go func() {
		defer close(output)
		for {
			b := make([]byte, 16384)
			n, err := master.Read(b)
			if n > 0 {
				select {
				case output <- b[:n]:
				case <-ctx.Done():
					// ConPTY can block during close until its final output is read.
					io.Copy(io.Discard, master)
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	wait := make(chan error, 1)
	go func() { wait <- waitShell() }()
	stop := context.AfterFunc(ctx, func() { master.Close() })
	defer stop()
	tick := time.NewTicker(time.Second / 60)
	defer tick.Stop()
	offset, dirty := 0, true
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case b, ok := <-output:
			if !ok {
				publish(offset)
				return <-wait
			}
			prev := v.ScrollbackLen()
			v.Write(b)
			if offset > 0 {
				offset += v.ScrollbackLen() - prev
			}
			dirty = true
		case in := <-s.input:
			switch {
			case in.Cols > 0 && in.Rows > 0:
				if master.Resize(in.Cols, in.Rows) == nil {
					v.Resize(in.Cols, in.Rows)
				}
			case in.Scroll != 0:
				offset = min(v.ScrollbackLen(), max(0, offset+in.Scroll))
			case in.Clear:
				offset = 0
				v.ClearScrollback()
				v.SendText("\x0c")
			default:
				offset = 0
				if in.Paste {
					v.Paste(strings.ReplaceAll(in.Text, "\r\n", "\n"))
				} else if in.Text != "" {
					v.SendText(in.Text)
				} else {
					v.SendKey(in.Key)
				}
			}
			dirty = true
		case <-tick.C:
			if dirty {
				offset = publish(offset)
				dirty = false
			}
		}
	}
}
