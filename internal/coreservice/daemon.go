package coreservice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"taosu/internal/core"
	"taosu/internal/filelock"
	"taosu/internal/protocol"
)

type Endpoint struct {
	Version uint32 `json:"version"`
	Address string `json:"address"`
	Token   string `json:"token"`
	PID     int    `json:"pid"`
}

// EndpointPath is specific to the installed executable's content. Old loaded
// hosts and new installations can coexist while sharing locked personal files.
func EndpointPath(directory, executable string) (string, error) {
	f, err := os.Open(executable)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return filepath.Join(directory, "tmp", fmt.Sprintf("core-v%d-%x.json", protocol.Version, hash.Sum(nil))), nil
}

type DaemonOptions struct {
	Resources, Directory, EndpointPath string
	Queries                            core.Queries
	IdleTimeout                        time.Duration
	Ready                              func(Endpoint) error
}

// RunDaemon owns the process lock until all connections and background work end.
// Contending launches exit successfully; hosts wait for the atomically published
// endpoint, then authenticate. Credentials are never put on the command line.
func RunDaemon(ctx context.Context, options DaemonOptions) (runErr error) {
	lock, err := filelock.Acquire(options.EndpointPath + ".lock")
	if errors.Is(err, filelock.ErrBusy) {
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	// A record left by a terminated process cannot be used for this new instance.
	if err := os.Remove(options.EndpointPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	shared, err := core.NewRuntime(options.Resources, options.Directory)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, shared.Close()) }()
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	server, err := NewRuntimeServer(hex.EncodeToString(secret), shared, options.Queries)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server.Stop = cancel
	endpoint := Endpoint{Version: protocol.Version, Address: listener.Addr().String(), Token: hex.EncodeToString(secret), PID: os.Getpid()}
	data, err := json.Marshal(endpoint)
	if err != nil {
		return err
	}
	if err := core.AtomicWrite(options.EndpointPath, data); err != nil {
		return err
	}
	defer os.Remove(options.EndpointPath)
	if options.Ready != nil {
		if err := options.Ready(endpoint); err != nil {
			return err
		}
	}
	idle := options.IdleTimeout
	if idle <= 0 {
		idle = 2 * time.Minute
	}
	watchDone := make(chan struct{})
	defer func() { cancel(); <-watchDone }()
	go func() {
		defer close(watchDone)
		timer := time.NewTimer(idle)
		defer timer.Stop()
		var due <-chan time.Time = timer.C
		for {
			select {
			case <-ctx.Done():
				return
			case <-server.activity:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				due = nil
				if server.ActiveConnections() == 0 {
					timer.Reset(idle)
					due = timer.C
				}
			case <-due:
				if server.ActiveConnections() == 0 {
					cancel()
					return
				}
				due = nil
			}
		}
	}()
	return server.Serve(ctx, listener)
}
