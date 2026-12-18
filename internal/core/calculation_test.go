package core

import (
	"strings"
	"testing"

	"taosu/internal/calculator"
)

func TestCalculationCursorEditingAndResults(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "zc")
	if s.Phase() != Calculation || s.View().Composition != "zc │" || s.View().MarkedText != "\u200b" || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
	sessionText(s, "12+3")
	if s.View().Rows[0].Text != "15" || s.View().DeletionAllowed {
		t.Fatal(s.View())
	}
	for i := 0; i < 3; i++ {
		s.Handle(Event{Key: Left})
	}
	if s.View().Composition != "zc 1│2+3" {
		t.Fatal(s.View())
	}
	sessionText(s, "0")
	if s.View().Composition != "zc 10│2+3" || s.View().Rows[0].Text != "105" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Delete})
	if s.View().Composition != "zc 10│+3" || s.View().Rows[0].Text != "13" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Backspace})
	s.Handle(Event{Key: Right})
	if s.View().Notice != "" {
		t.Fatal("incomplete expression still shows an error at the end", s.View())
	}
	sessionText(s, "2")
	if s.View().Composition != "zc 1+2│3" || s.View().Rows[0].Text != "24" {
		t.Fatal(s.View())
	}
	// Up/down select a result; digits always edit the expression.
	s.Handle(Event{Key: Down})
	if !s.View().Rows[1].Selected {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Left})
	if !s.View().Rows[1].Selected {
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
			sessionText(s, "zc"+test.expression)
			v := s.View()
			if v.Notice != "" || len(v.Rows) == 0 || v.Rows[0].Text != test.first {
				t.Fatal(v)
			}
			if test.second != "" && (len(v.Rows) < 2 || v.Rows[1].Text != test.second) {
				t.Fatal(v)
			}
		})
	}
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "zc1+")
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
			sessionText(s, "zc123")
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
		sessionText(s, "zc123")
		var result Result
		if deactivate {
			result = s.Deactivate()
		} else {
			result = s.Commit()
		}
		if result.Commit != "" || s.Phase() != Normal || s.View().MarkedText != "" {
			t.Fatal(result, s.View())
		}
		sessionText(s, "zc")
		if s.View().Composition != "zc │" || len(s.View().Rows) != 0 {
			t.Fatal("draft or result leaked into a new calculation", s.View())
		}
		s.Close()
	}
	s := NewSession(nil, nil, nil)
	defer s.Close()
	s.Engine.RestoreMode(ModeState{English, Wubi})
	if sessionText(s, "zc").Handled || s.Phase() != Normal {
		t.Fatal("English mode entered calculator")
	}
	s.Engine.RestoreMode(ModeState{Wubi, Wubi})
	sessionText(s, "zc")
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
			sessionText(s, "zc"+expression)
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
		sessionText(s, "zc"+expression)
		if s.View().Notice == "" {
			t.Fatalf("real error hidden for %q", expression)
		}
		s.Close()
	}
}

func TestCalculationFunctionNameInput(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "zc1+2")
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
	sessionText(s, "zcsin*3")
	if s.View().Notice != "sin 后需要括号，例如 sin(3)" || len(s.View().Rows) != 0 {
		t.Fatal(s.View())
	}
}
