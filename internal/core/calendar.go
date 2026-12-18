package core

import (
	"time"

	"taosu/internal/calendar"
)

type calendarState struct {
	month time.Time
	text  string
}

func (s *Session) showCalendar() {
	s.resetCollection()
	s.Engine.Discard()
	s.phase = CalendarDisplay
	now := time.Now()
	s.calendar.month = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	s.calendar.text = calendar.Month(s.calendar.month)
}

func (s *Session) handleCalendar(event Event) Result {
	if event.Key == Left || event.Key == Right {
		delta := 1
		if event.Key == Left {
			delta = -1
		}
		s.calendar.month = s.calendar.month.AddDate(0, delta, 0)
		s.calendar.text = calendar.Month(s.calendar.month)
		return Result{Handled: true}
	}
	s.resetCollection()
	if event.Key == Enter || event.Key == Escape || event.Key == Backspace {
		return Result{Handled: true}
	}
	return s.Handle(event)
}
