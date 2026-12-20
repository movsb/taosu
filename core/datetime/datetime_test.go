package datetime

import (
	"reflect"
	"testing"
	"time"
)

func TestSelectionLocalSnapshot(t *testing.T) {
	now := time.Date(2024, 2, 29, 23, 59, 58, 0, time.FixedZone("test", 8*3600))
	for _, test := range []struct {
		kind   Kind
		prefix string
		want   []string
	}{
		{Date, "zd", []string{"2024-02-29", "2024年2月29日", "2024/02/29"}},
		{Time, "zt", []string{"23:59:58", "23:59"}},
		{DateTime, "zdt", []string{"2024-02-29 23:59:58", "2024年2月29日 23:59:58", "2024/02/29 23:59:58"}},
	} {
		s := NewSelection(test.kind, now)
		if s.Prefix() != test.prefix || !reflect.DeepEqual(s.Candidates(), test.want) {
			t.Fatal(s, s.Candidates())
		}
	}
	s := NewSelection(Date, now)
	s.Kind = DateTime
	if s.Candidates()[0] != "2024-02-29 23:59:58" {
		t.Fatal(s.Candidates())
	}
	c := NewCalendar(time.Date(2024, 1, 31, 23, 0, 0, 0, time.Local))
	c.MoveMonth(1)
	if c.Month().Month() != time.February || c.Month().Day() != 1 {
		t.Fatal(c.Month())
	}
	c.MoveMonth(-2)
	if c.Month().Year() != 2023 || c.Month().Month() != time.December {
		t.Fatal(c.Month())
	}
}
