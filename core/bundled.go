package core

import (
	"fmt"
	"io/fs"
	"sort"
)

// LoadBundledDictionary loads the built-in offline vocabulary without user files,
// background services or external dictionary processes.
func LoadBundledDictionary(files fs.FS) (*Dictionary, error) {
	w, p, err := loadInternalRowsFS(files)
	if err != nil {
		return nil, err
	}
	if len(w) == 0 || len(p) == 0 {
		return nil, fmt.Errorf("内置五笔或拼音词库为空")
	}
	d := newDictionary(w, p)
	metadata, err := files.Open("metadata/hanzi.tsv")
	if err != nil {
		return nil, err
	}
	defer metadata.Close()
	levels, rows, err := readHanziMetadata(metadata)
	if err != nil {
		return nil, err
	}
	d.standardLevels = levels
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].code < rows[j].code })
	reverse := make(map[string]string)
	for char, code := range d.WubiRoots() {
		reverse[string(char)] = code
	}
	d.hanziPinyin = &Dictionary{pinyin: rows, reverse: reverse, standardLevels: levels}
	return d, nil
}

// LookupHanziPinyin queries only metadata readings and returns full Wubi codes.
// It keeps all matches, with exact syllables before completions.
func (d *Dictionary) LookupHanziPinyin(code string) []Candidate {
	if d.hanziPinyin == nil {
		return nil
	}
	values := d.hanziPinyin.Lookup(Pinyin, code)
	d.hanziPinyin.rankStandardLevels(values)
	return values
}
