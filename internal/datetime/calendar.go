// Package datetime provides local date/time candidates and month calendars.
package datetime

import (
	"fmt"
	"strings"
	"time"
)

// Month uses the local month and Monday as the first weekday.
func Month(now time.Time) string {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	days := first.AddDate(0, 1, -1).Day()
	offset := (int(first.Weekday()) + 6) % 7
	var text strings.Builder
	fmt.Fprintf(&text, "%d年%d月\n一 二 三 四 五 六 日\n", now.Year(), now.Month())
	text.WriteString(strings.Repeat("   ", offset))
	for day := 1; day <= days; day++ {
		fmt.Fprintf(&text, "%2d", day)
		if day < days {
			if (offset+day)%7 == 0 {
				text.WriteByte('\n')
			} else {
				text.WriteByte(' ')
			}
		}
	}
	return text.String()
}

// Calendar keeps month navigation independent of input methods and dictionaries.
type Calendar struct{ month time.Time }

func NewCalendar(now time.Time) Calendar {
	return Calendar{month: time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())}
}

func (c *Calendar) MoveMonth(delta int) { c.month = c.month.AddDate(0, delta, 0) }
func (c Calendar) Text() string         { return Month(c.month) }
func (c Calendar) Month() time.Time     { return c.month }
