//go:build darwin || linux

package coreservice

import (
	"os/exec"
	"syscall"
)

// The service must outlive the updater and its terminal/process group.
func configureLaunch(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
