package coreservice

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"wubi/internal/core"
	pb "wubi/internal/protocol"
)

const testToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func startServer(t *testing.T) string {
	t.Helper()
	s, err := New(testToken, func(mode core.Mode, code string) []core.Candidate {
		if mode == core.Wubi && code == "wq" {
			return []core.Candidate{{Text: "你", Exact: true}}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("service shutdown hung with active clients")
		}
	})
	return listener.Addr().String()
}
func connectTest(t *testing.T, address string) *Client {
	t.Helper()
	client, err := Connect(context.Background(), address, testToken)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}
func call(t *testing.T, client *Client, session uint64, op pb.Operation, event *pb.KeyEvent) *pb.Response {
	t.Helper()
	r, err := client.Do(context.Background(), &pb.Request{Session: session, Operation: op, Event: event})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestIsolatedSessionsAndCommit(t *testing.T) {
	address := startServer(t)
	a, b := connectTest(t, address), connectTest(t, address)
	first := call(t, a, 0, pb.Operation_OPEN, nil).Session
	second := call(t, a, 0, pb.Operation_OPEN, nil).Session
	other := call(t, b, 0, pb.Operation_OPEN, nil).Session
	for _, c := range "wq" {
		call(t, a, first, pb.Operation_HANDLE, &pb.KeyEvent{Key: pb.Key_TEXT, Text: string(c)})
	}
	view := call(t, a, first, pb.Operation_POLL, nil).View
	if view.Composition != "wq" || len(view.Candidates) != 1 || view.Candidates[0].Text != "你" || !view.Candidates[0].Selected {
		t.Fatal(view)
	}
	for _, pair := range []struct {
		c  *Client
		id uint64
	}{{a, second}, {b, other}} {
		if r := call(t, pair.c, pair.id, pb.Operation_POLL, nil); r.View.Composition != "" {
			t.Fatal("session leaked", r)
		}
	}
	r := call(t, a, first, pb.Operation_HANDLE, &pb.KeyEvent{Key: pb.Key_SPACE})
	if !r.Handled || r.Commit != "你" || r.View.Composition != "" {
		t.Fatal(r)
	}
	call(t, a, first, pb.Operation_CLOSE, nil)
	if _, err := a.Do(context.Background(), &pb.Request{Session: first, Operation: pb.Operation_POLL}); err == nil {
		t.Fatal("closed session still exists")
	}
}
func TestAuthenticationAndSequence(t *testing.T) {
	address := startServer(t)
	if _, err := Connect(context.Background(), address, strings.Repeat("x", 64)); err == nil {
		t.Fatal("accepted wrong token")
	}
	conn, err := net.Dial("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	req := &pb.Request{Version: pb.Version, Sequence: 1, Operation: pb.Operation_AUTHENTICATE, Token: testToken}
	if err := pb.WriteFrame(conn, req); err != nil {
		t.Fatal(err)
	}
	r := new(pb.Response)
	if err := pb.ReadFrame(conn, r); err != nil || r.Error != "" {
		t.Fatal(err, r)
	}
	// A repeated request is rejected and the connection becomes unusable.
	if err := pb.WriteFrame(conn, req); err != nil {
		t.Fatal(err)
	}
	if err := pb.ReadFrame(conn, r); err != nil || r.Error == "" {
		t.Fatal(err, r)
	}
	if err := pb.ReadFrame(conn, r); err == nil {
		t.Fatal("connection survived duplicate sequence")
	}
}
func TestValidationDoesNotMutateSession(t *testing.T) {
	client := connectTest(t, startServer(t))
	id := call(t, client, 0, pb.Operation_OPEN, nil).Session
	for _, event := range []*pb.KeyEvent{nil, {Key: 999}, {Key: pb.Key_TEXT, Text: "abc"}, {Key: pb.Key_SPACE, Text: " "}} {
		if _, err := client.Do(context.Background(), &pb.Request{Session: id, Operation: pb.Operation_HANDLE, Event: event}); err == nil {
			t.Fatal("accepted invalid key", event)
		}
	}
	if r := call(t, client, id, pb.Operation_POLL, nil); r.View.Composition != "" {
		t.Fatal(r)
	}
}
func TestProtocolVersion(t *testing.T) {
	address := startServer(t)
	conn, err := net.Dial("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if err := pb.WriteFrame(conn, &pb.Request{Version: 999, Sequence: 1, Token: testToken}); err != nil {
		t.Fatal(err)
	}
	r := new(pb.Response)
	if err := pb.ReadFrame(conn, r); err != nil || r.Error == "" {
		t.Fatal(err, r)
	}
}
