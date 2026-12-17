package coreservice

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"taosu/internal/core"
	wire "taosu/internal/protocol"
)

func daemonFixture(t *testing.T) DaemonOptions {
	t.Helper()
	resources, data := t.TempDir(), t.TempDir()
	if err := core.AtomicWrite(filepath.Join(resources, "wubi86_jidian.txt"), []byte("你\twq\n")); err != nil {
		t.Fatal(err)
	}
	if err := core.AtomicWrite(filepath.Join(resources, "pinyin_simp.txt"), []byte("你\tni\n")); err != nil {
		t.Fatal(err)
	}
	return DaemonOptions{Resources: resources, Directory: data, IdleTimeout: 100 * time.Millisecond}
}
func TestDaemonSingletonAndAuthenticatedShutdown(t *testing.T) {
	options := daemonFixture(t)
	options.IdleTimeout = time.Minute
	ready := make(chan Endpoint, 1)
	options.Ready = func(e Endpoint) error { ready <- e; return nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- RunDaemon(ctx, options) }()
	var endpoint Endpoint
	select {
	case endpoint = <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("daemon startup timed out")
	}
	if err := RunDaemon(ctx, options); err != nil {
		t.Fatal("contending launch", err)
	}
	if info, err := os.Stat(EndpointPath(options.Directory)); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("credentials are readable by other users")
	}
	client, err := Connect(ctx, endpoint.Address, endpoint.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err := client.Do(ctx, &wire.Request{Operation: wire.Shutdown}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not shut down")
	}
	if _, err := os.Stat(EndpointPath(options.Directory)); !os.IsNotExist(err) {
		t.Fatal("stale endpoint was not removed", err)
	}
}
func TestDaemonIdleExit(t *testing.T) {
	options := daemonFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started := time.Now()
	if err := RunDaemon(ctx, options); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil || time.Since(started) > time.Second {
		t.Fatal("idle exit did not occur")
	}
}

func TestDaemonWaitsForLastConnectionBeforeIdleExit(t *testing.T) {
	options := daemonFixture(t)
	options.IdleTimeout = 80 * time.Millisecond
	ready := make(chan Endpoint, 1)
	options.Ready = func(e Endpoint) error { ready <- e; return nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- RunDaemon(ctx, options) }()
	var endpoint Endpoint
	select {
	case endpoint = <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("startup timed out")
	}
	first, err := Connect(ctx, endpoint.Address, endpoint.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Connect(ctx, endpoint.Address, endpoint.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	first.Close()
	select {
	case err := <-done:
		t.Fatal("exited with an active connection", err)
	case <-time.After(3 * options.IdleTimeout):
	}
	second.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("did not exit after last connection closed")
	}
}

func TestDaemonCancelsAndJoinsBackgroundWorker(t *testing.T) {
	options := daemonFixture(t)
	started, stopped := make(chan struct{}), make(chan struct{})
	options.Background = func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(stopped)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := RunDaemon(ctx, options); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	default:
		t.Fatal("background worker was not started")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("daemon returned before its background worker stopped")
	}
}
