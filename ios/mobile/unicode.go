package mobile

import (
	"strconv"
	"strings"
	"unicode"

	"taosu/core/unicodesearch"
)

// SearchUnicode unifies u? and u+ input. The field always queries Unicode
// names, and any input that forms a valid U+ sequence also queries code
// points first so exact characters appear before name matches.
func SearchUnicode(query string) ([]unicodesearch.Result, error) {
	raw := strings.TrimSpace(query)
	if len(raw) >= 2 && strings.EqualFold(raw[:2], "u?") {
		raw = strings.TrimSpace(raw[2:])
	}
	if raw == "" {
		return []unicodesearch.Result{}, nil
	}
	var results []unicodesearch.Result
	seen := make(map[string]bool)
	add := func(entries []unicodesearch.Result) {
		for _, entry := range entries {
			if len(results) >= candidateLimit {
				return
			}
			if seen[entry.Text] {
				continue
			}
			seen[entry.Text] = true
			results = append(results, entry)
		}
	}
	if sequence, ok := codepointSequence(raw); ok {
		entries, err := unicodesearch.Search(sequence, candidateLimit)
		if err != nil {
			return nil, err
		}
		add(entries)
	}
	nameQuery := raw
	fields := strings.Fields(raw)
	plain := make([]string, 0, len(fields))
	for _, field := range fields {
		switch {
		case strings.HasPrefix(field, "+"):
			plain = append(plain, field[1:])
		case len(field) >= 2 && strings.EqualFold(field[:2], "u+"):
			plain = append(plain, field[2:])
		default:
			plain = append(plain, field)
		}
	}
	nameQuery = strings.TrimSpace(strings.Join(plain, " "))
	if nameQuery != "" {
		entries, err := unicodesearch.Search(nameQuery, candidateLimit)
		if err != nil {
			return nil, err
		}
		add(entries)
	}
	if results == nil {
		results = []unicodesearch.Result{}
	}
	return results, nil
}

func codepointSequence(raw string) (string, bool) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return "", false
	}
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		hex := field
		explicit := false
		switch {
		case strings.HasPrefix(field, "+"):
			explicit = true
			hex = field[1:]
		case len(field) >= 2 && (field[0] == 'u' || field[0] == 'U'):
			if field[1] != '+' {
				return "", false
			}
			explicit = true
			hex = field[2:]
		}
		if hex == "" || len(hex) > 6 || !explicit && len(hex) < 4 {
			return "", false
		}
		for i := 0; i < len(hex); i++ {
			c := hex[i]
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return "", false
			}
		}
		value, err := strconv.ParseUint(hex, 16, 32)
		if err != nil || value > unicode.MaxRune || (value >= 0xD800 && value <= 0xDFFF) {
			return "", false
		}
		tokens = append(tokens, "U+"+strings.ToUpper(hex))
	}
	return strings.Join(tokens, " "), true
}
