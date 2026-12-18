package clipboard

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// ReadText reads at most a small numeric literal from the system clipboard.
func ReadText() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/pbpaste", "-Prefer", "txt")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", err
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, 1025))
	if len(data) > 1024 || readErr != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if len(data) > 1024 {
		return "", fmt.Errorf("剪贴板文本过长")
	}
	if readErr != nil {
		return "", readErr
	}
	if waitErr != nil {
		return "", waitErr
	}
	return string(data), nil
}
