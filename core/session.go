package core

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"taosu/core/calculator"
	"taosu/core/datetime"
)

type Phase uint8

const (
	Normal Phase = iota
	EditingPhrase
	ChoosingReading
	UnicodeSearch
	ExternalWords
	ExternalReading
	Calculation
	CalendarDisplay
	DateTimeSelection
)

type SessionView struct {
	Mode                                 Mode
	Composition, MarkedText, Phrase      string
	Rows                                 []ViewRow
	Page, Total                          int
	Notice                               string
	Busy, EditingPhrase, DeletionAllowed bool
}
type ViewRow struct {
	Text, Hint string
	Selected   bool
}
type ExternalResult struct {
	Words    []string            `json:"words"`
	Readings map[string][]string `json:"readings"`
}
type Queries interface {
	Unicode(context.Context, string) ([]Candidate, error)
	External(context.Context, Mode, string) (ExternalResult, error)
}
type queryReply struct {
	generation uint64
	candidates []Candidate
	external   ExternalResult
	err        error
}
type readingOptions struct {
	syllables [][]string
	count     int
}

func makeReadings(word string, lookup func(rune) []string) (readingOptions, error) {
	var options readingOptions
	if !IsHanzi(word) {
		return options, fmt.Errorf("请输入汉字词语")
	}
	options.count = 1
	for _, c := range word {
		var values []string
		for _, value := range lookup(c) {
			if value != "" && strings.Trim(value, "abcdefghijklmnopqrstuvwxyz") == "" && !contains(values, value) {
				values = append(values, value)
			}
		}
		if len(values) == 0 {
			return readingOptions{}, fmt.Errorf("找不到「%s」的拼音", string(c))
		}
		if options.count > math.MaxInt/len(values) {
			return readingOptions{}, fmt.Errorf("拼音组合过多，请缩短词语")
		}
		options.count *= len(values)
		options.syllables = append(options.syllables, values)
	}
	return options, nil
}
func (r readingOptions) at(index int) string {
	if index < 0 || index >= r.count {
		return ""
	}
	values := make([]string, len(r.syllables))
	for i := len(r.syllables) - 1; i >= 0; i-- {
		values[i] = r.syllables[i][index%len(r.syllables[i])]
		index /= len(r.syllables[i])
	}
	return strings.Join(values, " ")
}

// Session is confined to the owning connection goroutine. Async work publishes to
// replies; it never mutates input state. Close cancels work and releases the session.
type Session struct {
	Engine                       *Engine
	runtime                      *Runtime
	queries                      Queries
	phase                        Phase
	phrase, notice, unicodeQuery string
	calendar                     datetime.Calendar
	dateTime                     datetime.Selection
	calculation                  calculationState
	answers                      *calculator.Memory
	selected                     int
	readings                     readingOptions
	choices                      []Candidate
	extraReadings                map[string][]string
	pending                      bool
	generation                   uint64
	cancel                       context.CancelFunc
	replies                      chan queryReply
	snapshotRevision             uint64
}

func NewSession(runtime *Runtime, lookup Lookup, queries Queries) *Session {
	s := &Session{runtime: runtime, queries: queries, replies: make(chan queryReply, 1), answers: &calculator.Memory{}}
	if runtime != nil {
		s.answers = &runtime.Calculations
		lookup = runtime.Lookup
		s.snapshotRevision = runtime.Snapshot().revision
	}
	s.Engine = NewEngine(lookup)
	s.Engine.OnConfirm(func(word string) {
		if runtime != nil && s.phase == Normal {
			runtime.Usage.Record(word)
		}
	})
	return s
}
func (s *Session) Phase() Phase { return s.phase }
func (s *Session) resetCollection() {
	if s.notice == "正在查询扩展词库…" {
		s.notice = ""
	}
	if s.phase == Calculation {
		s.answers.SaveDraft(s.calculation.expression, s.calculation.cursor)
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.generation++
	s.pending = false
	s.calculation = calculationState{}
	s.calendar = datetime.Calendar{}
	s.dateTime = datetime.Selection{}
	s.phase, s.phrase, s.unicodeQuery = Normal, "", ""
	s.choices, s.extraReadings, s.readings, s.selected = nil, nil, readingOptions{}, 0
}
func (s *Session) Close() { s.resetCollection(); s.Engine.Discard() }
func (s *Session) Poll() bool {
	changed := false
	if s.runtime != nil && s.snapshotRevision != s.runtime.Snapshot().revision {
		s.snapshotRevision = s.runtime.Snapshot().revision
		s.Engine.Refresh()
		if s.notice == "正在重新加载词库" {
			s.notice = "词库已更新"
		}
		changed = true
	}
	for {
		select {
		case reply := <-s.replies:
			if reply.generation != s.generation {
				continue
			}
			s.pending, changed = false, true
			if s.notice == "正在查询扩展词库…" {
				s.notice = ""
			}
			if reply.err != nil {
				s.notice = reply.err.Error()
				if s.phase == ExternalWords {
					s.phase = Normal
				}
				continue
			}
			if s.phase == UnicodeSearch {
				s.choices = reply.candidates
			} else if s.phase == ExternalWords {
				s.choices = nil
				for _, word := range reply.external.Words {
					if !utf8.ValidString(word) || word == "" {
						continue
					}
					if s.runtime != nil {
						snapshot := s.runtime.Snapshot()
						if snapshot.Dictionary.Contains(word) || snapshot.User.Manual[word] != "" || snapshot.User.Excluded(word, "") {
							continue
						}
					}
					s.choices = append(s.choices, Candidate{Text: word})
				}
				s.extraReadings = reply.external.Readings
				if len(s.choices) == 0 {
					s.phase, s.notice = Normal, "没有可新增的匹配词条"
				}
			}
		default:
			return changed
		}
	}
}
func (s *Session) View() SessionView {
	e := s.Engine
	v := SessionView{Mode: e.Mode(), Composition: e.Code(), MarkedText: e.Code(), Phrase: s.phrase, Notice: s.notice, Busy: s.pending, EditingPhrase: s.phase == EditingPhrase || s.phase == ChoosingReading, DeletionAllowed: s.phase == Normal && len(e.Candidates()) > 0}
	if e.TemporaryPinyin() {
		v.MarkedText = ";" + v.MarkedText
	}
	if v.EditingPhrase {
		v.MarkedText = "\u200b"
	}
	if s.runtime != nil {
		v.Busy = v.Busy || s.runtime.Busy()
		if err := s.runtime.Error(); err != "" {
			v.Notice = err
		}
	}
	selected, total := e.Selected(), len(e.Candidates())
	switch s.phase {
	case ChoosingReading, ExternalReading:
		selected, total = s.selected, s.readings.count
	case UnicodeSearch, ExternalWords, Calculation, DateTimeSelection:
		selected, total = s.selected, len(s.choices)
	}
	if s.phase == UnicodeSearch {
		v.Composition, v.MarkedText = "u?"+s.unicodeQuery, "u?"+s.unicodeQuery
	}
	if s.phase == Calculation {
		v.Composition = "z= " + s.calculation.expression[:s.calculation.cursor] + "│" + s.calculation.expression[s.calculation.cursor:]
		v.MarkedText = "\u200b"
		v.Notice = s.calculation.error
		if s.calculation.incomplete && s.calculation.cursor == len(s.calculation.expression) {
			v.Notice = ""
		}
		if s.calculation.history {
			v.Composition = "z="
			v.Notice = ""
		}
	}
	if s.phase == CalendarDisplay {
		v.Composition, v.MarkedText, v.Notice = s.calendar.Text(), "\u200b", ""
	}
	if s.phase == DateTimeSelection {
		v.Composition, v.MarkedText = s.dateTime.Prefix(), "\u200b"
	}
	v.Page, v.Total = selected/PageSize, total
	for i := v.Page * PageSize; i < total && i < (v.Page+1)*PageSize; i++ {
		var text, hint string
		switch s.phase {
		case ChoosingReading, ExternalReading:
			text = s.readings.at(i)
		case UnicodeSearch, ExternalWords, Calculation, DateTimeSelection:
			text, hint = s.choices[i].Text, s.choices[i].Hint
		default:
			text, hint = e.Candidates()[i].Text, e.Candidates()[i].Hint
		}
		v.Rows = append(v.Rows, ViewRow{text, hint, i == selected})
	}
	return v
}
func (s *Session) Commit() Result {
	var r Result
	switch s.phase {
	case Normal:
		if !s.Engine.special() {
			r.Commit = s.Engine.accept()
		}
	case ExternalWords, ExternalReading:
		r = s.Engine.Handle(Event{Key: Enter})
	}
	s.resetCollection()
	s.Engine.clear()
	s.notice = ""
	return r
}
func (s *Session) Deactivate() Result {
	r := s.Commit()
	s.Engine.Discard()
	return r
}

func (s *Session) startQuery(unicode bool) {
	if s.cancel != nil {
		s.cancel()
	}
	s.generation++
	generation, mode, code, query := s.generation, s.Engine.Mode(), s.Engine.Code(), s.unicodeQuery
	if s.queries == nil {
		s.pending, s.notice = false, "未配置扩展查询程序"
		return
	}
	if unicode && strings.TrimSpace(query) == "" {
		s.pending = false
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.pending = cancel, true
	if !unicode {
		s.notice = "正在查询扩展词库…"
	}
	started := time.Now()
	go func() {
		defer cancel()
		reply := queryReply{generation: generation}
		if unicode {
			reply.candidates, reply.err = s.queries.Unicode(ctx, strings.TrimSpace(query))
		} else {
			reply.external, reply.err = s.queries.External(ctx, mode, code)
			// Keep the query notice readable without delaying cancellation or
			// adding any extra delay to queries already taking at least 500 ms.
			if remaining := 500*time.Millisecond - time.Since(started); remaining > 0 {
				timer := time.NewTimer(remaining)
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-ctx.Done():
					return
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		select {
		case s.replies <- reply:
		case <-ctx.Done():
		}
	}()
}
func (s *Session) Handle(event Event) Result {
	if !s.pending || s.notice != "正在查询扩展词库…" {
		s.notice = ""
	}
	s.Poll()
	e := s.Engine
	if s.phase == Calculation && calculationControlKey(event) {
		return s.handleCalculation(event)
	}
	if s.phase != Normal && (event.Shortcut || event.CapsLock || event.Key == LeftShift) {
		var prefix string
		if s.phase == ExternalWords || s.phase == ExternalReading {
			prefix = e.Handle(Event{Key: Enter}).Commit
		}
		s.resetCollection()
		e.Discard()
		r := e.Handle(event)
		r.Commit = prefix + r.Commit
		s.notice = r.Hint
		return r
	}
	if event.Key == RightShift && s.phase != Normal {
		if s.phase == ChoosingReading || s.phase == EditingPhrase {
			s.phase, s.readings, s.selected = EditingPhrase, readingOptions{}, 0
			e.Discard()
			return e.Handle(event)
		}
		s.resetCollection()
		e.Discard()
		r := e.Handle(event)
		s.notice = r.Hint
		return r
	}
	switch s.phase {
	case ChoosingReading, ExternalReading:
		return s.handleReading(event)
	case EditingPhrase:
		return s.handleEditing(event)
	case UnicodeSearch, ExternalWords:
		return s.handleQuery(event)
	case DateTimeSelection:
		return s.handleDateTime(event)
	case CalendarDisplay:
		return s.handleCalendar(event)
	case Calculation:
		return s.handleCalculation(event)
	}
	if !event.Shortcut && !event.CapsLock && event.Key == Text {
		if e.Mode() != English && e.Code() == "z" && (event.Text == "d" || event.Text == "t") {
			kind := datetime.Date
			if event.Text == "t" {
				kind = datetime.Time
			}
			s.showDateTime(kind)
			return Result{Handled: true}
		}
		if e.Mode() != English && e.Code() == "z" && event.Text == "c" {
			s.showCalendar()
			return Result{Handled: true}
		}
		if e.Mode() != English && e.Code() == "z" && event.Text == "=" {
			s.resetCollection()
			e.Discard()
			s.phase = Calculation
			s.calculation.expression, s.calculation.cursor = s.answers.Draft()
			s.updateCalculation()
			return Result{Handled: true}
		}
		if event.Text == "?" && (e.Code() == "u" || e.Code() == "U") {
			e.Discard()
			s.phase = UnicodeSearch
			return Result{Handled: true}
		}
		code := e.Code()
		valid := code != "" && (e.Mode() == Pinyin || len(code) <= 4)
		allowed := "abcdefghijklmnopqrstuvwxyz"
		if e.Mode() == Pinyin {
			allowed += "'"
		}
		if event.Text == "*" && valid && strings.Trim(code, allowed) == "" && strings.Trim(code, "'") != "" {
			s.phase, s.selected, s.choices = ExternalWords, 0, nil
			s.startQuery(false)
			return Result{Handled: true}
		}
	}
	r := e.Handle(event)
	s.notice = r.Hint
	if e.Mode() == Wubi && e.Code() == "zm" {
		e.Discard()
		s.phase, s.phrase = EditingPhrase, ""
	}
	return r
}
func (s *Session) handleEditing(event Event) Result {
	e := s.Engine
	if event.Key == Escape {
		s.resetCollection()
		e.Discard()
		return Result{Handled: true}
	}
	if event.Key == Backspace && e.Code() == "" {
		if s.phrase != "" {
			_, size := utf8.DecodeLastRuneInString(s.phrase)
			s.phrase = s.phrase[:len(s.phrase)-size]
		}
		return Result{Handled: true}
	}
	if event.Key == Enter {
		if e.Code() != "" {
			if len(e.Candidates()) == 0 {
				return Result{Handled: true, Beep: true}
			}
			s.phrase += e.Handle(Event{Key: Space}).Commit
			return Result{Handled: true}
		}
		if s.runtime == nil {
			s.notice = "未配置用户词库"
			return Result{Handled: true, Beep: true}
		}
		snapshot := s.runtime.Snapshot()
		if snapshot.Dictionary.Contains(s.phrase) || snapshot.User.Manual[s.phrase] != "" {
			s.notice = "词条已存在"
			return Result{Handled: true, Beep: true}
		}
		options, err := makeReadings(s.phrase, snapshot.Dictionary.Readings)
		if err != nil {
			s.notice = err.Error()
			return Result{Handled: true, Beep: true}
		}
		s.readings, s.phase, s.selected = options, ChoosingReading, 0
		return Result{Handled: true}
	}
	letter := event.Key == Text && len(event.Text) == 1 && event.Text[0] >= 'a' && event.Text[0] <= 'z'
	navigation := event.Key == Up || event.Key == Down || (event.Key == Text && (event.Text == "," || event.Text == "."))
	selection := event.Key == Space || (event.Key == Text && len(event.Text) == 1 && event.Text[0] >= '1' && event.Text[0] <= '5')
	if !(letter || navigation || selection || event.Key == Backspace || (e.Mode() == Pinyin && event.Text == "'")) {
		return Result{Handled: true}
	}
	if (navigation || selection) && len(e.Candidates()) == 0 {
		return Result{Handled: true}
	}
	r := e.Handle(event)
	if r.Commit != "" {
		if IsHanzi(r.Commit) {
			s.phrase += r.Commit
		} else {
			s.notice, r.Beep = "请输入汉字词语", true
		}
	}
	return Result{Handled: true, Beep: r.Beep}
}
func (s *Session) navigate(event Event, count int) bool {
	switch {
	case event.Key == Up:
		if s.selected > 0 {
			s.selected--
		}
		return true
	case event.Key == Down:
		if s.selected+1 < count {
			s.selected++
		}
		return true
	case event.Key == Text && (event.Text == "," || event.Text == "."):
		start := s.selected / PageSize * PageSize
		if event.Text == "," && start >= PageSize {
			s.selected = start - PageSize
		}
		if event.Text == "." && start+PageSize < count {
			s.selected = start + PageSize
		}
		return true
	}
	return false
}
func (s *Session) selection(event Event, count int) (bool, bool) {
	if event.Key == Space {
		return true, s.selected < count
	}
	if event.Key == Text && len(event.Text) == 1 && event.Text[0] >= '1' && event.Text[0] <= '5' {
		index := s.selected/PageSize*PageSize + int(event.Text[0]-'1')
		if index < count {
			s.selected = index
			return true, true
		}
		return true, false
	}
	return false, false
}
func (s *Session) handleReading(event Event) Result {
	if event.Key == Escape || event.Key == Backspace {
		if s.phase == ExternalReading {
			s.resetCollection()
		} else {
			s.phase, s.readings, s.selected = EditingPhrase, readingOptions{}, 0
		}
		return Result{Handled: true}
	}
	if s.navigate(event, s.readings.count) {
		return Result{Handled: true}
	}
	if selectKey, valid := s.selection(event, s.readings.count); selectKey {
		if !valid {
			return Result{Handled: true}
		}
		if s.runtime == nil {
			s.notice = "未配置用户词库"
			return Result{Handled: true, Beep: true}
		}
		if err := s.runtime.AddPhrase(s.phrase, s.readings.at(s.selected)); err != nil {
			s.notice = err.Error()
			return Result{Handled: true, Beep: true}
		}
		word, external := s.phrase, s.phase == ExternalReading
		s.resetCollection()
		s.Engine.Discard()
		s.notice = "已添加"
		if external {
			s.runtime.Usage.Record(word)
			return Result{Handled: true, Commit: word}
		}
		return Result{Handled: true}
	}
	if s.phase == ExternalReading {
		s.resetCollection()
		return s.Handle(event)
	}
	return Result{Handled: true}
}
func (s *Session) handleQuery(event Event) Result {
	unicode := s.phase == UnicodeSearch
	if event.Key == Escape || (!unicode && event.Key == Backspace) {
		s.resetCollection()
		return Result{Handled: true}
	}
	if s.navigate(event, len(s.choices)) {
		return Result{Handled: true}
	}
	if unicode && event.Key == Enter {
		if len(s.choices) == 0 {
			return Result{Handled: true, Beep: true}
		}
		text := s.choices[s.selected].Text
		s.resetCollection()
		return Result{Handled: true, Commit: text}
	}
	if !unicode {
		if selectKey, valid := s.selection(event, len(s.choices)); selectKey {
			if !valid || s.pending {
				return Result{Handled: true, Beep: true}
			}
			word := s.choices[s.selected].Text
			options, err := makeReadings(word, func(c rune) []string {
				var base []string
				if s.runtime != nil {
					base = s.runtime.Snapshot().Dictionary.Readings(c)
				}
				return append(base, s.extraReadings[string(c)]...)
			})
			if err != nil {
				s.notice = err.Error()
				return Result{Handled: true, Beep: true}
			}
			s.phrase, s.readings, s.phase, s.selected = word, options, ExternalReading, 0
			return Result{Handled: true}
		}
		s.resetCollection()
		return s.Handle(event)
	}
	if event.Key == Backspace {
		if s.unicodeQuery == "" {
			s.resetCollection()
			s.Engine.Handle(Event{Key: Text, Text: "u"})
			return Result{Handled: true}
		}
		s.unicodeQuery = s.unicodeQuery[:len(s.unicodeQuery)-1]
	} else if event.Key == Space && len(s.unicodeQuery) < 128 {
		s.unicodeQuery += " "
	} else if event.Key == Text && len(event.Text) == 1 && event.Text[0] >= 32 && event.Text[0] <= 126 && len(s.unicodeQuery) < 128 {
		s.unicodeQuery += event.Text
	} else {
		return Result{Handled: true, Beep: true}
	}
	s.selected, s.choices = 0, nil
	s.startQuery(true)
	return Result{Handled: true}
}

func (s *Session) Reload() error {
	if s.runtime == nil {
		return fmt.Errorf("未配置用户词库")
	}
	s.runtime.RequestReload()
	s.notice = "正在重新加载词库"
	return nil
}
func (s *Session) Exclude(word, code string) error {
	if s.runtime == nil {
		return fmt.Errorf("未配置用户词库")
	}
	if err := s.runtime.Exclude(word, code); err != nil {
		return err
	}
	s.Engine.Refresh()
	s.notice = "已删除"
	return nil
}

// WantsEvent answers TSF's non-mutating key probe using the same session state.
func (s *Session) WantsEvent(event Event) bool {
	if s.phase == Calculation && calculationControlKey(event) {
		return true
	}
	if event.Shortcut || event.CapsLock {
		return false
	}
	if s.phase != Normal {
		return true
	}
	if s.Engine.Mode() == English {
		return false
	}
	composing := s.Engine.Code() != "" || s.Engine.TemporaryPinyin()
	if event.Key == Text {
		return composing || asciiLetter(event.Text) || strings.ContainsAny(event.Text, ",.?!:;\\()[]<>^_$~`\"'")
	}
	return composing && event.Key != Other
}
