package core

import (
	"strings"

	"taosu/internal/calculator"
)

type calculationState struct {
	expression string
	cursor     int // Byte offset; calculator input is printable ASCII.
	error      string
	incomplete bool
	result     calculator.Result
}

// Calculator editing shortcuts use their ASCII control characters in text events.
func calculationControlKey(event Event) bool {
	if event.Key != Text || !event.Shortcut || event.CapsLock {
		return false
	}
	switch event.Text {
	case "\x01", "\x02", "\x05", "\x06", "\x15":
		return true
	}
	return false
}

func (s *Session) handleCalculation(event Event) Result {
	state := &s.calculation
	if calculationControlKey(event) {
		switch event.Text {
		case "\x02":
			return s.handleCalculation(Event{Key: Left})
		case "\x06":
			return s.handleCalculation(Event{Key: Right})
		case "\x01":
			state.cursor = 0
		case "\x05":
			state.cursor = len(state.expression)
		case "\x15":
			if state.cursor > 0 {
				state.expression = state.expression[state.cursor:]
				state.cursor = 0
				s.updateCalculation()
			}
		}
		return Result{Handled: true}
	}
	switch event.Key {
	case Escape:
		s.resetCollection()
		return Result{Handled: true}
	case Enter:
		if len(s.choices) == 0 {
			return Result{Handled: true, Beep: true}
		}
		text := s.choices[s.selected].Text
		s.answers.Store(state.result)
		s.resetCollection()
		return Result{Handled: true, Commit: text}
	case Left:
		if state.cursor > 0 {
			state.cursor--
		}
		return Result{Handled: true}
	case Right:
		if state.cursor < len(state.expression) {
			state.cursor++
		}
		return Result{Handled: true}
	case Up, Down:
		s.navigate(event, len(s.choices))
		return Result{Handled: true}
	case Backspace:
		if state.cursor == 0 {
			return Result{Handled: true}
		}
		state.expression = state.expression[:state.cursor-1] + state.expression[state.cursor:]
		state.cursor--
	case Delete:
		if state.cursor == len(state.expression) {
			return Result{Handled: true}
		}
		state.expression = state.expression[:state.cursor] + state.expression[state.cursor+1:]
	case Text, Space:
		text := event.Text
		if event.Key == Space {
			text = " "
		}
		if len(text) != 1 || text[0] < 32 || text[0] > 126 || len(state.expression) >= calculator.MaxInput {
			return Result{Handled: true, Beep: true}
		}
		state.expression = state.expression[:state.cursor] + text + state.expression[state.cursor:]
		state.cursor++
	default:
		return Result{Handled: true, Beep: true}
	}
	s.updateCalculation()
	return Result{Handled: true}
}

func (s *Session) updateCalculation() {
	s.selected, s.choices, s.calculation.error = 0, nil, ""
	s.calculation.incomplete = false
	s.calculation.result = calculator.Result{}
	if strings.TrimSpace(s.calculation.expression) == "" {
		return
	}
	result, err := s.answers.Evaluate(s.calculation.expression)
	if err != nil {
		s.calculation.error = err.Error()
		s.calculation.incomplete = calculator.IsIncomplete(err)
		return
	}
	s.calculation.result = result
	hint := "十进制"
	if result.Approximate {
		hint = "≈ 近似值"
	}
	s.choices = append(s.choices, Candidate{Text: result.Decimal, Hint: hint})
	if result.Hex != "" {
		s.choices = append(s.choices, Candidate{Text: result.Hex, Hint: "十六进制"}, Candidate{Text: result.Binary, Hint: "二进制"})
	}
	if strings.Contains(result.Fraction, "/") {
		s.choices = append(s.choices, Candidate{Text: result.Fraction, Hint: "精确分数"})
	}
}
