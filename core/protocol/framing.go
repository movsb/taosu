package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
	"unicode/utf8"
)

const Version = 3
const MaxFrameSize = 1024 * 1024
const MaxCandidates = 5

// ReadFrame handles split TCP packets and bounds sizes before allocating memory.
// A decode failure is fatal: the caller must close the connection.
func ReadFrame(r io.Reader, message any) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > MaxFrameSize {
		return fmt.Errorf("无效消息长度：%d", size)
	}
	body := make([]byte, int(size))
	if _, err := io.ReadFull(r, body); err != nil {
		return err
	}
	return Unmarshal(body, message)
}
func WriteFrame(w io.Writer, message any) error {
	body, err := Marshal(message)
	if err != nil {
		return err
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(body)))
	if err := writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, body)
}
func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 || n > len(data) {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

type encoder struct {
	data []byte
	err  error
}

func (e *encoder) byte(v byte) { e.data = append(e.data, v) }
func (e *encoder) bool(v bool) {
	if v {
		e.byte(1)
	} else {
		e.byte(0)
	}
}
func (e *encoder) u32(v uint32) { e.data = binary.BigEndian.AppendUint32(e.data, v) }
func (e *encoder) u64(v uint64) { e.data = binary.BigEndian.AppendUint64(e.data, v) }
func (e *encoder) text(v string) {
	if len(v) > MaxFrameSize || !utf8.ValidString(v) {
		e.err = fmt.Errorf("无效 UTF-8 字符串或长度超限")
		return
	}
	e.u32(uint32(len(v)))
	e.data = append(e.data, v...)
}
func Marshal(message any) ([]byte, error) {
	e := new(encoder)
	switch m := message.(type) {
	case *Request:
		if m == nil {
			return nil, fmt.Errorf("空请求")
		}
		e.byte(1)
		e.u32(m.Version)
		e.u64(m.Sequence)
		e.u64(m.Session)
		e.byte(byte(m.Operation))
		e.text(m.Token)
		e.bool(m.Event != nil)
		if m.Event != nil {
			e.byte(byte(m.Event.Key))
			e.text(m.Event.Text)
			e.bool(m.Event.Shortcut)
			e.bool(m.Event.CapsLock)
		}
		e.text(m.Word)
		e.text(m.Code)
		e.byte(byte(m.Mode))
		e.byte(byte(m.PreviousMode))
	case *Response:
		if m == nil {
			return nil, fmt.Errorf("空响应")
		}
		e.byte(2)
		e.u32(m.Version)
		e.u64(m.Sequence)
		e.u64(m.Session)
		e.text(m.Error)
		e.bool(m.Handled)
		e.text(m.Commit)
		e.bool(m.Beep)
		e.bool(m.View != nil)
		if v := m.View; v != nil {
			e.byte(byte(v.Mode))
			e.text(v.Composition)
			e.text(v.MarkedText)
			if len(v.Candidates) > MaxCandidates {
				return nil, fmt.Errorf("候选数量超限")
			}
			e.u32(uint32(len(v.Candidates)))
			for _, c := range v.Candidates {
				if c == nil {
					return nil, fmt.Errorf("空候选")
				}
				e.text(c.Text)
				e.text(c.Hint)
				e.bool(c.Selected)
			}
			e.u64(v.Page)
			e.u64(v.Total)
			e.text(v.Notice)
			e.bool(v.Busy)
			e.text(v.Phrase)
			e.bool(v.EditingPhrase)
			e.bool(v.DeletionAllowed)
			e.byte(v.Phase)
			e.byte(byte(v.PersistentMode))
			e.byte(byte(v.PreviousMode))
		}
	default:
		return nil, fmt.Errorf("未知消息类型")
	}
	if e.err != nil {
		return nil, e.err
	}
	if len(e.data) > MaxFrameSize {
		return nil, fmt.Errorf("消息长度超限")
	}
	return e.data, nil
}

type decoder struct {
	data []byte
	err  error
}

func (d *decoder) take(n int) []byte {
	if n < 0 || n > len(d.data) || d.err != nil {
		d.err = io.ErrUnexpectedEOF
		return nil
	}
	b := d.data[:n]
	d.data = d.data[n:]
	return b
}
func (d *decoder) byte() byte {
	b := d.take(1)
	if b == nil {
		return 0
	}
	return b[0]
}
func (d *decoder) bool() bool {
	b := d.byte()
	if b > 1 {
		d.err = fmt.Errorf("无效布尔值")
	}
	return b == 1
}
func (d *decoder) u32() uint32 {
	b := d.take(4)
	if b == nil {
		return 0
	}
	return binary.BigEndian.Uint32(b)
}
func (d *decoder) u64() uint64 {
	b := d.take(8)
	if b == nil {
		return 0
	}
	return binary.BigEndian.Uint64(b)
}
func (d *decoder) text() string {
	n := d.u32()
	if n > MaxFrameSize {
		d.err = fmt.Errorf("字符串长度超限")
		return ""
	}
	b := d.take(int(n))
	if !utf8.Valid(b) {
		d.err = fmt.Errorf("无效 UTF-8 字符串")
		return ""
	}
	return string(b)
}
func Unmarshal(body []byte, message any) error {
	if len(body) == 0 || len(body) > MaxFrameSize {
		return fmt.Errorf("无效消息长度")
	}
	d := &decoder{data: body}
	kind := d.byte()
	switch m := message.(type) {
	case *Request:
		if m == nil || kind != 1 {
			return fmt.Errorf("无效请求类型")
		}
		v := Request{Version: d.u32(), Sequence: d.u64(), Session: d.u64(), Operation: Operation(d.byte()), Token: d.text()}
		if d.bool() {
			v.Event = &KeyEvent{Key: Key(d.byte()), Text: d.text(), Shortcut: d.bool(), CapsLock: d.bool()}
		}
		v.Word, v.Code, v.Mode, v.PreviousMode = d.text(), d.text(), Mode(d.byte()), Mode(d.byte())
		if d.err == nil && len(d.data) == 0 {
			*m = v
		}
	case *Response:
		if m == nil || kind != 2 {
			return fmt.Errorf("无效响应类型")
		}
		v := Response{Version: d.u32(), Sequence: d.u64(), Session: d.u64(), Error: d.text(), Handled: d.bool(), Commit: d.text(), Beep: d.bool()}
		if d.bool() {
			view := &View{Mode: Mode(d.byte()), Composition: d.text(), MarkedText: d.text()}
			n := d.u32()
			if n > MaxCandidates {
				return fmt.Errorf("候选数量超限")
			}
			for i := uint32(0); i < n; i++ {
				view.Candidates = append(view.Candidates, &Candidate{Text: d.text(), Hint: d.text(), Selected: d.bool()})
			}
			view.Page, view.Total, view.Notice, view.Busy = d.u64(), d.u64(), d.text(), d.bool()
			view.Phrase, view.EditingPhrase, view.DeletionAllowed = d.text(), d.bool(), d.bool()
			view.Phase, view.PersistentMode, view.PreviousMode = d.byte(), Mode(d.byte()), Mode(d.byte())
			v.View = view
		}
		if d.err == nil && len(d.data) == 0 {
			*m = v
		}
	default:
		return fmt.Errorf("未知消息类型")
	}
	if d.err != nil {
		return d.err
	}
	if len(d.data) != 0 {
		return fmt.Errorf("消息含有多余字段，请核对协议版本")
	}
	return nil
}
