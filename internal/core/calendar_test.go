package core

import (
	"strings"
	"testing"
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
