package core

import (
	"os/exec"
	"syscall"
)

func configureQueryProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}
