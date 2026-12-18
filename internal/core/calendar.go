package core

import (
	"time"

	"taosu/internal/datetime"
)

func (s *Session) showCalendar() {
	s.resetCollection()
	s.Engine.Discard()
	s.phase = CalendarDisplay
	s.calendar = datetime.NewCalendar(time.Now())
}

func (s *Session) handleCalendar(event Event) Result {
	if event.Key == Left || event.Key == Right {
		delta := 1
		if event.Key == Left {
			delta = -1
		}
		s.calendar.MoveMonth(delta)
		return Result{Handled: true}
	}
	s.resetCollection()
	if event.Key == Enter || event.Key == Escape || event.Key == Backspace {
		return Result{Handled: true}
	}
	return s.Handle(event)
}
