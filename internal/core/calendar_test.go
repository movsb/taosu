package core

import (
	"strings"
	"taosu/internal/datetime"
	"testing"
	"time"
)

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
