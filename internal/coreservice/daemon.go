package coreservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"time"

	"taosu/internal/core"
	"taosu/internal/filelock"
	"taosu/internal/protocol"
)

type Endpoint struct {
	Version    uint32 `json:"version"`
	Address    string `json:"address"`
	Token      string `json:"token"`
	PID        int    `json:"pid"`
	Executable string `json:"executable"`
}

type DaemonOptions struct {
	Resources, Directory string
	Dictionaries         fs.FS
	Executable           string
	Replace              bool
	Queries              core.Queries
	IdleTimeout          time.Duration
	Ready                func(Endpoint) error
	Background           func(context.Context)
}

// RunDaemon owns the process lock until all connections and background work end.
// Startup and replacement are serialized; only one runtime can own the user lock.
// Contending launches exit successfully; hosts wait for the atomically published
// endpoint, then authenticate. Credentials are never put on the command line.
func RunDaemon(ctx context.Context, options DaemonOptions) (runErr error) {
	startupCtx, cancelStartup := context.WithTimeout(ctx, 15*time.Second)
	defer cancelStartup()
	gatePath := filepath.Join(options.Directory, "tmp/core-start.lock")
	var gate *filelock.Lock
	var err error
	if options.Replace {
		gate, err = acquireUntil(startupCtx, gatePath)
	} else {
		gate, err = filelock.Acquire(gatePath)
	}
	if !options.Replace && errors.Is(err, filelock.ErrBusy) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() {
		if gate != nil {
			gate.Close()
		}
	}()
	if options.Executable == "" {
		options.Executable, err = os.Executable()
		if err != nil {
			return err
		}
	}
	lock, err := filelock.Acquire(LockPath(options.Directory))
	if errors.Is(err, filelock.ErrBusy) && options.Replace {
		stopErr := stopExisting(startupCtx, options.Directory)
		lock, err = acquireUntil(startupCtx, LockPath(options.Directory))
		if err != nil {
			return errors.Join(stopErr, err)
		}
	}
	if !options.Replace && errors.Is(err, filelock.ErrBusy) {
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	endpointPath := EndpointPath(options.Directory)
	// Only the lock owner may replace or remove the fixed endpoint.
	if err := os.Remove(endpointPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	shared, err := core.NewRuntimeWithDictionaries(options.Resources, options.Directory, options.Dictionaries)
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
	endpoint := Endpoint{Version: protocol.Version, Address: listener.Addr().String(), Token: hex.EncodeToString(secret), PID: os.Getpid(), Executable: options.Executable}
	data, err := json.Marshal(endpoint)
	if err != nil {
		return err
	}
	if err := core.AtomicWrite(endpointPath, data); err != nil {
		return err
	}
	defer os.Remove(endpointPath)
	if options.Ready != nil {
		if err := options.Ready(endpoint); err != nil {
			return err
		}
	}
	gate.Close()
	gate = nil
	cancelStartup()
	if options.Background != nil {
		backgroundDone := make(chan struct{})
		go func() {
			defer close(backgroundDone)
			options.Background(ctx)
		}()
		defer func() { cancel(); <-backgroundDone }()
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
