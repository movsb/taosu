package coreservice

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	wire "taosu/internal/protocol"
)

func TestStopPreviousProtocolCore(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "tmp"), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(Endpoint{Version: 2, Address: listener.Addr().String(), Token: testToken})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(EndpointPath(directory), data, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		for i, operation := range []wire.Operation{wire.Authenticate, wire.Shutdown} {
			var request wire.Request
			if err := wire.ReadFrame(conn, &request); err != nil {
				done <- err
				return
			}
			if request.Version != 2 || request.Operation != operation || request.Sequence != uint64(i+1) || (i == 0 && request.Token != testToken) {
				done <- fmt.Errorf("incorrect old-core shutdown handshake at step %d", i)
				return
			}
			if err := wire.WriteFrame(conn, &wire.Response{Version: 2, Sequence: request.Sequence}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := stopExisting(ctx, directory); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
