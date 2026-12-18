package core

import (
	"time"

	"taosu/internal/calendar"
)

func (s *Session) showCalendar() {
	s.resetCollection()
	s.Engine.Discard()
	s.phase = CalendarDisplay
	s.calendar = calendar.Month(time.Now())
}

func (s *Session) handleCalendar(event Event) Result {
	s.resetCollection()
	if event.Key == Enter || event.Key == Escape || event.Key == Backspace {
		return Result{Handled: true}
	}
	return s.Handle(event)
}
