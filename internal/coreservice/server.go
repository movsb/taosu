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
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	"wubi/internal/core"
	pb "wubi/internal/protocol"
)

const maxSessions = 128
const maxConnections = 128

type Server struct {
	token  string
	lookup core.Lookup
}

func New(token string, lookup core.Lookup) (*Server, error) {
	if len(token) < 32 {
		return nil, fmt.Errorf("连接凭证至少需要 32 字节")
	}
	if lookup == nil {
		return nil, fmt.Errorf("缺少词库查询实现")
	}
	return &Server{token: token, lookup: lookup}, nil
}

// Serve requires an explicit loopback listener. Cancellation closes active connections
// and discards their composition; neither commits nor keys are replayed on reconnect.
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
		if ctx.Err() != nil {
			conn.Close()
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-slots; connections.Delete(conn); conn.Close() }()
			s.serveConnection(conn)
		}()
	}
}
func (s *Server) serveConnection(conn net.Conn) {
	sessions := make(map[uint64]*core.Engine)
	var sequence, nextID uint64
	authenticated := false
	for {
		if !authenticated {
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		} else {
			conn.SetReadDeadline(time.Time{})
		}
		request := new(pb.Request)
		if err := pb.ReadFrame(conn, request); err != nil {
			return
		}
		response := &pb.Response{Version: pb.Version, Sequence: request.Sequence, Session: request.Session}
		fatal := false
		switch {
		case request.Version != pb.Version:
			response.Error, fatal = "协议版本不兼容", true
		case request.Sequence == 0 || request.Sequence <= sequence:
			response.Error, fatal = "请求序号必须严格递增；禁止重试按键", true
		case !authenticated:
			if request.Operation != pb.Operation_AUTHENTICATE || subtle.ConstantTimeCompare([]byte(request.Token), []byte(s.token)) != 1 {
				response.Error, fatal = "身份验证失败", true
			} else {
				authenticated = true
			}
		default:
			switch request.Operation {
			case pb.Operation_OPEN:
				if len(sessions) >= maxSessions {
					response.Error = "输入会话数量超出限制"
					break
				}
				nextID++
				sessions[nextID] = core.NewEngine(s.lookup)
				response.Session = nextID
				response.View = engineView(sessions[nextID], "")
			case pb.Operation_HANDLE, pb.Operation_DEACTIVATE, pb.Operation_POLL, pb.Operation_CLOSE:
				engine := sessions[request.Session]
				if engine == nil {
					response.Error = "输入会话不存在"
					break
				}
				var result core.Result
				switch request.Operation {
				case pb.Operation_HANDLE:
					if err := validateEvent(request.Event); err != nil {
						response.Error = err.Error()
						break
					}
					result = engine.Handle(core.Event{Key: core.Key(request.Event.Key), Text: request.Event.Text, Shortcut: request.Event.Shortcut, CapsLock: request.Event.CapsLock})
				case pb.Operation_DEACTIVATE:
					result = engine.Deactivate()
				case pb.Operation_CLOSE:
					engine.Discard()
					delete(sessions, request.Session)
				}
				response.Handled, response.Commit, response.Beep = result.Handled, result.Commit, result.Beep
				response.View = engineView(engine, result.Hint)
			default:
				response.Error = "未知操作"
			}
		}
		sequence = request.Sequence
		conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if err := pb.WriteFrame(conn, response); err != nil {
			return
		}
		if fatal {
			return
		}
	}
}
func validateEvent(event *pb.KeyEvent) error {
	if event == nil || event.Key < pb.Key_OTHER || event.Key > pb.Key_RIGHT_SHIFT {
		return fmt.Errorf("无效按键")
	}
	if event.Key == pb.Key_TEXT {
		if event.Text == "" || len(event.Text) > 8 || !utf8.ValidString(event.Text) || utf8.RuneCountInString(event.Text) != 1 {
			return fmt.Errorf("文本按键必须是单个 Unicode 字符")
		}
	} else if event.Text != "" {
		return fmt.Errorf("非文本按键不能携带文本")
	}
	return nil
}
func engineView(engine *core.Engine, notice string) *pb.View {
	view := &pb.View{Mode: pb.Mode(engine.Mode()), Composition: engine.Code(), MarkedText: engine.Code(), Page: uint64(engine.Selected() / core.PageSize), Total: uint64(len(engine.Candidates())), Notice: notice, DeletionAllowed: true}
	if engine.TemporaryPinyin() {
		view.MarkedText = ";" + view.MarkedText
	}
	start := engine.Selected() / core.PageSize * core.PageSize
	for i := start; i < len(engine.Candidates()) && i < start+core.PageSize; i++ {
		c := engine.Candidates()[i]
		view.Candidates = append(view.Candidates, &pb.Candidate{Text: c.Text, Hint: c.Hint, Selected: i == engine.Selected()})
	}
	return view
}

// Client is a synchronous, ordered connection. It deliberately never retries requests.
// After any transport failure the caller must discard its native composition and
// open a fresh connection/session; the previous key may already have been processed.
type Client struct {
	conn     net.Conn
	sequence uint64
	mu       sync.Mutex
}

func Connect(ctx context.Context, address, token string) (*Client, error) {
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
	client := &Client{conn: conn}
	_, err = client.Do(ctx, &pb.Request{Operation: pb.Operation_AUTHENTICATE, Token: token})
	if err != nil {
		conn.Close()
		return nil, err
	}
	return client, nil
}
func (c *Client) Close() error { return c.conn.Close() }
func (c *Client) Do(ctx context.Context, request *pb.Request) (*pb.Response, error) {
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
	c.sequence++
	message := proto.Clone(request).(*pb.Request)
	message.Version, message.Sequence = pb.Version, c.sequence
	if err := pb.WriteFrame(c.conn, message); err != nil {
		c.conn.Close()
		return nil, err
	}
	response := new(pb.Response)
	if err := pb.ReadFrame(c.conn, response); err != nil {
		c.conn.Close()
		return nil, err
	}
	if response.Version != pb.Version || response.Sequence != message.Sequence {
		c.conn.Close()
		return nil, fmt.Errorf("核心响应与请求不匹配")
	}
	if response.Error != "" {
		return nil, fmt.Errorf("核心服务：%s", response.Error)
	}
	return response, nil
}

var _ io.Closer = (*Client)(nil)
