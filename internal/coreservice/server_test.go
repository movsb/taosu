package coreservice

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"taosu/internal/core"
	wire "taosu/internal/protocol"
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
func call(t *testing.T, client *Client, session uint64, op wire.Operation, event *wire.KeyEvent) *wire.Response {
	t.Helper()
	r, err := client.Do(context.Background(), &wire.Request{Session: session, Operation: op, Event: event})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestIsolatedSessionsAndCommit(t *testing.T) {
	address := startServer(t)
	a, b := connectTest(t, address), connectTest(t, address)
	first := call(t, a, 0, wire.Open, nil).Session
	second := call(t, a, 0, wire.Open, nil).Session
	other := call(t, b, 0, wire.Open, nil).Session
	for _, c := range "wq" {
		call(t, a, first, wire.Handle, &wire.KeyEvent{Key: wire.Text, Text: string(c)})
	}
	view := call(t, a, first, wire.Poll, nil).View
	if view.Composition != "wq" || len(view.Candidates) != 1 || view.Candidates[0].Text != "你" || !view.Candidates[0].Selected {
		t.Fatal(view)
	}
	for _, pair := range []struct {
		c  *Client
		id uint64
	}{{a, second}, {b, other}} {
		if r := call(t, pair.c, pair.id, wire.Poll, nil); r.View.Composition != "" {
			t.Fatal("session leaked", r)
		}
	}
	r := call(t, a, first, wire.Handle, &wire.KeyEvent{Key: wire.Space})
	if !r.Handled || r.Commit != "你" || r.View.Composition != "" {
		t.Fatal(r)
	}
	call(t, a, first, wire.Close, nil)
	if _, err := a.Do(context.Background(), &wire.Request{Session: first, Operation: wire.Poll}); err == nil {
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
	req := &wire.Request{Version: wire.Version, Sequence: 1, Operation: wire.Authenticate, Token: testToken}
	if err := wire.WriteFrame(conn, req); err != nil {
		t.Fatal(err)
	}
	r := new(wire.Response)
	if err := wire.ReadFrame(conn, r); err != nil || r.Error != "" {
		t.Fatal(err, r)
	}
	// A repeated request is rejected and the connection becomes unusable.
	if err := wire.WriteFrame(conn, req); err != nil {
		t.Fatal(err)
	}
	if err := wire.ReadFrame(conn, r); err != nil || r.Error == "" {
		t.Fatal(err, r)
	}
	if err := wire.ReadFrame(conn, r); err == nil {
		t.Fatal("connection survived duplicate sequence")
	}
}
func TestValidationDoesNotMutateSession(t *testing.T) {
	client := connectTest(t, startServer(t))
	id := call(t, client, 0, wire.Open, nil).Session
	for _, event := range []*wire.KeyEvent{nil, {Key: 255}, {Key: wire.Text, Text: "abc"}, {Key: wire.Space, Text: " "}} {
		if _, err := client.Do(context.Background(), &wire.Request{Session: id, Operation: wire.Handle, Event: event}); err == nil {
			t.Fatal("accepted invalid key", event)
		}
	}
	if r := call(t, client, id, wire.Poll, nil); r.View.Composition != "" {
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
	if err := wire.WriteFrame(conn, &wire.Request{Version: 999, Sequence: 1, Token: testToken}); err != nil {
		t.Fatal(err)
	}
	r := new(wire.Response)
	if err := wire.ReadFrame(conn, r); err != nil || r.Error == "" {
		t.Fatal(err, r)
	}
}

func TestSharedRuntimeLearnsAcrossConnections(t *testing.T) {
	resources, directory := t.TempDir(), t.TempDir()
	if err := core.AtomicWrite(filepath.Join(resources, "wubi86_jidian.txt"), []byte("你\twq\n拟\trny\n")); err != nil {
		t.Fatal(err)
	}
	if err := core.AtomicWrite(filepath.Join(resources, "pinyin_simp.txt"), []byte("你\tni\n拟\tni\n")); err != nil {
		t.Fatal(err)
	}
	runtime, err := core.NewRuntime(resources, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	server, err := NewRuntimeServer(testToken, runtime)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, listener) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	client := connectTest(t, listener.Addr().String())
	id := call(t, client, 0, wire.Open, nil).Session
	call(t, client, id, wire.Handle, &wire.KeyEvent{Key: wire.RightShift})
	for _, c := range "ni" {
		call(t, client, id, wire.Handle, &wire.KeyEvent{Key: wire.Text, Text: string(c)})
	}
	result := call(t, client, id, wire.Handle, &wire.KeyEvent{Key: wire.Text, Text: "2"})
	if result.Commit != "拟" {
		t.Fatal(result)
	}
	other := connectTest(t, listener.Addr().String())
	otherID := call(t, other, 0, wire.Open, nil).Session
	call(t, other, otherID, wire.Handle, &wire.KeyEvent{Key: wire.RightShift})
	for _, c := range "ni" {
		result = call(t, other, otherID, wire.Handle, &wire.KeyEvent{Key: wire.Text, Text: string(c)})
	}
	if result.View.Candidates[0].Text != "拟" {
		t.Fatal("usage not shared across connections", result.View)
	}
	if err := runtime.Usage.Save(); err != nil {
		t.Fatal(err)
	}
	user, err := core.LoadUser(directory)
	if err != nil || user.Counts["拟"] != 1 {
		t.Fatal(user, err)
	}
}

type serviceQueries struct{}

func (serviceQueries) Unicode(context.Context, string) ([]core.Candidate, error) {
	return []core.Candidate{{Text: "😀", Hint: "U+1F600\tGRINNING FACE"}}, nil
}
func (serviceQueries) External(context.Context, core.Mode, string) (core.ExternalResult, error) {
	return core.ExternalResult{Words: []string{"你拟"}}, nil
}
func TestSessionWorkflowsOverTCP(t *testing.T) {
	options := daemonFixture(t)
	if err := core.AtomicWrite(filepath.Join(options.Resources, "wubi86_jidian.txt"), []byte("你\twq\n拟\trny\n")); err != nil {
		t.Fatal(err)
	}
	if err := core.AtomicWrite(filepath.Join(options.Resources, "pinyin_simp.txt"), []byte("你\tni\n拟\tni\n")); err != nil {
		t.Fatal(err)
	}
	options.Queries, options.IdleTimeout = serviceQueries{}, time.Minute
	ready := make(chan Endpoint, 1)
	options.Ready = func(e Endpoint) error { ready <- e; return nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunDaemon(ctx, options) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	var endpoint Endpoint
	select {
	case endpoint = <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("daemon startup timed out")
	}
	client := connectTestWithToken(t, endpoint)
	id := call(t, client, 0, wire.Open, nil).Session
	typeInput := func(text string) *wire.Response {
		var result *wire.Response
		for _, c := range text {
			event := &wire.KeyEvent{Key: wire.Text, Text: string(c)}
			if c == ' ' {
				event = &wire.KeyEvent{Key: wire.Space}
			}
			result = call(t, client, id, wire.Handle, event)
		}
		return result
	}
	typeInput("u?face")
	deadline := time.Now().Add(2 * time.Second)
	for result := call(t, client, id, wire.Poll, nil); result.View.Busy; result = call(t, client, id, wire.Poll, nil) {
		if time.Now().After(deadline) {
			t.Fatal("query timed out")
		}
		time.Sleep(time.Millisecond)
	}
	if result := call(t, client, id, wire.Handle, &wire.KeyEvent{Key: wire.Enter}); result.Commit != "😀" {
		t.Fatal(result)
	}
	typeInput("zmwq rny ")
	result := call(t, client, id, wire.Handle, &wire.KeyEvent{Key: wire.Enter})
	if result.View.Phase != uint8(core.ChoosingReading) || result.View.Candidates[0].Text != "ni ni" || !result.View.EditingPhrase {
		t.Fatal(result.View)
	}
	result = call(t, client, id, wire.Handle, &wire.KeyEvent{Key: wire.Space})
	if result.Commit != "" || result.View.EditingPhrase {
		t.Fatal(result)
	}
	user, err := core.LoadUser(options.Directory)
	if err != nil || user.Manual["你拟"] != "ni ni" {
		t.Fatal(user, err)
	}
	if _, err := client.Do(ctx, &wire.Request{Session: id, Operation: wire.Exclude, Word: "你", Code: "wq"}); err != nil {
		t.Fatal(err)
	}
	result = typeInput("wq")
	for _, candidate := range result.View.Candidates {
		if candidate.Text == "你" {
			t.Fatal("deleted candidate still visible")
		}
	}
	call(t, client, id, wire.Discard, nil)
	if _, err := client.Do(ctx, &wire.Request{Session: id, Operation: wire.RestoreMode, Mode: wire.English, PreviousMode: wire.Pinyin}); err != nil {
		t.Fatal(err)
	}
	result = call(t, client, id, wire.Handle, &wire.KeyEvent{Key: wire.LeftShift})
	if result.View.Mode != wire.Pinyin || result.View.PersistentMode != wire.Pinyin {
		t.Fatal(result.View)
	}
}
func connectTestWithToken(t *testing.T, endpoint Endpoint) *Client {
	t.Helper()
	client, err := Connect(context.Background(), endpoint.Address, endpoint.Token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}
