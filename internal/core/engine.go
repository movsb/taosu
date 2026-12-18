// Package core contains input rules without dependencies on a window system or transport.
// A host sends normalized keys; each focused input context owns one Engine.
package core

import "strings"

type Mode uint8

const (
	Wubi Mode = iota
	Pinyin
	English
)

type Key uint8

const (
	Other Key = iota
	Text
	Space
	Tab
	Enter
	Escape
	Backspace
	Up
	Down
	LeftShift
	RightShift
	Left
	Right
	Delete
)

const PageSize = 5

type Event struct {
	Key      Key
	Text     string
	Shortcut bool
	CapsLock bool
}

type Candidate struct {
	Text  string
	Hint  string
	Exact bool
}

type Result struct {
	Handled bool
	Commit  string
	Beep    bool
	Hint    string
}

type ModeState struct {
	Current         Mode
	PreviousChinese Mode
}

type Lookup func(Mode, string) []Candidate

type Engine struct {
	lookup        Lookup
	confirm       func(string)
	mode          Mode
	previous      Mode
	temporary     bool
	code          string
	candidates    []Candidate
	selected      int
	doubleClosing bool
	singleClosing bool
	decimal       decimalContext
}

type decimalContext uint8

const (
	noDecimal decimalContext = iota
	digit
	point
	deletedPoint
)

func NewEngine(lookup Lookup) *Engine   { return &Engine{lookup: lookup} }
func (e *Engine) Mode() Mode            { return e.mode }
func (e *Engine) Code() string          { return e.code }
func (e *Engine) Selected() int         { return e.selected }
func (e *Engine) TemporaryPinyin() bool { return e.temporary }

// Candidates is owned by the engine and must not be modified by the caller.
func (e *Engine) Candidates() []Candidate        { return e.candidates }
func (e *Engine) OnConfirm(confirm func(string)) { e.confirm = confirm }
func (e *Engine) ModeState() ModeState {
	mode := e.mode
	if e.temporary {
		mode = Wubi
	}
	return ModeState{mode, e.previous}
}
func (e *Engine) RestoreMode(state ModeState) bool {
	if e.code != "" || e.temporary || state.Current > English || state.PreviousChinese > Pinyin {
		return false
	}
	e.Discard()
	e.mode, e.previous = state.Current, state.PreviousChinese
	return true
}
func (e *Engine) Refresh() {
	e.candidates = nil
	if e.code != "" && e.lookup != nil {
		e.candidates = e.lookup(e.mode, e.code)
	}
	e.selected = 0
}
func (e *Engine) clear() {
	e.code, e.selected, e.candidates = "", 0, nil
	if e.temporary {
		e.mode, e.temporary = Wubi, false
	}
}
func (e *Engine) Discard() {
	e.clear()
	e.doubleClosing, e.singleClosing, e.decimal = false, false, noDecimal
}
func (e *Engine) special() bool {
	return strings.HasPrefix(e.code, "u+") || strings.HasPrefix(e.code, "U+") || strings.HasPrefix(e.code, "p?") || strings.HasPrefix(e.code, "P?")
}
func (e *Engine) Deactivate() Result {
	var text string
	if !e.special() {
		text = e.accept()
	}
	e.Discard()
	return Result{Commit: text}
}
func (e *Engine) accept() string {
	text := e.code
	if len(e.candidates) > 0 {
		text = e.candidates[e.selected].Text
		if e.confirm != nil {
			e.confirm(text)
		}
	}
	e.clear()
	return text
}
func (e *Engine) punctuation(text string) string {
	switch text {
	case "\"":
		e.doubleClosing = !e.doubleClosing
		if e.doubleClosing {
			return "“"
		}
		return "”"
	case "'":
		e.singleClosing = !e.singleClosing
		if e.singleClosing {
			return "‘"
		}
		return "’"
	}
	return symbols[text]
}

var symbols = map[string]string{
	",": "，", ".": "。", "?": "？", "!": "！", ":": "：", ";": "；", "\\": "、",
	"(": "（", ")": "）", "[": "【", "]": "】", "<": "《", ">": "》", "^": "……",
	"_": "——", "$": "￥", "~": "～", "`": "`",
}

func (e *Engine) Handle(event Event) Result {
	before := e.decimal
	r := e.handle(event)
	switch {
	case event.Key == LeftShift || event.Key == RightShift || event.Shortcut || e.mode == English:
		e.decimal = noDecimal
	case !r.Handled && event.Key == Backspace && before == point:
		e.decimal = deletedPoint
	default:
		output := r.Commit
		if output == "" && !r.Handled && event.Key == Text {
			output = event.Text
		}
		switch {
		case output == "." && event.Key == Text && event.Text == "." && !event.CapsLock && before == digit:
			e.decimal = point
		case len(output) > 0 && output[len(output)-1] >= '0' && output[len(output)-1] <= '9':
			e.decimal = digit
		default:
			e.decimal = noDecimal
		}
	}
	if strings.HasSuffix(r.Commit, "“") || strings.HasSuffix(r.Commit, "‘") {
		r.Hint = "左"
	}
	if strings.HasSuffix(r.Commit, "”") || strings.HasSuffix(r.Commit, "’") {
		r.Hint = "右"
	}
	if event.Key == LeftShift || event.Key == RightShift || (event.Key == Text && event.Text == ";" && e.temporary) {
		r.Hint = [...]string{"五", "拼", "英"}[e.mode]
	}
	return r
}
func (e *Engine) handle(event Event) Result {
	if event.Key == LeftShift || event.Key == RightShift {
		text := e.code
		if e.special() {
			text = ""
		}
		e.clear()
		e.doubleClosing, e.singleClosing = false, false
		if event.Key == LeftShift {
			if e.mode == English {
				e.mode = e.previous
			} else {
				e.previous, e.mode = e.mode, English
			}
		} else {
			if e.mode == Pinyin {
				e.mode = Wubi
			} else {
				e.mode = Pinyin
			}
			e.previous = e.mode
		}
		return Result{Handled: true, Commit: text}
	}
	if event.Shortcut || event.CapsLock {
		var text string
		if !e.special() {
			text = e.accept()
		}
		e.clear()
		return Result{Commit: text}
	}
	if e.mode == English {
		return Result{}
	}
	if e.special() {
		return e.handleSpecial(event)
	}
	if event.Key == Text && (((e.code == "u" || e.code == "U") && event.Text == "+") || ((e.code == "p" || e.code == "P") && event.Text == "?")) {
		e.code += event.Text
		e.candidates, e.selected = nil, 0
		return Result{Handled: true}
	}
	switch event.Key {
	case Tab:
		if e.code == "z" {
			e.clear()
			return Result{Handled: true, Commit: "\t"}
		}
	case Escape:
		active := e.code != "" || e.temporary
		e.clear()
		return Result{Handled: active}
	case Backspace:
		if e.code == "" {
			active := e.temporary
			e.clear()
			return Result{Handled: active}
		}
		e.code = e.code[:len(e.code)-1]
		e.Refresh()
		return Result{Handled: true}
	case Enter, Space:
		if e.temporary && e.code == "" {
			e.clear()
			return Result{Handled: true, Commit: "；"}
		}
		if e.code == "" {
			return Result{}
		}
		if event.Key == Space {
			return Result{Handled: true, Commit: e.accept()}
		}
		text := e.code
		e.clear()
		return Result{Handled: true, Commit: text}
	case Up, Down:
		if len(e.candidates) == 0 {
			return Result{Handled: e.code != ""}
		}
		if event.Key == Up && e.selected > 0 {
			e.selected--
		}
		if event.Key == Down && e.selected+1 < len(e.candidates) {
			e.selected++
		}
		return Result{Handled: true}
	}
	if event.Key != Text {
		return Result{Commit: e.accept()}
	}
	c := event.Text
	if asciiLetter(c) || (c == "'" && e.mode == Pinyin && e.code != "") {
		e.code += c
		e.Refresh()
		return Result{Handled: true}
	}
	if e.code != "" && len(e.candidates) == 0 && len(c) == 1 && c[0] >= 33 && c[0] <= 126 {
		e.code += c
		e.Refresh()
		return Result{Handled: true}
	}
	if c == ";" && e.mode == Wubi && e.code == "" {
		e.temporary, e.mode = true, Pinyin
		return Result{Handled: true}
	}
	if len(e.candidates) > 0 {
		if len(c) == 1 && c[0] >= '1' && c[0] <= '9' {
			index := e.selected/PageSize*PageSize + int(c[0]-'1')
			if c[0] <= '5' && index < len(e.candidates) {
				e.selected = index
				return Result{Handled: true, Commit: e.accept()}
			}
			return Result{Handled: true}
		}
		if c == "," || c == "." {
			start := e.selected / PageSize * PageSize
			if c == "," && start >= PageSize {
				e.selected = start - PageSize
			}
			if c == "." && start+PageSize < len(e.candidates) {
				e.selected = start + PageSize
			}
			return Result{Handled: true}
		}
	}
	var symbol string
	if c == "." && e.decimal == digit {
		symbol = "."
	} else {
		symbol = e.punctuation(c)
	}
	if symbol != "" {
		return Result{Handled: true, Commit: e.accept() + symbol}
	}
	return Result{Commit: e.accept()}
}
func asciiLetter(s string) bool {
	return len(s) == 1 && ((s[0] >= 'a' && s[0] <= 'z') || (s[0] >= 'A' && s[0] <= 'Z'))
}
func (e *Engine) handleSpecial(event Event) Result {
	hex := e.code[1] == '+'
	switch event.Key {
	case Escape:
		e.clear()
	case Backspace:
		e.code = e.code[:len(e.code)-1]
		e.Refresh()
	case Enter, Space:
		if !hex && event.Key == Space {
			if len(e.code) >= 130 {
				return Result{Handled: true, Beep: true}
			}
			e.code += " "
			break
		}
		var text string
		var ok bool
		if hex {
			text, ok = UnicodeCodepoint(e.code[2:])
		} else {
			text, ok = PinyinTones(e.code[2:])
		}
		if !ok {
			return Result{Handled: true, Beep: true}
		}
		e.clear()
		return Result{Handled: true, Commit: text}
	default:
		c := event.Text
		valid := event.Key == Text && len(c) == 1
		if hex {
			valid = valid && len(e.code) < 8 && strings.ContainsAny(c, "0123456789abcdefABCDEF")
		} else {
			valid = valid && len(e.code) < 130 && (asciiLetter(c) || strings.ContainsAny(c, "12345'"))
		}
		if !valid {
			return Result{Handled: true, Beep: true}
		}
		e.code += c
	}
	return Result{Handled: true}
}
