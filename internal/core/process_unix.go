//go:build darwin || linux

package core

import "os/exec"

func configureQueryProcess(cmd *exec.Cmd) {}
