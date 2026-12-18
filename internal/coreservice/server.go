// Package coreservice exposes the shared input engine over authenticated loopback TCP.
package coreservice

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"taosu/internal/core"
	wire "taosu/internal/protocol"
)

const maxSessions = 128
const maxConnections = 128

type Server struct {
	token    string
	lookup   core.Lookup
	runtime  *core.Runtime
	queries  core.Queries
	Stop     func()
	active   atomic.Int64
	activity chan struct{}
}

func New(token string, lookup core.Lookup) (*Server, error) {
	if len(token) < 32 {
		return nil, fmt.Errorf("连接凭证至少需要 32 字节")
	}
	if lookup == nil {
		return nil, fmt.Errorf("缺少词库查询实现")
	}
	return &Server{token: token, lookup: lookup, activity: make(chan struct{}, 1)}, nil
}

// NewRuntimeServer uses one shared runtime for dictionaries, personal words and usage.
func NewRuntimeServer(token string, runtime *core.Runtime, queries ...core.Queries) (*Server, error) {
	if runtime == nil {
		return nil, fmt.Errorf("缺少共享运行时")
	}
	s, err := New(token, runtime.Lookup)
	if err != nil {
		return nil, err
	}
	s.runtime = runtime
	if len(queries) > 0 {
		s.queries = queries[0]
	}
	return s, nil
}

// Serve requires an explicit loopback listener. Cancellation closes active connections
// and discards their composition; neither commits nor keys are replayed on reconnect.
func (s *Server) ActiveConnections() int64 { return s.active.Load() }
func (s *Server) connectionChanged(delta int64) {
	s.active.Add(delta)
	select {
	case s.activity <- struct{}{}:
	default:
	}
}
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok || !address.IP.IsLoopback() {
		return fmt.Errorf("核心服务只能监听本机 TCP 地址")
	}
	var connections sync.Map
	var workers sync.WaitGroup
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-ctx.Done():
			listener.Close()
			connections.Range(func(key, _ any) bool { key.(net.Conn).Close(); return true })
		case <-finished:
		}
	}()
	defer workers.Wait()
	defer connections.Range(func(key, _ any) bool { key.(net.Conn).Close(); return true })
	slots := make(chan struct{}, maxConnections)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		select {
		case slots <- struct{}{}:
		default:
			conn.Close()
			continue
		}
		connections.Store(conn, true)
		s.connectionChanged(1)
		if ctx.Err() != nil {
			conn.Close()
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-slots; s.connectionChanged(-1); connections.Delete(conn); conn.Close() }()
			s.serveConnection(conn)
		}()
	}
}
func (s *Server) serveConnection(conn net.Conn) {
	sessions := make(map[uint64]*core.Session)
	defer func() {
		for _, session := range sessions {
			session.Close()
		}
	}()
	var sequence, nextID uint64
	authenticated := false
	for {
		if !authenticated {
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		} else {
			conn.SetReadDeadline(time.Time{})
		}
		request := new(wire.Request)
		if err := wire.ReadFrame(conn, request); err != nil {
			return
		}
		response := &wire.Response{Version: wire.Version, Sequence: request.Sequence, Session: request.Session}
		fatal := false
		switch {
		case request.Version != wire.Version:
			response.Error, fatal = "协议版本不兼容", true
		case request.Sequence == 0 || request.Sequence <= sequence:
			response.Error, fatal = "请求序号必须严格递增；禁止重试按键", true
		case !authenticated:
			if request.Operation != wire.Authenticate || subtle.ConstantTimeCompare([]byte(request.Token), []byte(s.token)) != 1 {
				response.Error, fatal = "身份验证失败", true
			} else {
				authenticated = true
			}
		default:
			switch request.Operation {
			case wire.Open:
				if len(sessions) >= maxSessions {
					response.Error = "输入会话数量超出限制"
					break
				}
				nextID++
				sessions[nextID] = core.NewSession(s.runtime, s.lookup, s.queries)
				response.Session = nextID
				response.View = sessionView(sessions[nextID])
			case wire.Shutdown:
				if s.Stop == nil {
					response.Error = "服务不支持关闭"
				} else {
					defer s.Stop()
					fatal = true
				}
			case wire.Handle, wire.Deactivate, wire.Poll, wire.Close, wire.Reload, wire.Exclude, wire.RestoreMode, wire.Discard, wire.Commit, wire.TestKey:
				session := sessions[request.Session]
				if session == nil {
					response.Error = "输入会话不存在"
					break
				}
				session.Poll()
				var result core.Result
				switch request.Operation {
				case wire.Handle, wire.TestKey:
					if err := validateEvent(request.Event); err != nil {
						response.Error = err.Error()
						break
					}
					event := core.Event{Key: core.Key(request.Event.Key), Text: request.Event.Text, Shortcut: request.Event.Shortcut, CapsLock: request.Event.CapsLock}
					if request.Operation == wire.TestKey {
						result.Handled = session.WantsEvent(event)
					} else {
						result = session.Handle(event)
					}
				case wire.Commit:
					result = session.Commit()
				case wire.Deactivate:
					result = session.Deactivate()
				case wire.Close:
					session.Close()
					delete(sessions, request.Session)
				case wire.Reload:
					if err := session.Reload(); err != nil {
						response.Error = err.Error()
					}
				case wire.Exclude:
					if err := session.Exclude(request.Word, request.Code); err != nil {
						response.Error = err.Error()
					}
				case wire.RestoreMode:
					if !session.Engine.RestoreMode(core.ModeState{Current: core.Mode(request.Mode), PreviousChinese: core.Mode(request.PreviousMode)}) {
						response.Error = "无法恢复输入模式"
					}
				case wire.Discard:
					session.Close()
				}
				response.Handled, response.Commit, response.Beep = result.Handled, result.Commit, result.Beep
				response.View = sessionView(session)
			default:
				response.Error = "未知操作"
			}
		}
		sequence = request.Sequence
		conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if err := wire.WriteFrame(conn, response); err != nil {
			return
		}
		if fatal {
			return
		}
	}
}
func validateEvent(event *wire.KeyEvent) error {
	if event == nil || event.Key < wire.Other || event.Key > wire.Delete {
		return fmt.Errorf("无效按键")
	}
	if event.Key == wire.Text {
		if event.Text == "" || len(event.Text) > 8 || !utf8.ValidString(event.Text) || utf8.RuneCountInString(event.Text) != 1 {
			return fmt.Errorf("文本按键必须是单个 Unicode 字符")
		}
	} else if event.Text != "" {
		return fmt.Errorf("非文本按键不能携带文本")
	}
	return nil
}
func sessionView(session *core.Session) *wire.View {
	v := session.View()
	state := session.Engine.ModeState()
	view := &wire.View{Mode: wire.Mode(v.Mode), Composition: v.Composition, MarkedText: v.MarkedText, Page: uint64(v.Page), Total: uint64(v.Total), Notice: v.Notice, Busy: v.Busy, Phrase: v.Phrase, EditingPhrase: v.EditingPhrase, DeletionAllowed: v.DeletionAllowed, Phase: uint8(session.Phase()), PersistentMode: wire.Mode(state.Current), PreviousMode: wire.Mode(state.PreviousChinese)}
	for _, row := range v.Rows {
		view.Candidates = append(view.Candidates, &wire.Candidate{Text: row.Text, Hint: row.Hint, Selected: row.Selected})
	}
	return view
}

// Client is a synchronous, ordered connection. It deliberately never retries requests.
// After any transport failure the caller must discard its native composition and
// open a fresh connection/session; the previous key may already have been processed.
type Client struct {
	conn     net.Conn
	sequence uint64
	version  uint32
	mu       sync.Mutex
}

func Connect(ctx context.Context, address, token string) (*Client, error) {
	return connectVersion(ctx, address, token, wire.Version)
}

// connectVersion is used only to authenticate and shut down a previous core.
// Version 2 and 3 share the authentication/shutdown frame layout.
func connectVersion(ctx context.Context, address, token string, version uint32) (*Client, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("只能连接本机核心服务")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	client := &Client{conn: conn, version: version}
	_, err = client.Do(ctx, &wire.Request{Operation: wire.Authenticate, Token: token})
	if err != nil {
		conn.Close()
		return nil, err
	}
	return client, nil
}
func (c *Client) Close() error { return c.conn.Close() }
func (c *Client) Do(ctx context.Context, request *wire.Request) (*wire.Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(2 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	c.conn.SetDeadline(deadline)
	stopCancel := context.AfterFunc(ctx, func() { c.conn.Close() })
	defer stopCancel()
	c.sequence++
	message := *request
	message.Version, message.Sequence = c.version, c.sequence
	if err := wire.WriteFrame(c.conn, &message); err != nil {
		c.conn.Close()
		return nil, err
	}
	response := new(wire.Response)
	if err := wire.ReadFrame(c.conn, response); err != nil {
		c.conn.Close()
		return nil, err
	}
	if response.Version != c.version || response.Sequence != message.Sequence {
		c.conn.Close()
		return nil, fmt.Errorf("核心响应与请求不匹配")
	}
	if response.Error != "" {
		return nil, fmt.Errorf("核心服务：%s", response.Error)
	}
	return response, nil
}

var _ io.Closer = (*Client)(nil)
