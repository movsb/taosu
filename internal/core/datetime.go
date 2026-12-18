package core

import (
	"time"

	"taosu/internal/datetime"
)

func (s *Session) showDateTime(kind datetime.Kind) {
	s.resetCollection()
	s.Engine.Discard()
	s.phase = DateTimeSelection
	s.dateTime = datetime.NewSelection(kind, time.Now())
	s.updateDateTime()
}

func (s *Session) updateDateTime() {
	s.selected, s.choices = 0, nil
	for _, value := range s.dateTime.Candidates() {
		s.choices = append(s.choices, Candidate{Text: value})
	}
}

func (s *Session) handleDateTime(event Event) Result {
	if event.Key == Text && event.Text == "t" && s.dateTime.Kind == datetime.Date {
		s.dateTime.Kind = datetime.DateTime
		s.updateDateTime()
		return Result{Handled: true}
	}
	switch event.Key {
	case Up, Down:
		s.navigate(event, len(s.choices))
		return Result{Handled: true}
	case Enter, Space:
		text := s.choices[s.selected].Text
		s.resetCollection()
		return Result{Handled: true, Commit: text}
	case Backspace:
		if s.dateTime.Kind == datetime.DateTime {
			s.dateTime.Kind = datetime.Date
			s.updateDateTime()
		} else {
			s.resetCollection()
			s.Engine.Handle(Event{Key: Text, Text: "z"})
		}
		return Result{Handled: true}
	case Escape:
		s.resetCollection()
		return Result{Handled: true}
	}
	s.resetCollection()
	return s.Handle(event)
}
