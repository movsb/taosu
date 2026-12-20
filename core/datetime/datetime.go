package datetime

import "time"

type Kind uint8

const (
	Date Kind = iota
	Time
	DateTime
)

// Selection formats a fixed local time snapshot, including when zd extends to zdt.
type Selection struct {
	Kind Kind
	at   time.Time
}

func NewSelection(kind Kind, now time.Time) Selection { return Selection{Kind: kind, at: now} }

func (s Selection) Prefix() string {
	switch s.Kind {
	case Time:
		return "zt"
	case DateTime:
		return "zdt"
	default:
		return "zd"
	}
}

func (s Selection) Candidates() []string {
	var layouts []string
	switch s.Kind {
	case Time:
		layouts = []string{"15:04:05", "15:04"}
	case DateTime:
		layouts = []string{"2006-01-02 15:04:05", "2006年1月2日 15:04:05", "2006/01/02 15:04:05"}
	default:
		layouts = []string{"2006-01-02", "2006年1月2日", "2006/01/02"}
	}
	values := make([]string, len(layouts))
	for i, layout := range layouts {
		values[i] = s.at.Format(layout)
	}
	return values
}
