package core

import (
	"strconv"
	"strings"
	"testing"

	"taosu/internal/calculator"
)

func TestCalculationCursorEditingAndResults(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=")
	if s.Phase() != Calculation || s.View().Composition != "z= │" || s.View().MarkedText != "\u200b" || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
	sessionText(s, "12+3")
	if s.View().Rows[0].Text != "15" || s.View().DeletionAllowed {
		t.Fatal(s.View())
	}
	for i := 0; i < 3; i++ {
		s.Handle(Event{Key: Left})
	}
	if s.View().Composition != "z= 1│2+3" {
		t.Fatal(s.View())
	}
	sessionText(s, "0")
	if s.View().Composition != "z= 10│2+3" || s.View().Rows[0].Text != "105" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Delete})
	if s.View().Composition != "z= 10│+3" || s.View().Rows[0].Text != "13" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Backspace})
	s.Handle(Event{Key: Right})
	if s.View().Notice != "" {
		t.Fatal("incomplete expression still shows an error at the end", s.View())
	}
	sessionText(s, "2")
	if s.View().Composition != "z= 1+2│3" || s.View().Rows[0].Text != "24" {
		t.Fatal(s.View())
	}
	// Tab cycles result formats; digits always edit the expression.
	s.Handle(Event{Key: Tab})
	if !s.View().Rows[0].Selected {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Left})
	if !s.View().Rows[0].Selected {
		t.Fatal("cursor movement changed result selection")
	}
	result := s.Handle(Event{Key: Enter})
	if result.Commit != "0x18" || s.Phase() != Normal || s.View().MarkedText != "" {
		t.Fatal(result, s.View())
	}
}

func TestCalculationLiveFunctionsAndPunctuation(t *testing.T) {
	for _, test := range []struct{ expression, first, second string }{
		{"pow(2, 3)", "8", "0x8"},
		{"0.1 + 0.2", "0.3", "3/10"},
		{"1/3", "0.3333333333333333", "1/3"},
		{"deg(pi/2)", "90", ""},
		{"e", "2.718281828459045", ""},
		{"0xff & (1 << 7)", "128", "0x80"},
	} {
		t.Run(test.expression, func(t *testing.T) {
			s := NewSession(nil, nil, nil)
			defer s.Close()
			sessionText(s, "z="+test.expression)
			v := s.View()
			if v.Notice != "" || len(v.Rows) == 0 || v.Rows[0].Text != test.first {
				t.Fatal(v)
			}
			if test.second != "" {
				s.Handle(Event{Key: Tab})
				v = s.View()
				if len(v.Rows) != 1 || v.Rows[0].Text != test.second {
					t.Fatal(v)
				}
			}
		})
	}
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=1+")
	if s.View().Notice != "" || len(s.View().Rows) != 0 || !s.Handle(Event{Key: Enter}).Beep {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Left})
	if s.View().Notice == "" {
		t.Fatal("cursor movement lost the parse error")
	}
	s.Handle(Event{Key: Right})
	sessionText(s, "2")
	if s.View().Notice != "" || s.View().Rows[0].Text != "3" {
		t.Fatal(s.View())
	}
	sessionText(s, "/0")
	if !strings.Contains(s.View().Notice, "零") || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Backspace})
	sessionText(s, "2")
	if s.View().Notice != "" || s.View().Rows[0].Text != "2" {
		t.Fatal(s.View())
	}
}

func TestCalculationModesCancellationAndBounds(t *testing.T) {
	for _, mode := range []Mode{Wubi, Pinyin} {
		for _, exit := range []Event{{Key: Escape}, {Key: LeftShift}, {Key: RightShift}, {Key: Text, Text: "c", Shortcut: true}, {Key: Text, Text: "A", CapsLock: true}} {
			s := NewSession(nil, nil, nil)
			s.Engine.RestoreMode(ModeState{mode, mode})
			sessionText(s, "z=123")
			if s.Phase() != Calculation || !s.WantsEvent(Event{Key: Left}) {
				t.Fatal(s.View())
			}
			result := s.Handle(exit)
			if s.Phase() != Normal || result.Commit != "" || s.View().MarkedText != "" {
				t.Fatal(result, s.View())
			}
			s.Close()
		}
	}
	for _, deactivate := range []bool{false, true} {
		s := NewSession(nil, nil, nil)
		sessionText(s, "z=123")
		var result Result
		if deactivate {
			result = s.Deactivate()
		} else {
			result = s.Commit()
		}
		if result.Commit != "" || s.Phase() != Normal || s.View().MarkedText != "" {
			t.Fatal(result, s.View())
		}
		sessionText(s, "z=")
		if s.View().Composition != "z= 123│" || len(s.View().Rows) != 1 {
			t.Fatal("draft was not restored", s.View())
		}
		s.Close()
	}
	s := NewSession(nil, nil, nil)
	defer s.Close()
	s.Engine.RestoreMode(ModeState{English, Wubi})
	if sessionText(s, "z=").Handled || s.Phase() != Normal {
		t.Fatal("English mode entered calculator")
	}
	s.Engine.RestoreMode(ModeState{Wubi, Wubi})
	sessionText(s, "z=")
	s.Handle(Event{Key: Left})
	s.Handle(Event{Key: Backspace})
	s.Handle(Event{Key: Delete})
	sessionText(s, strings.Repeat("1", calculator.MaxInput))
	if !s.Handle(Event{Key: Text, Text: "1"}).Beep || len(s.calculation.expression) != calculator.MaxInput {
		t.Fatal("missing expression length bound")
	}
	for i := 0; i < calculator.MaxInput+1; i++ {
		s.Handle(Event{Key: Right})
	}
	if s.calculation.cursor != calculator.MaxInput {
		t.Fatal(s.calculation.cursor)
	}
	for i := 0; i < calculator.MaxInput+1; i++ {
		s.Handle(Event{Key: Left})
	}
	if s.calculation.cursor != 0 {
		t.Fatal(s.calculation.cursor)
	}
	if !s.Handle(Event{Key: Text, Text: "你"}).Beep {
		t.Fatal("accepted non-ASCII input")
	}
}

func TestCalculationIncompleteInputAtEnd(t *testing.T) {
	for _, expression := range []string{"s", "si", "sin", "sin ", "sq", "sqrt", "pow", "cos", "deg", "rad", "1+sin", "1+", "sqrt(4", "pow(2,", "(1+2", "sqrt(", "pow(2,3 ", "1+ ", "0x", "1e"} {
		t.Run(expression, func(t *testing.T) {
			s := NewSession(nil, nil, nil)
			defer s.Close()
			sessionText(s, "z="+expression)
			if s.View().Notice != "" || len(s.View().Rows) != 0 {
				t.Fatal("unfinished input should not show an error or stale result", s.View())
			}
			s.Handle(Event{Key: Left})
			if s.View().Notice == "" {
				t.Fatal("missing error with cursor in the middle", s.View())
			}
			s.Handle(Event{Key: Right})
			if s.View().Notice != "" {
				t.Fatal("error did not hide on returning to the end", s.View())
			}
		})
	}
	for _, expression := range []string{"sinx", "sin+1", "(sin)", "1/0+sin", "1/0", "sqrt(-1)", "1 2", "1+)", "pow(1)", "unknown"} {
		s := NewSession(nil, nil, nil)
		sessionText(s, "z="+expression)
		if s.View().Notice == "" {
			t.Fatalf("real error hidden for %q", expression)
		}
		s.Close()
	}
}

func TestCalculationFunctionNameInput(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=1+2")
	if len(s.View().Rows) == 0 {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Backspace})
	for _, c := range "sin" {
		s.Handle(Event{Key: Text, Text: string(c)})
		if s.View().Notice != "" || len(s.View().Rows) != 0 {
			t.Fatal("function name input showed an error or stale result", s.View())
		}
	}
	sessionText(s, "(0)")
	if s.View().Notice != "" || len(s.View().Rows) == 0 || s.View().Rows[0].Text != "1" {
		t.Fatal(s.View())
	}
}

func TestCalculationFunctionCallHint(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=sin*3")
	if s.View().Notice != "sin 后需要括号，例如 sin(3)" || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
}

func TestCalculationControlBoundaries(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	home := Event{Key: Text, Text: "\x01", Shortcut: true}
	end := Event{Key: Text, Text: "\x05", Shortcut: true}
	if s.WantsEvent(home) || s.WantsEvent(end) {
		t.Fatal("normal mode must pass through Ctrl A/E")
	}
	sessionText(s, "z=12+3")
	s.Handle(Event{Key: Tab})
	if !s.WantsEvent(home) || !s.WantsEvent(end) {
		t.Fatal("calculator must handle Ctrl A/E")
	}
	if !s.Handle(home).Handled || s.View().Composition != "z= │12+3" || !s.View().Rows[0].Selected {
		t.Fatal(s.View())
	}
	s.Handle(home)
	sessionText(s, "4")
	if s.View().Rows[0].Text != "415" {
		t.Fatal(s.View())
	}
	s.Handle(end)
	s.Handle(end)
	if s.View().Composition != "z= 412+3│" {
		t.Fatal(s.View())
	}
	sessionText(s, "0")
	if s.View().Rows[0].Text != "442" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	sessionText(s, "z=")
	s.Handle(home)
	s.Handle(end)
	if s.Phase() != Calculation || s.View().Composition != "z= │" {
		t.Fatal(s.View())
	}
	sessionText(s, "sin")
	s.Handle(home)
	if s.View().Notice == "" {
		t.Fatal("incomplete hint must follow cursor")
	}
	s.Handle(end)
	if s.View().Notice != "" {
		t.Fatal(s.View())
	}
	commandA := Event{Key: Text, Text: "a", Shortcut: true}
	if s.WantsEvent(commandA) {
		t.Fatal("ordinary shortcut captured")
	}
	if s.Handle(commandA).Handled || s.Phase() != Normal {
		t.Fatal(s.View())
	}
}

func TestCalculationControlU(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	clearPrefix := Event{Key: Text, Text: "\x15", Shortcut: true}
	if s.WantsEvent(clearPrefix) {
		t.Fatal("normal mode captured Ctrl U")
	}
	sessionText(s, "z=12+3")
	if !s.WantsEvent(clearPrefix) {
		t.Fatal("calculator did not capture Ctrl U")
	}
	s.Handle(Event{Key: Left})
	s.Handle(Event{Key: Left})
	s.Handle(Event{Key: Tab})
	if !s.Handle(clearPrefix).Handled || s.Phase() != Calculation || s.View().Composition != "z= │+3" || s.View().Rows[0].Text != "3" || !s.View().Rows[0].Selected {
		t.Fatal(s.View())
	}
	s.Handle(clearPrefix)
	if s.View().Composition != "z= │+3" {
		t.Fatal("Ctrl U at start changed the draft", s.View())
	}
	sessionText(s, "4")
	if s.View().Rows[0].Text != "7" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Text, Text: "\x05", Shortcut: true})
	s.Handle(clearPrefix)
	if s.View().Composition != "z= │" || len(s.View().Rows) != 0 || s.View().Notice != "" || s.Phase() != Calculation {
		t.Fatal(s.View())
	}
	s.Handle(clearPrefix)
	sessionText(s, "1/0")
	if s.View().Notice == "" {
		t.Fatal(s.View())
	}
	s.Handle(clearPrefix)
	if s.View().Notice != "" || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
	sessionText(s, "2+2")
	if s.Handle(Event{Key: Enter}).Commit != "4" {
		t.Fatal(s.View())
	}
}

func TestCalculationControlForwardBackward(t *testing.T) {
	s := NewSession(nil, nil, nil)
	arrows := NewSession(nil, nil, nil)
	defer s.Close()
	defer arrows.Close()
	back := Event{Key: Text, Text: "\x02", Shortcut: true}
	forward := Event{Key: Text, Text: "\x06", Shortcut: true}
	if s.WantsEvent(back) || s.WantsEvent(forward) {
		t.Fatal("normal mode captured Ctrl B/F")
	}
	for _, session := range []*Session{s, arrows} {
		sessionText(session, "z=12+3")
		session.Handle(Event{Key: Tab})
	}
	if !s.WantsEvent(back) || !s.WantsEvent(forward) {
		t.Fatal("calculator did not capture Ctrl B/F")
	}
	for _, step := range []struct {
		control Event
		arrow   Key
	}{
		{back, Left}, {back, Left}, {back, Left}, {back, Left}, {back, Left},
		{forward, Right}, {forward, Right}, {forward, Right}, {forward, Right}, {forward, Right},
	} {
		if !s.Handle(step.control).Handled {
			t.Fatal("shortcut was not handled")
		}
		arrows.Handle(Event{Key: step.arrow})
		if s.View().Composition != arrows.View().Composition || s.Phase() != Calculation || s.View().Rows[0].Text != "0xf" || !s.View().Rows[0].Selected {
			t.Fatal(s.View(), arrows.View())
		}
	}
	s.Handle(back)
	sessionText(s, "4")
	if s.View().Composition != "z= 12+4│3" || s.View().Rows[0].Text != "55" {
		t.Fatal(s.View())
	}
}

func TestCalculationAnswerConfirmation(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=ans")
	if s.View().Notice != "还没有上一次确认的计算结果" || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	sessionText(s, "z=1/3")
	s.Handle(Event{Key: Enter})
	sessionText(s, "z=ans*3")
	if s.View().Rows[0].Text != "1" || s.View().Rows[0].Hint != "" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	sessionText(s, "z=ans")
	s.Handle(Event{Key: Tab})
	if len(s.View().Rows) != 1 || s.View().Rows[0].Text != "1/3" {
		t.Fatal("preview replaced answer", s.View())
	}
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	sessionText(s, "z=255")
	s.Handle(Event{Key: Tab})
	if s.Handle(Event{Key: Enter}).Commit != "0xff" {
		t.Fatal(s.View())
	}
	sessionText(s, "z=ans+1")
	if s.View().Rows[0].Text != "256" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Enter})
	for _, exit := range []string{"escape", "deactivate", "commit", "shortcut", "invalid"} {
		sessionText(s, "z=999")
		switch exit {
		case "escape":
			s.Handle(Event{Key: Escape})
			s.answers.SaveDraft("", 0)
		case "deactivate":
			s.Deactivate()
		case "commit":
			s.Commit()
		case "shortcut":
			s.Handle(Event{Key: Text, Text: "c", Shortcut: true})
		case "invalid":
			sessionText(s, "/0")
			if !s.Handle(Event{Key: Enter}).Beep {
				t.Fatal(s.View())
			}
			s.Handle(Event{Key: Escape})
			s.answers.SaveDraft("", 0)
		}
		s.answers.SaveDraft("", 0)
		sessionText(s, "z=ans")
		if s.View().Rows[0].Text != "256" {
			t.Fatal(exit, s.View())
		}
		s.Handle(Event{Key: Escape})
		s.answers.SaveDraft("", 0)
	}
}

func TestCalculationAnswerSharedRuntime(t *testing.T) {
	runtime := testRuntime(t)
	first, second := NewSession(runtime, nil, nil), NewSession(runtime, nil, nil)
	defer first.Close()
	defer second.Close()
	sessionText(first, "z=5")
	first.Handle(Event{Key: Enter})
	sessionText(second, "z=ans+2")
	if second.View().Rows[0].Text != "7" {
		t.Fatal(second.View())
	}
	// Committing uses the exact preview even if another context updates ans.
	sessionText(first, "z=10")
	first.Handle(Event{Key: Enter})
	if second.Handle(Event{Key: Enter}).Commit != "7" {
		t.Fatal(second.View())
	}
	sessionText(first, "z=ans")
	if first.View().Rows[0].Text != "7" {
		t.Fatal(first.View())
	}
	first.Close()
	third := NewSession(runtime, nil, nil)
	defer third.Close()
	sessionText(third, "z=")
	if third.View().Rows[0].Text != "7" {
		t.Fatal("new context lost answer", third.View())
	}
}

func TestCalculationHistoryList(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	for i := 1; i <= 12; i++ {
		sessionText(s, "z="+strconv.Itoa(i))
		s.Handle(Event{Key: Enter})
	}
	sessionText(s, "z=")
	if len(s.View().Rows) != 0 {
		t.Fatal("history opened without Down", s.View())
	}
	if !s.Handle(Event{Key: Down}).Handled || !s.calculation.history {
		t.Fatal(s.View())
	}
	v := s.View()
	if v.Total != 10 || v.Page != 0 || len(v.Rows) != 5 || v.Rows[0].Text != "12" || v.Rows[0].Hint != "" || !v.Rows[0].Selected || v.Composition != "z=" {
		t.Fatal(v)
	}
	s.Handle(Event{Key: Up})
	if s.selected != 0 {
		t.Fatal(s.View())
	}
	for i := 0; i < 5; i++ {
		s.Handle(Event{Key: Down})
	}
	if s.View().Page != 1 || len(s.View().Rows) != 5 || s.View().Rows[0].Text != "7" || !s.View().Rows[0].Selected || s.View().Composition != "z=" {
		t.Fatal(s.View())
	}
	for i := 0; i < 20; i++ {
		s.Handle(Event{Key: Down})
	}
	if s.selected != 9 || s.choices[s.selected].Text != "3" {
		t.Fatal(s.View())
	}
	result := s.Handle(Event{Key: Enter})
	if result.Commit != "" || s.calculation.history || s.View().Composition != "z= 3│" || s.View().Rows[0].Text != "3" {
		t.Fatal(result, s.View())
	}
	if s.answers.History()[0] != "12" {
		t.Fatal("recall changed history")
	}
	answer, err := s.answers.Evaluate("ans")
	if err != nil || answer.Decimal != "12" {
		t.Fatal("recall changed ans", answer, err)
	}
	s.Handle(Event{Key: Backspace})
	sessionText(s, "4")
	if s.Handle(Event{Key: Enter}).Commit != "4" || s.answers.History()[0] != "4" {
		t.Fatal(s.View())
	}
}

func TestCalculationHistoryCancellationAndTyping(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=")
	s.Handle(Event{Key: Down})
	if s.calculation.history || s.View().Notice != "暂无记录" {
		t.Fatal(s.View())
	}
	sessionText(s, "1/0")
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	sessionText(s, "z=123")
	s.Deactivate()
	s.answers.SaveDraft("", 0)
	if len(s.answers.History()) != 0 {
		t.Fatal(s.answers.History())
	}
	sessionText(s, "z=pow(2, 3)")
	s.Handle(Event{Key: Enter})
	sessionText(s, "z=")
	s.Handle(Event{Key: Down})
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	if s.Phase() != Calculation || s.calculation.history || s.View().Composition != "z= │" || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Down})
	sessionText(s, "9")
	if s.calculation.history || s.View().Composition != "z= 9│" || s.View().Rows[0].Text != "9" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	sessionText(s, "z=")
	s.Handle(Event{Key: Down})
	s.Handle(Event{Key: Enter})
	if s.View().Composition != "z= pow(2, 3)│" || s.View().Rows[0].Text != "8" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Escape})
	s.answers.SaveDraft("", 0)
	sessionText(s, "z=255")
	s.Handle(Event{Key: Tab})
	if s.calculation.history || !s.View().Rows[0].Selected {
		t.Fatal("result selection was replaced by history", s.View())
	}
	if s.Handle(Event{Key: Enter}).Commit != "0xff" || s.answers.History()[0] != "255" {
		t.Fatal(s.View())
	}
}

func TestCalculationHistorySharedAndAns(t *testing.T) {
	runtime := testRuntime(t)
	first, second := NewSession(runtime, nil, nil), NewSession(runtime, nil, nil)
	defer first.Close()
	defer second.Close()
	sessionText(first, "z=5")
	first.Handle(Event{Key: Enter})
	sessionText(first, "z=ans+2")
	first.Handle(Event{Key: Enter})
	sessionText(second, "z=")
	second.Handle(Event{Key: Down})
	if second.View().Rows[0].Text != "ans+2" {
		t.Fatal(second.View())
	}
	// New commits in another context do not reorder an already displayed list.
	sessionText(first, "z=10")
	first.Handle(Event{Key: Enter})
	if second.View().Rows[0].Text != "ans+2" {
		t.Fatal(second.View())
	}
	second.Handle(Event{Key: Enter})
	if second.View().Rows[0].Text != "12" {
		t.Fatal("history must evaluate with current ans", second.View())
	}
	if second.Handle(Event{Key: Enter}).Commit != "12" {
		t.Fatal(second.View())
	}
}

func TestCalculationDraftRestored(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=2")
	s.Handle(Event{Key: Enter})
	sessionText(s, "z=sin(")
	s.Handle(Event{Key: Left})
	s.Handle(Event{Key: Escape})
	sessionText(s, "z=")
	if s.View().Composition != "z= sin│(" {
		t.Fatal(s.View())
	}
	if history := s.answers.History(); len(history) != 1 || history[0] != "2" {
		t.Fatal(history)
	}
	s.Handle(Event{Key: Text, Text: "\x05", Shortcut: true})
	sessionText(s, "0)")
	if s.Handle(Event{Key: Enter}).Commit != "0" {
		t.Fatal(s.View())
	}
	sessionText(s, "z=")
	if s.View().Composition != "z= │" {
		t.Fatal("confirmed draft was restored", s.View())
	}
}

func TestCalculationFormatCycle(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=255")
	for _, want := range []string{"255", "0xff", "0xFF", "0o377", "0b11111111", "255"} {
		v := s.View()
		if len(v.Rows) != 1 || v.Total != 1 || v.Rows[0].Text != want {
			t.Fatal(want, v)
		}
		s.Handle(Event{Key: Tab})
	}
	sessionText(s, "+1")
	if s.View().Rows[0].Text != "256" {
		t.Fatal("editing did not reset decimal display", s.View())
	}
	if s.Handle(Event{Key: Enter}).Commit != "256" {
		t.Fatal(s.View())
	}
	sessionText(s, "z=sin(1)")
	s.Handle(Event{Key: Tab})
	if len(s.View().Rows) != 1 || !strings.Contains(s.View().Rows[0].Hint, "≈") {
		t.Fatal(s.View())
	}
}
