package core

import (
	"testing"
	"time"

	"taosu/internal/datetime"
)

func TestDateTimeCandidates(t *testing.T) {
	for _, mode := range []Mode{Wubi, Pinyin} {
		for _, prefix := range []string{"zd", "zt", "zdt"} {
			s := NewSession(nil, nil, nil)
			s.Engine.RestoreMode(ModeState{mode, mode})
			sessionText(s, prefix)
			v := s.View()
			if s.Phase() != DateTimeSelection || v.Composition != prefix || v.MarkedText != "\u200b" || v.DeletionAllowed || len(v.Rows) < 2 {
				t.Fatal(v)
			}
			s.Handle(Event{Key: Down})
			want := v.Rows[1].Text
			if result := s.Handle(Event{Key: Enter}); result.Commit != want || s.Phase() != Normal {
				t.Fatal(result, s.View())
			}
			sessionText(s, prefix)
			if result := s.Handle(Event{Key: Escape}); result.Commit != "" || s.Phase() != Normal {
				t.Fatal(result, s.View())
			}
			s.Close()
		}
	}
}

func TestDateTimeExtensionAndDraft(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "z=123")
	s.Handle(Event{Key: Escape})
	sessionText(s, "zd")
	s.dateTime = datetime.NewSelection(datetime.Date, time.Date(2024, 12, 31, 23, 59, 59, 0, time.Local))
	s.updateDateTime()
	sessionText(s, "t")
	if s.View().Rows[0].Text != "2024-12-31 23:59:59" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Backspace})
	if s.View().Composition != "zd" || s.View().Rows[0].Text != "2024-12-31" {
		t.Fatal(s.View())
	}
	if result := s.Handle(Event{Key: Space}); result.Commit != "2024-12-31" {
		t.Fatal(result)
	}
	sessionText(s, "z=")
	if s.View().Composition != "z= 123│" {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Escape})
	sessionText(s, "zt")
	s.Handle(Event{Key: Backspace})
	if s.Phase() != Normal || s.Engine.Code() != "z" {
		t.Fatal(s.View())
	}
}
