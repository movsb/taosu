package protocol

import (
	"math"
	"strings"
	"unicode/utf8"
)

// SyncRule identifies an exclusion in the tenant-scoped JSON sync protocol.
type SyncRule struct {
	Word     string `json:"word"`
	Code     string `json:"code"`
	Excluded bool   `json:"excluded"`
	Version  int64  `json:"version"`
}

func (r SyncRule) Key() string { return r.Word + "\t" + r.Code }

type SyncChanges struct {
	Version     int64             `json:"version"`
	Frequencies map[string]uint64 `json:"frequencies"`
	Exclusions  []SyncRule        `json:"exclusions"`
}

type SyncRequest struct {
	Batch string `json:"batch_id"`
	SyncChanges
}

func validWord(w string) bool {
	return w != "" && utf8.ValidString(w) && strings.TrimSpace(w) == w && !strings.ContainsAny(w, "\t\n\r#\x00")
}

func (c SyncChanges) Valid() bool {
	if c.Version < 0 {
		return false
	}
	for w, n := range c.Frequencies {
		if !validWord(w) || n == 0 || n > math.MaxInt64 {
			return false
		}
	}
	seen := map[string]bool{}
	for _, r := range c.Exclusions {
		if !validWord(r.Word) || len(r.Code) > 4 || strings.Trim(r.Code, "abcdefghijklmnopqrstuvwxyz") != "" || r.Version < 0 || r.Version > c.Version || seen[r.Key()] {
			return false
		}
		seen[r.Key()] = true
	}
	return true
}
