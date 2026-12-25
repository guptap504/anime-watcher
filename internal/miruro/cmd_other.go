//go:build !windows

package miruro

import "os/exec"

func configureCmd(_ *exec.Cmd) {}
