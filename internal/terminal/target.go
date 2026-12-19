package terminal

import (
	"crypto/rand"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

// Target identifies a tmux server in the host user's private socket directory.
// An empty target is an ordinary, process-owned terminal.
type Target struct {
	Host string `json:"host,omitempty"`
	Name string `json:"name"`
}

func NewTarget() Target {
	var b [8]byte
	rand.Read(b[:])
	return Target{Name: fmt.Sprintf("shell-%x", b)}
}

var (
	hostPattern    = regexp.MustCompile(`^(?:[a-zA-Z0-9_][a-zA-Z0-9_.-]*@)?[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)
	sessionPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,63}$`)
)

func (t Target) Validate() error {
	if !sessionPattern.MatchString(t.Name) {
		return fmt.Errorf("use 1–64 letters, digits, underscores or hyphens; don't start with a hyphen")
	}
	if t.Host != "" && !hostPattern.MatchString(t.Host) {
		return fmt.Errorf("enter an SSH alias or user@host")
	}
	return nil
}

func (t Target) Label() string {
	if t.Host != "" {
		return t.Host + " · " + t.Name
	}
	return "tmux · " + t.Name
}

// SSH sends the remote command through a shell. Only validated identifiers
// and fixed arguments may appear here. Never forward the local shell profile.
func (t Target) args(attachOnly bool) []string {
	args := []string{"tmux", "-L", "ravin-" + t.Name, "-f", "/dev/null"}
	if attachOnly {
		args = append(args, "attach-session", "-t", t.Name)
	} else {
		args = append(args, "new-session", "-A", "-s", t.Name)
	}
	if t.Host != "" {
		args = append([]string{"ssh", "-tt", "-o", "ForwardAgent=no", "--", t.Host}, args...)
	}
	return args
}

func (t Target) AttachCommand() string {
	if t.Validate() != nil {
		return ""
	}
	return strings.Join(t.args(true), " ")
}

func (t Target) command() ([]string, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	args := t.args(false)
	path, err := exec.LookPath(args[0])
	if err != nil && t.Host == "" && runtime.GOOS == "darwin" {
		// Finder launches do not normally include Homebrew in PATH.
		for _, candidate := range []string{"/opt/homebrew/bin/tmux", "/usr/local/bin/tmux"} {
			if path, err = exec.LookPath(candidate); err == nil {
				break
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("install %s to connect: %w", args[0], err)
	}
	args[0] = path
	return args, nil
}
