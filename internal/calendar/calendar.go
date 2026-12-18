// Package calendar formats a month for display in a monospace candidate panel.
package calendar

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
