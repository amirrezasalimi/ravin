// Package terminal runs an interactive local shell independently of the agent.
package terminal

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/creack/pty"
)

type Size struct{ Cols, Rows int }
type Frame struct {
	Size
	Cells                 []uv.Cell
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
	Stop       context.CancelFunc
	input      chan Input
}

func Start(parent context.Context, dir string, size Size, draw func(Frame), exit func(error)) *Session {
	ctx, cancel := context.WithCancel(parent)
	shell := os.Getenv("SHELL")
	if !filepath.IsAbs(shell) {
		shell = "/bin/sh"
	}
	s := &Session{Dir: dir, Shell: filepath.Base(shell), Stop: cancel, input: make(chan Input, 256)}
	go func() {
		defer cancel()
		err := s.run(ctx, shell, size, draw)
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

func (s Size) winsize() *pty.Winsize { return &pty.Winsize{Rows: uint16(s.Rows), Cols: uint16(s.Cols)} }

// Only this worker touches the screen. The UI receives immutable copies at
// most once per tick, including when a command floods the PTY with output.
func (s *Session) run(ctx context.Context, shell string, size Size, draw func(Frame)) error {
	cmd := exec.CommandContext(ctx, shell, "-i")
	cmd.Dir = s.Dir
	cmd.Env = append(cmd.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=Ravin")
	master, err := pty.StartWithSize(cmd, size.winsize())
	if err != nil {
		return err
	}
	defer master.Close()
	v := cvt.NewEmulator(size.Cols, size.Rows)
	defer v.Close()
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
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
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
				draw(Snapshot(v, offset))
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
				if pty.Setsize(master, in.Size.winsize()) == nil {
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
				frame := Snapshot(v, offset)
				offset = frame.Offset
				draw(frame)
				dirty = false
			}
		}
	}
}
