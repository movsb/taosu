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
	Composing  bool     `json:"composing"`
	Phrase     string   `json:"phrase"`
	PhraseCode string   `json:"phraseCode"`
	Saved      bool     `json:"saved"`
	Handled    bool     `json:"handled"`
	Commit     string   `json:"commit"`
	Code       string   `json:"code"`
	Rows       []Row    `json:"rows"`
	Page       int      `json:"page"`
	Total      int      `json:"total"`
	Error      string   `json:"error"`
	Candidates []string `json:"candidates"`
	Unicode    bool     `json:"unicode"`
	Query      string   `json:"query"`
	Pinyin     bool     `json:"pinyin"`
	Details    []string `json:"details"`
}

const candidateLimit = 30

type Engine struct {
	engine       *core.Engine
	keyboard     *core.Keyboard
	composing    bool
	phrase       string
	unicode      bool
	query        string
	pinyin       bool
	pinyinLookup func(string) []core.Candidate
	pinyinValues []core.Candidate
	pinyinPage   int
	confirm      func(string)
}

func NewDictionary(d *core.Dictionary) *Engine {
	e := New(d.Lookup)
	e.pinyinLookup = d.LookupHanziPinyin
	return e
}

func NewKeyboard(k *core.Keyboard) *Engine {
	e := New(k.Lookup)
	e.keyboard = k
	e.pinyinLookup = k.LookupHanziPinyin
	e.OnConfirm(k.Usage.Record)
	return e
}

func (e *Engine) OnConfirm(f func(string)) {
	e.confirm = f
	e.engine.OnConfirm(func(word string) {
		if !e.composing && f != nil {
			f(word)
		}
	})
}

func New(lookup core.Lookup) *Engine {
	if lookup == nil {
		return &Engine{engine: core.NewEngine(nil)}
	}
	return &Engine{engine: core.NewEngine(func(mode core.Mode, code string) []core.Candidate {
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
	if action == "discard" || action == "key" && key == core.Escape && (e.composing || e.unicode || e.pinyin) {
		e.engine.Discard()
		e.composing, e.phrase = false, ""
		e.unicode, e.query = false, ""
		e.pinyin, e.pinyinValues, e.pinyinPage = false, nil, 0
		return e.response(core.Result{Handled: true}, "")
	}
	if e.pinyin {
		return e.handlePinyin(action, key, text)
	}
	if !e.composing && !e.unicode && action == "key" && key == core.Text && text == "p" && e.engine.Code() == "z" {
		e.engine.Discard()
		e.pinyin, e.query = true, ""
		return e.response(core.Result{Handled: true}, "")
	}
	if action == "unicode" && !e.unicode {
		if e.composing {
			return e.response(core.Result{}, "造词中不能搜索字符")
		}
		return e.enterUnicode()
	}
	if e.unicode {
		return e.handleUnicode(action, key, text)
	}
	if !e.composing && action == "key" && key == core.Text && text == "m" && e.engine.Code() == "z" {
		e.engine.Discard()
		e.composing = true
		return e.response(core.Result{Handled: true}, "")
	}
	if e.composing {
		switch {
		case action == "save" || action == "key" && key == core.Enter:
			return e.save()
		case action == "emoji":
			return e.response(core.Result{}, "造词中不能输入表情符号")
		case action == "literal" || action == "key" && key == core.Text && (len(text) != 1 || text[0] < 'a' || text[0] > 'z'):
			return e.response(core.Result{}, "造词仅支持汉字")
		case action == "key" && key == core.Backspace && e.engine.Code() == "":
			if e.phrase == "" {
				e.engine.Discard()
				e.composing = false
				return e.response(core.Result{Handled: true}, "")
			}
			_, size := utf8.DecodeLastRuneInString(e.phrase)
			e.phrase = e.phrase[:len(e.phrase)-size]
			return e.response(core.Result{}, "")
		case (action == "commit" || action == "key" && key == core.Space) && len(e.engine.Candidates()) == 0:
			return e.response(core.Result{}, "")
		}
	}
	var result core.Result
	switch action {
	case "external":
		if e.composing || e.keyboard == nil || !e.keyboard.CanCollect(text, e.engine.Code()) {
			return e.response(core.Result{}, "候选已失效")
		}
		if err := e.keyboard.AddWubiPhrase(text); err != nil {
			return e.response(core.Result{}, err.Error())
		}
		e.engine.Discard()
		return e.response(core.Result{Handled: true, Commit: text}, "")
	case "view":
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
	case "emoji":
		if !utf8.ValidString(text) || text == "" {
			return e.response(core.Result{}, "无效字符")
		}
		// Like a literal punctuation key, commit a pending selection first.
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
	if e.composing && result.Commit != "" {
		if !core.IsHanzi(result.Commit) {
			return e.response(core.Result{}, "造词仅支持汉字")
		}
		e.phrase += result.Commit
		result.Commit = ""
	}
	return e.response(result, "")
}

func (e *Engine) enterUnicode() Response {
	result := core.Result{Handled: true}
	if e.engine.Code() != "" {
		if len(e.engine.Candidates()) > 0 {
			result = e.engine.Handle(core.Event{Key: core.Space})
		}
		e.engine.Discard()
		result.Handled = true
	}
	e.unicode, e.query = true, ""
	return e.response(result, "")
}

func (e *Engine) handleUnicode(action string, key core.Key, text string) Response {
	addText := func(value string) Response {
		if !utf8.ValidString(value) || utf8.RuneCountInString(value) != 1 || value[0] < 32 || value[0] > 126 || len(e.query) >= 128 {
			return e.response(core.Result{}, "查询仅支持 ASCII 字符")
		}
		e.query += value
		return e.response(core.Result{Handled: true}, "")
	}
	switch action {
	case "view":
	case "unicode-commit":
		if !utf8.ValidString(text) || text == "" {
			return e.response(core.Result{}, "无效字符")
		}
		e.unicode, e.query = false, ""
		return e.response(core.Result{Handled: true, Commit: text}, "")
	case "literal":
		return addText(text)
	case "key":
		switch key {
		case core.Text:
			return addText(text)
		case core.Space:
			if len(e.query) < 128 {
				e.query += " "
			}
		case core.Backspace:
			if e.query == "" {
				e.unicode = false
			} else {
				e.query = e.query[:len(e.query)-1]
			}
		case core.Escape:
			e.unicode, e.query = false, ""
		case core.Enter:
		default:
			return e.response(core.Result{Handled: true}, "")
		}
		return e.response(core.Result{Handled: true}, "")
	default:
		return e.response(core.Result{Handled: true}, "")
	}
	return e.response(core.Result{Handled: true}, "")
}

func (e *Engine) save() Response {
	if e.engine.Code() != "" {
		return e.response(core.Result{}, "请先选字")
	}
	if utf8.RuneCountInString(e.phrase) < 2 {
		return e.response(core.Result{}, "请至少输入两个汉字")
	}
	if e.keyboard == nil {
		return e.response(core.Result{}, "本地存储不可用")
	}
	if err := e.keyboard.AddWubiPhrase(e.phrase); err != nil {
		return e.response(core.Result{}, err.Error())
	}
	e.composing, e.phrase = false, ""
	return Response{Handled: true, Saved: true}
}

func (e *Engine) page() int { return e.engine.Selected() / core.PageSize }
func (e *Engine) response(result core.Result, message string) Response {
	values := e.engine.Candidates()
	r := Response{Handled: result.Handled, Commit: result.Commit, Code: e.engine.Code(), Page: e.page(), Total: len(values), Error: message, Unicode: e.unicode, Query: e.query}
	if e.pinyin {
		r.Pinyin, r.Code, r.Query = true, "", e.query
		r.Page, r.Total = e.pinyinPage, len(e.pinyinValues)
		for _, value := range e.pinyinValues {
			r.Candidates = append(r.Candidates, value.Text)
			r.Details = append(r.Details, value.Hint)
		}
		for i := r.Page * core.PageSize; i < len(e.pinyinValues) && len(r.Rows) < core.PageSize; i++ {
			value := e.pinyinValues[i]
			r.Rows = append(r.Rows, Row{value.Text, value.Hint})
		}
		return r
	}
	if e.unicode {
		r.Handled, r.Code, r.Page, r.Total = result.Handled, "", 0, 0
		r.Candidates, r.Rows = nil, nil
		return r
	}
	if e.composing {
		r.Handled, r.Composing, r.Phrase = true, true, e.phrase
		if e.keyboard != nil && r.Code == "" {
			r.PhraseCode = e.keyboard.PhraseCode(e.phrase)
		}
	}
	for _, value := range values {
		r.Candidates = append(r.Candidates, value.Text)
	}
	for i := r.Page * core.PageSize; i < len(values) && len(r.Rows) < core.PageSize; i++ {
		r.Rows = append(r.Rows, Row{values[i].Text, values[i].Hint})
	}
	return r
}

func (e *Engine) handlePinyin(action string, key core.Key, text string) Response {
	confirm := func(index int) Response {
		if index < 0 || index >= len(e.pinyinValues) {
			return e.response(core.Result{Handled: true}, "候选已失效")
		}
		word := e.pinyinValues[index].Text
		if e.confirm != nil {
			e.confirm(word)
		}
		e.pinyin, e.query, e.pinyinValues, e.pinyinPage = false, "", nil, 0
		return e.response(core.Result{Handled: true, Commit: word}, "")
	}
	refresh := func() {
		e.pinyinValues, e.pinyinPage = nil, 0
		if e.query != "" && e.pinyinLookup != nil {
			e.pinyinValues = e.pinyinLookup(e.query)
		}
	}
	switch action {
	case "select-candidate":
		index, err := strconv.Atoi(text)
		if err != nil {
			return e.response(core.Result{Handled: true}, "候选已失效")
		}
		return confirm(index)
	case "select":
		if key >= core.PageSize {
			return e.response(core.Result{Handled: true}, "候选已失效")
		}
		return confirm(e.pinyinPage*core.PageSize + int(key))
	case "previous":
		if e.pinyinPage > 0 {
			e.pinyinPage--
		}
	case "next":
		if (e.pinyinPage+1)*core.PageSize < len(e.pinyinValues) {
			e.pinyinPage++
		}
	case "commit":
		if len(e.pinyinValues) > 0 {
			return confirm(e.pinyinPage * core.PageSize)
		}
	case "key":
		switch key {
		case core.Text:
			if len(text) != 1 || text[0] < 'a' || text[0] > 'z' || len(e.query) >= 6 {
				return e.response(core.Result{Handled: true}, "请输入单字拼音，ü 使用 v")
			}
			e.query += text
			refresh()
		case core.Backspace:
			if e.query == "" {
				e.pinyin = false
			} else {
				e.query = e.query[:len(e.query)-1]
				refresh()
			}
		case core.Space, core.Enter:
			if len(e.pinyinValues) > 0 {
				return confirm(e.pinyinPage * core.PageSize)
			}
		}
	case "view":
	default:
		return e.response(core.Result{Handled: true}, "请输入单字拼音，ü 使用 v")
	}
	return e.response(core.Result{Handled: true}, "")
}
