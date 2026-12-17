//go:build !windows

package background

import "os/exec"

func configure(*exec.Cmd) {}
