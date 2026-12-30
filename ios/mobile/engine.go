// Package mobile adapts the shared input rules to an in-process keyboard.
package mobile

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"taosu/core"
)

type Row struct {
	Text string `json:"text"`
	Hint string `json:"hint"`
}

type Response struct {
	Handled    bool     `json:"handled"`
	Commit     string   `json:"commit"`
	Code       string   `json:"code"`
	Rows       []Row    `json:"rows"`
	Page       int      `json:"page"`
	Total      int      `json:"total"`
	Error      string   `json:"error"`
	Candidates []string `json:"candidates"`
}

const candidateLimit = 30

type Engine struct{ engine *core.Engine }

func (e *Engine) OnConfirm(f func(string)) { e.engine.OnConfirm(f) }

func New(lookup core.Lookup) *Engine {
	if lookup == nil {
		return &Engine{core.NewEngine(nil)}
	}
	return &Engine{core.NewEngine(func(mode core.Mode, code string) []core.Candidate {
		values := lookup(mode, code)
		if len(values) > candidateLimit {
			// Keep the mobile list bounded before serialization and selection.
			// Copy so the session need not retain the full lookup result slice.
			return append([]core.Candidate(nil), values[:candidateLimit]...)
		}
		return values
	})}
}

// Request keeps UI-only actions separate from literal symbol keys. In particular,
// tapping a number must never select a candidate or turn punctuation into paging.
func (e *Engine) Request(action string, key core.Key, text string) Response {
	var result core.Result
	switch action {
	case "view":
	case "discard":
		e.engine.Discard()
	case "commit":
		result = e.engine.Handle(core.Event{Key: core.Space})
	case "select":
		if key >= core.PageSize || int(key)+e.page()*core.PageSize >= len(e.engine.Candidates()) {
			return e.response(core.Result{}, "候选已失效")
		}
		result = e.engine.Handle(core.Event{Key: core.Text, Text: string(rune('1' + key))})
	case "select-candidate":
		index, err := strconv.Atoi(text)
		if err != nil || index < 0 || index >= len(e.engine.Candidates()) {
			return e.response(core.Result{}, "候选已失效")
		}
		targetPage := index / core.PageSize
		for e.page() != targetPage {
			key := "."
			if e.page() > targetPage {
				key = ","
			}
			e.engine.Handle(core.Event{Key: core.Text, Text: key})
		}
		result = e.engine.Handle(core.Event{Key: core.Text, Text: string(rune('1' + index%core.PageSize))})
	case "previous", "next":
		if len(e.engine.Candidates()) > 0 {
			value := ","
			if action == "next" {
				value = "."
			}
			result = e.engine.Handle(core.Event{Key: core.Text, Text: value})
		}
	case "literal":
		if !utf8.ValidString(text) || utf8.RuneCountInString(text) != 1 {
			return e.response(core.Result{}, "无效字符")
		}
		result = e.engine.Handle(core.Event{Key: core.Space})
		result.Handled = true
		result.Commit += text
	case "key":
		if key > core.Delete || (key == core.Text && (!utf8.ValidString(text) || utf8.RuneCountInString(text) != 1)) || (key != core.Text && text != "") {
			return e.response(core.Result{}, "无效按键")
		}
		if key == core.LeftShift || key == core.RightShift {
			return e.response(core.Result{}, "手机键盘仅支持五笔输入")
		}
		// The desktop engine uses a leading semicolon for temporary Pinyin.
		// On mobile it remains Chinese punctuation, never an input-mode switch.
		if key == core.Text && text == ";" {
			result = e.engine.Handle(core.Event{Key: core.Space})
			result.Handled = true
			result.Commit += "；"
		} else {
			result = e.engine.Handle(core.Event{Key: key, Text: text})
		}
	default:
		return e.response(core.Result{}, fmt.Sprintf("未知操作：%s", action))
	}
	return e.response(result, "")
}

func (e *Engine) page() int { return e.engine.Selected() / core.PageSize }
func (e *Engine) response(result core.Result, message string) Response {
	values := e.engine.Candidates()
	r := Response{Handled: result.Handled, Commit: result.Commit, Code: e.engine.Code(), Page: e.page(), Total: len(values), Error: message}
	for _, value := range values {
		r.Candidates = append(r.Candidates, value.Text)
	}
	for i := r.Page * core.PageSize; i < len(values) && len(r.Rows) < core.PageSize; i++ {
		r.Rows = append(r.Rows, Row{values[i].Text, values[i].Hint})
	}
	return r
}
