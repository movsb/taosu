package coreservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"taosu/internal/filelock"
	wire "taosu/internal/protocol"
)

// Program describes the installation activated by the updater.
type Program struct {
	Executable string `json:"executable"`
	Resources  string `json:"resources"`
	Query      string `json:"query"`
}

func EndpointPath(directory string) string { return filepath.Join(directory, "tmp/core.json") }
func LockPath(directory string) string     { return filepath.Join(directory, "tmp/core.lock") }
func acquireUntil(ctx context.Context, path string) (*filelock.Lock, error) {
	for {
		lock, err := filelock.Acquire(path)
		if !errors.Is(err, filelock.ErrBusy) {
			return lock, err
		}
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
func stopExisting(ctx context.Context, directory string) error {
	data, err := os.ReadFile(EndpointPath(directory))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var record Endpoint
	if err := json.Unmarshal(data, &record); err != nil {
		return err
	}
	if record.Version != 2 && record.Version != wire.Version {
		return fmt.Errorf("无法关闭协议版本为 %d 的旧核心", record.Version)
	}
	client, err := connectVersion(ctx, record.Address, record.Token, record.Version)
	if err != nil {
		return err
	}
	defer client.Close()
	_, err = client.Do(ctx, &wire.Request{Operation: wire.Shutdown})
	return err
}
func (p Program) arguments(directory string) []string {
	return []string{"--resources", p.Resources, "--data", directory, "--query", p.Query}
}
func (p Program) command(directory string, extra ...string) *exec.Cmd {
	cmd := exec.Command(p.Executable, append(p.arguments(directory), extra...)...)
	configureLaunch(cmd)
	return cmd
}

// Activate returns only after the old service has flushed and the replacement is ready.
// Stdout is a private readiness pipe, never an endpoint printed to the console.
func (p Program) Activate(ctx context.Context, directory string) error {
	if err := os.MkdirAll(filepath.Join(directory, "tmp"), 0700); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(directory, "tmp/core-start.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := p.command(directory, "--replace", "--print-endpoint")
	cmd.Stderr = log
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer pipe.Close()
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	ready := make(chan error, 1)
	go func() {
		var record Endpoint
		err := json.NewDecoder(pipe).Decode(&record)
		if err == nil && (record.PID <= 0 || record.Version != wire.Version) {
			err = fmt.Errorf("核心就绪记录无效")
		}
		ready <- err
	}()
	select {
	case err := <-ready:
		if err == nil {
			return nil
		}
		cmd.Process.Kill()
		return errors.Join(fmt.Errorf("新核心没有就绪：%w", err), <-exited)
	case <-ctx.Done():
		cmd.Process.Kill()
		<-exited
		return ctx.Err()
	}
}
