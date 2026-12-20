package core

import (
	"strings"
	"testing"
	"time"

	"taosu/core/datetime"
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

func TestCalendarKeepsCalculationDraft(t *testing.T) {
	for _, mode := range []Mode{Wubi, Pinyin} {
		s := NewSession(nil, nil, nil)
		s.Engine.RestoreMode(ModeState{mode, mode})
		sessionText(s, "z=12+3")
		s.Handle(Event{Key: Left})
		s.Handle(Event{Key: Escape})
		sessionText(s, "zc")
		v := s.View()
		if s.Phase() != CalendarDisplay || !strings.Contains(v.Composition, "一 二 三 四 五 六 日") || len(v.Rows) != 0 || v.MarkedText != "\u200b" {
			t.Fatal(v)
		}
		if result := s.Handle(Event{Key: Enter}); result.Commit != "" || !result.Handled {
			t.Fatal(result)
		}
		sessionText(s, "z=")
		if s.View().Composition != "z= 12+│3" {
			t.Fatal(s.View())
		}
		s.Close()
	}
}

func TestCalendarMonthNavigation(t *testing.T) {
	s := NewSession(nil, nil, nil)
	defer s.Close()
	sessionText(s, "zc")
	s.calendar = datetime.NewCalendar(time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local))
	for _, step := range []struct {
		key   Key
		title string
	}{
		{Left, "2023年12月"}, {Right, "2024年1月"}, {Right, "2024年2月"}, {Right, "2024年3月"}, {Left, "2024年2月"},
	} {
		if !s.WantsEvent(Event{Key: step.key}) {
			t.Fatal("navigation not captured")
		}
		result := s.Handle(Event{Key: step.key})
		if !result.Handled || result.Commit != "" || s.Phase() != CalendarDisplay || !strings.HasPrefix(s.View().Composition, step.title+"\n") {
			t.Fatal(step, result, s.View())
		}
	}
	if !strings.HasSuffix(s.View().Composition, "29") {
		t.Fatal(s.View())
	}
	s.Handle(Event{Key: Escape})
	sessionText(s, "zc")
	now := time.Now()
	if s.calendar.Month().Year() != now.Year() || s.calendar.Month().Month() != now.Month() {
		t.Fatal("did not reopen current month", s.View())
	}
}
