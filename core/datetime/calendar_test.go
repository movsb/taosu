package datetime

import (
	"strings"
	"testing"
	"time"
)

func TestMonthCalendar(t *testing.T) {
	for _, test := range []struct{ year, month, days, offset int }{
		{2024, 2, 29, 3}, {2026, 2, 28, 6}, {2026, 6, 30, 0}, {2026, 3, 31, 6},
	} {
		value := Month(time.Date(test.year, time.Month(test.month), 15, 0, 0, 0, 0, time.Local))
		lines := strings.Split(value, "\n")
		if lines[1] != "一 二 三 四 五 六 日" || !strings.HasPrefix(lines[2], strings.Repeat("   ", test.offset)+" 1") {
			t.Fatal(value)
		}
		dates := strings.Fields(strings.Join(lines[2:], " "))
		if len(dates) != test.days {
			t.Fatal(value)
		}
		for i, line := range lines[2:] {
			if len(line) > 20 || (i < len(lines)-3 && len(line) != 20) {
				t.Fatal(value)
			}
		}
	}
}
