package core

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type AddedPhrase struct {
	Word      string            `json:"word"`
	Code      string            `json:"code"`
	Frequency float64           `json:"frequency"`
	Roots     map[string]string `json:"roots"`
}
type CandidateChange struct {
	Code            string  `json:"code"`
	Before          string  `json:"before"`
	After           string  `json:"after"`
	BeforeFrequency float64 `json:"before_frequency"`
	AfterFrequency  float64 `json:"after_frequency"`
}
type SkippedPhrase struct {
	Word    string   `json:"word"`
	Missing []string `json:"missing_characters"`
}
type MergeReport struct {
	Enabled                bool              `json:"merge_enabled"`
	OriginalEntries        int               `json:"original_entries"`
	MergedEntries          int               `json:"merged_entries"`
	AddedPhrases           int               `json:"added_phrases"`
	SkippedPhrases         int               `json:"skipped_phrases"`
	ProtectedShortCodes    int               `json:"protected_short_codes"`
	ChangedFirstCandidates int               `json:"changed_first_candidates"`
	Added                  []AddedPhrase     `json:"new_phrases"`
	Changes                []CandidateChange `json:"first_candidate_changes"`
	Skipped                []SkippedPhrase   `json:"skipped"`
}

func PhraseCode(word string, roots map[rune]string) string {
	chars := []rune(word)
	if len(chars) < 2 || !IsHanzi(word) {
		return ""
	}
	for _, c := range chars {
		if len(roots[c]) < 2 {
			return ""
		}
	}
	switch len(chars) {
	case 2:
		return roots[chars[0]][:2] + roots[chars[1]][:2]
	case 3:
		return roots[chars[0]][:1] + roots[chars[1]][:1] + roots[chars[2]][:2]
	default:
		return roots[chars[0]][:1] + roots[chars[1]][:1] + roots[chars[2]][:1] + roots[chars[len(chars)-1]][:1]
	}
}

// MergeDictionary builds a new snapshot without changing the base dictionary.
// All Wubi code lengths use Pinyin frequency, then original weight/order
// as stable tie breakers.
func MergeDictionary(base *Dictionary, user *UserSnapshot, enabled bool) (*Dictionary, MergeReport) {
	return mergeDictionaryRows(append([]dictionaryRow(nil), base.wubi...), append([]dictionaryRow(nil), base.pinyin...), user, enabled)
}

// mergeDictionaryRows consumes parsed rows, avoiding a temporary indexed base
// dictionary and another pair of full row arrays in the resident runtime.
func mergeDictionaryRows(w, p []dictionaryRow, user *UserSnapshot, enabled bool) (*Dictionary, MergeReport) {
	var hidden []dictionaryRow
	filtered := w[:0]
	for _, row := range w {
		if !user.Excluded(row.text, row.code) {
			filtered = append(filtered, row)
		} else {
			hidden = append(hidden, row)
		}
	}
	clear(w[len(filtered):])
	w = filtered
	filtered = p[:0]
	for _, row := range p {
		if !user.Excluded(row.text, "") {
			filtered = append(filtered, row)
		}
	}
	clear(p[len(filtered):])
	p = filtered
	order := 0
	for _, row := range p {
		if row.order >= order {
			order = row.order + 1
		}
	}
	keys := make([]string, 0, len(user.Manual))
	for word := range user.Manual {
		keys = append(keys, word)
	}
	sort.Strings(keys)
	for _, word := range keys {
		if user.Excluded(word, "") {
			continue
		}
		code, spelling := normalizedCode(user.Manual[word], true)
		if code != "" {
			p = append(p, dictionaryRow{word, code, spelling, order, 0})
			order++
		}
	}
	sort.SliceStable(w, func(i, j int) bool { return w[i].order < w[j].order })
	sort.SliceStable(p, func(i, j int) bool { return p[i].order < p[j].order })
	report := MergeReport{Enabled: enabled, Added: []AddedPhrase{}, Changes: []CandidateChange{}, Skipped: []SkippedPhrase{}}
	seen := make(map[string]bool)
	unique := w[:0]
	for _, row := range w {
		key := row.code + "\t" + row.text
		if !seen[key] {
			unique = append(unique, row)
			seen[key] = true
		}
	}
	clear(w[len(unique):])
	w = unique
	report.OriginalEntries = len(w)
	frequencies := make(map[string]float64)
	for _, row := range p {
		if row.weight > frequencies[row.text] {
			frequencies[row.text] = row.weight
		}
	}
	before := make(map[string]dictionaryRow)
	shorts, existing := make(map[string]bool), make(map[string]bool)
	roots, priorities := make(map[rune]string), make(map[rune]dictionaryRow)
	order = 0
	for _, row := range w {
		if row.order >= order {
			order = row.order + 1
		}
		existing[row.text] = true
		if len(row.code) < 4 {
			shorts[row.code] = true
		}
		old, ok := before[row.code]
		if !ok || row.weight > old.weight || row.weight == old.weight && row.order < old.order {
			before[row.code] = row
		}
		updateRoot(row, roots, priorities)
	}
	report.ProtectedShortCodes = len(shorts)
	if enabled {
		reported := make(map[string]bool)
		for _, row := range p {
			if existing[row.text] || reported[row.text] || utf8.RuneCountInString(row.text) < 2 {
				continue
			}
			reported[row.text] = true
			code := PhraseCode(row.text, roots)
			if code == "" {
				missing := make(map[string]bool)
				for _, c := range row.text {
					if len(roots[c]) < 2 || !IsHanzi(string(c)) {
						missing[string(c)] = true
					}
				}
				list := make([]string, 0, len(missing))
				for c := range missing {
					list = append(list, c)
				}
				sort.Strings(list)
				report.Skipped = append(report.Skipped, SkippedPhrase{row.text, list})
				continue
			}
			if user.Excluded(row.text, code) {
				continue
			}
			used := make(map[string]string)
			for _, c := range row.text {
				used[string(c)] = roots[c]
			}
			report.Added = append(report.Added, AddedPhrase{row.text, code, frequencies[row.text], used})
			w = append(w, dictionaryRow{row.text, code, "", order, 0})
			order++
			existing[row.text] = true
		}
	}
	// Hidden single-character codes still contribute to other phrases.
	// A hidden word with an existing code must not acquire a replacement.
	for _, row := range hidden {
		updateRoot(row, roots, priorities)
		existing[row.text] = true
	}
	w = append(w, frequencyRows(user, roots, func(word string) bool { return existing[word] }, order)...)
	d := newDictionary(w, p)
	d.merged, d.completionWeights = enabled, frequencies
	if enabled {
		for code, old := range before {
			if len(code) != 4 {
				continue
			}
			candidates := d.Lookup(Wubi, code)
			if len(candidates) > 0 && candidates[0].Text != old.text {
				report.Changes = append(report.Changes, CandidateChange{code, old.text, candidates[0].Text, frequencies[old.text], frequencies[candidates[0].Text]})
			}
		}
	}
	sort.SliceStable(report.Added, func(i, j int) bool { return report.Added[i].Frequency > report.Added[j].Frequency })
	sort.Slice(report.Changes, func(i, j int) bool {
		a, b := report.Changes[i], report.Changes[j]
		if a.AfterFrequency != b.AfterFrequency {
			return a.AfterFrequency > b.AfterFrequency
		}
		return a.Code < b.Code
	})
	report.MergedEntries, report.AddedPhrases, report.SkippedPhrases, report.ChangedFirstCandidates = len(w), len(report.Added), len(report.Skipped), len(report.Changes)
	return d, report
}
func (r MergeReport) Summary() MergeReport {
	if len(r.Added) > 30 {
		r.Added = append([]AddedPhrase(nil), r.Added[:30]...)
	}
	if len(r.Changes) > 30 {
		r.Changes = append([]CandidateChange(nil), r.Changes[:30]...)
	}
	if len(r.Skipped) > 30 {
		r.Skipped = append([]SkippedPhrase(nil), r.Skipped[:30]...)
	}
	return r
}
func (r MergeReport) Write(directory string) error {
	data, err := json.MarshalIndent(r, "", "\t")
	if err != nil {
		return err
	}
	if err := AtomicWrite(filepath.Join(directory, "dictionary-merge-report.json"), append(data, '\n')); err != nil {
		return err
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# 五笔与拼音词库合并报告\n\n- 自动补词：%t\n- 原五笔词条：%d\n- 新增词语：%d\n- 跳过词语：%d\n- 保留顺序的简码组：%d\n- 首选词发生变化的全码组：%d\n\n| 新增词语 | 五笔编码 |\n| --- | --- |\n", r.Enabled, r.OriginalEntries, r.AddedPhrases, r.SkippedPhrases, r.ProtectedShortCodes, r.ChangedFirstCandidates)
	for i, row := range r.Added {
		if i >= 30 {
			break
		}
		fmt.Fprintf(&md, "| %s | %s |\n", row.Word, row.Code)
	}
	md.WriteString("\n完整记录、单字编码和跳过原因见同名 JSON 文件。\n")
	return AtomicWrite(filepath.Join(directory, "dictionary-merge-report.md"), []byte(md.String()))
}

func frequencyRows(user *UserSnapshot, roots map[rune]string, exists func(string) bool, order int) []dictionaryRow {
	var keys []string
	for word, n := range user.Counts {
		if n > 0 && !exists(word) {
			keys = append(keys, word)
		}
	}
	sort.Strings(keys)
	var rows []dictionaryRow
	for _, word := range keys {
		if code := PhraseCode(word, roots); code != "" && !user.Excluded(word, code) {
			rows = append(rows, dictionaryRow{word, code, "", order, 0})
			order++
		}
	}
	return rows
}

func updateRoot(row dictionaryRow, roots map[rune]string, priorities map[rune]dictionaryRow) {
	if utf8.RuneCountInString(row.text) == 1 && len(row.code) >= 2 && row.code[0] != 'z' {
		c, _ := utf8.DecodeRuneInString(row.text)
		old, ok := priorities[c]
		if !ok || len(row.code) > len(old.code) || len(row.code) == len(old.code) && (row.weight > old.weight || row.weight == old.weight && row.order < old.order) {
			roots[c], priorities[c] = row.code, row
		}
	}
}
