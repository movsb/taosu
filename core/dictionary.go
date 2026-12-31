package core

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type dictionaryRow struct {
	text, code, spelling string
	order                int
	weight               float64
}

// Dictionary is immutable after construction and can be shared by all sessions.
// Prefix lookup starts at a binary search, rather than scanning the full dictionary.
type Dictionary struct {
	wubi, pinyin      []dictionaryRow
	hanziPinyin       *Dictionary
	reverse           map[string]string
	readings          map[rune][]string
	merged            bool
	completionWeights map[string]float64
	standardLevels    map[rune]uint8
}

func normalizedCode(text string, pinyin bool) (string, string) {
	// Plain codes already live in the source line; avoid two per-row copies.
	if !pinyin || !strings.ContainsAny(text, " '") {
		for i := 0; i < len(text); i++ {
			if text[i] < 'a' || text[i] > 'z' {
				return "", ""
			}
		}
		if pinyin {
			return text, text
		}
		return text, ""
	}
	var code, spelling strings.Builder
	separator := false
	for _, c := range text {
		if pinyin && (c == ' ' || c == '\'') {
			separator = spelling.Len() > 0
			continue
		}
		if c < 'a' || c > 'z' {
			return "", ""
		}
		if separator {
			spelling.WriteByte('\'')
			separator = false
		}
		code.WriteRune(c)
		spelling.WriteRune(c)
	}
	return code.String(), spelling.String()
}
func readRows(input io.Reader, pinyin bool) ([]dictionaryRow, error) {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	var rows []dictionaryRow
	for order := 0; scanner.Scan(); order++ {
		line := scanner.Text()
		if order == 0 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 || fields[0] == "" || !utf8.ValidString(fields[0]) || strings.ContainsRune(fields[0], 0) {
			continue
		}
		sourceCode := fields[1]
		if !pinyin {
			sourceCode = strings.ToLower(sourceCode)
		}
		code, spelling := normalizedCode(sourceCode, pinyin)
		if code == "" || (!pinyin && len(code) > 4) {
			continue
		}
		var weight float64
		if len(fields) > 2 {
			value, err := strconv.ParseFloat(strings.ReplaceAll(fields[2], "%", ""), 64)
			if err == nil && !math.IsInf(value, 0) && !math.IsNaN(value) {
				weight = value
			}
		}
		rows = append(rows, dictionaryRow{fields[0], code, spelling, order, weight})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}
func readDictionaryRows(wubi, pinyin io.Reader) ([]dictionaryRow, []dictionaryRow, error) {
	w, err := readRows(wubi, false)
	if err != nil {
		return nil, nil, fmt.Errorf("读取五笔词库：%w", err)
	}
	p, err := readRows(pinyin, true)
	if err != nil {
		return nil, nil, fmt.Errorf("读取拼音词库：%w", err)
	}
	if len(w) == 0 {
		return nil, nil, fmt.Errorf("没有有效的五笔词条")
	}
	return w, p, nil
}
func ReadDictionary(wubi, pinyin io.Reader) (*Dictionary, error) {
	w, p, err := readDictionaryRows(wubi, pinyin)
	if err != nil {
		return nil, err
	}
	return newDictionary(w, p), nil
}

// newDictionary owns the freshly built row slices supplied by its callers.
func newDictionary(w, p []dictionaryRow) *Dictionary {
	sort.SliceStable(w, func(i, j int) bool { return w[i].order < w[j].order })
	sort.SliceStable(p, func(i, j int) bool { return p[i].order < p[j].order })
	d := &Dictionary{wubi: w, pinyin: p, reverse: make(map[string]string), readings: make(map[rune][]string)}
	for _, row := range w {
		old := d.reverse[row.text]
		if old == "" || betterReverse(row.code, old) {
			d.reverse[row.text] = row.code
		}
	}
	for _, row := range p {
		if utf8.RuneCountInString(row.text) != 1 {
			continue
		}
		c, _ := utf8.DecodeRuneInString(row.text)
		if !contains(d.readings[c], row.code) {
			d.readings[c] = append(d.readings[c], row.code)
		}
	}
	for _, rows := range [][]dictionaryRow{w, p} {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].code < rows[j].code })
	}
	return d
}
func loadDictionaryRows(wubi, pinyin string) ([]dictionaryRow, []dictionaryRow, error) {
	w, err := os.Open(wubi)
	if err != nil {
		return nil, nil, err
	}
	defer w.Close()
	p, err := os.Open(pinyin)
	if err != nil {
		return nil, nil, err
	}
	defer p.Close()
	return readDictionaryRows(w, p)
}
func LoadDictionary(wubi, pinyin string) (*Dictionary, error) {
	w, p, err := loadDictionaryRows(wubi, pinyin)
	if err != nil {
		return nil, err
	}
	return newDictionary(w, p), nil
}
func betterReverse(code, old string) bool {
	if (code[0] == 'z') != (old[0] == 'z') {
		return code[0] != 'z'
	}
	if len(code) != len(old) {
		return len(code) < len(old)
	}
	return code < old
}
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func (d *Dictionary) Contains(word string) bool { _, ok := d.reverse[word]; return ok }
func (d *Dictionary) Readings(c rune) []string  { return append([]string(nil), d.readings[c]...) }
func (d *Dictionary) Lookup(mode Mode, input string) []Candidate {
	if mode == English {
		return nil
	}
	pinyin := mode == Pinyin
	code, _ := normalizedCode(input, pinyin)
	if code == "" || (!pinyin && len(code) > 4) {
		return nil
	}
	rows := d.wubi
	if pinyin {
		rows = d.pinyin
	}
	separated := pinyin && strings.Contains(input, "'")
	query := code
	if separated {
		query = input
	}
	key := func(row dictionaryRow) string {
		if separated {
			return row.spelling
		}
		return row.code
	}
	start := sort.Search(len(rows), func(i int) bool { return rows[i].code >= code })
	var matches []dictionaryRow
	for i := start; i < len(rows) && strings.HasPrefix(rows[i].code, code); i++ {
		if !separated || strings.HasPrefix(rows[i].spelling, query) {
			matches = append(matches, rows[i])
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		ak, bk := key(a), key(b)
		ae, be := ak == query, bk == query
		if ae != be {
			return ae
		}
		weight := func(row dictionaryRow) float64 {
			if !pinyin {
				if frequency := d.completionWeights[row.text]; frequency > 0 {
					return frequency
				}
			}
			return row.weight
		}
		aw, bw := weight(a), weight(b)
		if aw != bw {
			return aw > bw
		}
		if ae && !pinyin && d.merged && len(code) == 4 && a.weight != b.weight {
			return a.weight > b.weight
		}
		if !ae && len(ak) != len(bk) {
			return len(ak) < len(bk)
		}
		if !ae && ak != bk {
			return ak < bk
		}
		return a.order < b.order
	})
	seen := make(map[string]bool)
	var result []Candidate
	for _, row := range matches {
		if seen[row.text] {
			continue
		}
		seen[row.text] = true
		hint := row.code[len(code):]
		if pinyin {
			hint = d.reverse[row.text]
		}
		result = append(result, Candidate{row.text, hint, key(row) == query})
	}
	return result
}

// Missing optional files are empty; callers select internal or personal paths explicitly.
func loadOptionalRows(path string, pinyin bool) ([]dictionaryRow, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readRows(f, pinyin)
}

// Internal dictionaries include TXT codes and word-table TSV sources, separate from on-demand bundles.
// WalkDir supplies a stable path order; missing resources allow empty fixtures.
func internalDictionaryPaths(resources string) ([]string, error) {
	paths, err := internalPaths(os.DirFS(filepath.Join(resources, "dicts")))
	for i := range paths {
		paths[i] = filepath.Join(resources, "dicts", filepath.FromSlash(paths[i]))
	}
	return paths, err
}

func internalPaths(files fs.FS) ([]string, error) {
	var paths []string
	for _, directory := range []string{"wubi86", "words"} {
		err := fs.WalkDir(files, directory, func(name string, entry fs.DirEntry, err error) error {
			if os.IsNotExist(err) && name == directory {
				return nil
			}
			if err != nil {
				return err
			}
			if !entry.IsDir() && ((directory == "wubi86" && strings.HasSuffix(entry.Name(), ".txt")) || (directory == "words" && strings.HasSuffix(entry.Name(), ".tsv") && path.Base(path.Dir(name)) == "words")) {
				paths = append(paths, name)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return paths, nil
}

func appendDictionaryRows(target, rows []dictionaryRow) []dictionaryRow {
	for i := range rows {
		rows[i].order = len(target) + i
	}
	return append(target, rows...)
}

func loadInternalRows(resources string) (wubi, pinyin []dictionaryRow, err error) {
	return loadInternalRowsFS(os.DirFS(filepath.Join(resources, "dicts")))
}

func loadInternalRowsFS(files fs.FS) (wubi, pinyin []dictionaryRow, err error) {
	paths, err := internalPaths(files)
	if err != nil {
		return nil, nil, err
	}
	for _, path := range paths {
		if strings.HasSuffix(path, ".tsv") {
			continue
		}
		isPinyin := strings.HasPrefix(filepath.Base(path), "pinyin")
		rows, err := loadRowsFS(files, path, isPinyin)
		if err != nil {
			return nil, nil, fmt.Errorf("读取内置词库 %s：%w", filepath.Base(path), err)
		}
		if isPinyin {
			pinyin = appendDictionaryRows(pinyin, rows)
		} else {
			wubi = appendDictionaryRows(wubi, rows)
		}
	}
	roots := internalCharacterRoots(wubi)
	for _, path := range paths {
		if !strings.HasSuffix(path, ".tsv") {
			continue
		}
		w, p, err := loadWordTableFS(files, path, roots)
		if err != nil {
			return nil, nil, err
		}
		wubi = appendDictionaryRows(wubi, w)
		pinyin = appendDictionaryRows(pinyin, p)
	}
	readings, err := loadHanziReadings(files)
	if err != nil {
		return nil, nil, err
	}
	pinyin = appendDictionaryRows(pinyin, readings)
	return wubi, pinyin, nil
}

func loadRowsFS(files fs.FS, name string, pinyin bool) ([]dictionaryRow, error) {
	file, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readRows(file, pinyin)
}

func loadStandardLevels(path string) (map[rune]uint8, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return make(map[rune]uint8), nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readStandardLevels(file)
}

func readStandardLevels(input io.Reader) (map[rune]uint8, error) {
	levels, _, err := readHanziMetadata(input)
	return levels, err
}

func readHanziMetadata(input io.Reader) (map[rune]uint8, []dictionaryRow, error) {
	levels := make(map[rune]uint8)
	var rows []dictionaryRow
	err := readUserRows(input, "hanzi.tsv", func(text, value string) error {
		if text == "hanzi" && (value == "standard_level" || value == "standard_level\tpinyin") {
			return nil
		}
		fields := strings.Split(value, "\t")
		if len(fields) > 2 {
			return fmt.Errorf("单字元数据列数无效")
		}
		level, err := strconv.Atoi(fields[0])
		if utf8.RuneCountInString(text) != 1 || err != nil || (level != 1 && level != 2 && level != 3 && level != 9) {
			return fmt.Errorf("格式应为：单字<Tab>规范等级（1、2、3或9）")
		}
		char, _ := utf8.DecodeRuneInString(text)
		if _, exists := levels[char]; exists {
			return fmt.Errorf("重复的汉字：%s", text)
		}
		if len(fields) == 2 && fields[1] != "" {
			seen := make(map[string]bool)
			for _, reading := range strings.Split(fields[1], ",") {
				if reading == "" || strings.Trim(reading, "abcdefghijklmnopqrstuvwxyz") != "" {
					return fmt.Errorf("无效的单字拼音：%s", reading)
				}
				if !seen[reading] {
					rows = append(rows, dictionaryRow{text: text, code: reading, spelling: reading, order: len(rows)})
					seen[reading] = true
				}
			}
		}
		levels[char] = uint8(level)
		return nil
	})
	return levels, rows, err
}

func loadHanziReadings(files fs.FS) ([]dictionaryRow, error) {
	file, err := files.Open("metadata/hanzi.tsv")
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	_, rows, err := readHanziMetadata(file)
	return rows, err
}

// Apply levels before stable usage ranking, so personal frequency takes priority.
// This step preserves phrase positions and exact/completion groups.
func (d *Dictionary) rankStandardLevels(candidates []Candidate) {
	if len(d.standardLevels) == 0 {
		return
	}
	level := func(text string) uint8 {
		char, _ := utf8.DecodeRuneInString(text)
		if value, ok := d.standardLevels[char]; ok {
			return value
		}
		return 9
	}
	for _, exact := range []bool{true, false} {
		var positions []int
		var values []Candidate
		for i, candidate := range candidates {
			if candidate.Exact == exact && utf8.RuneCountInString(candidate.Text) == 1 {
				positions = append(positions, i)
				values = append(values, candidate)
			}
		}
		sort.SliceStable(values, func(i, j int) bool {
			return level(values[i].Text) < level(values[j].Text)
		})
		for i, position := range positions {
			candidates[position] = values[i]
		}
	}
}
