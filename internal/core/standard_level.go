package core

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"unicode/utf8"
)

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
	levels := make(map[rune]uint8)
	err := readUserRows(input, "hanzi.tsv", func(text, value string) error {
		if text == "hanzi" && value == "standard_level" {
			return nil
		}
		level, err := strconv.Atoi(value)
		if utf8.RuneCountInString(text) != 1 || err != nil || (level != 1 && level != 2 && level != 3 && level != 9) {
			return fmt.Errorf("格式应为：单字<Tab>规范等级（1、2、3或9）")
		}
		char, _ := utf8.DecodeRuneInString(text)
		if _, exists := levels[char]; exists {
			return fmt.Errorf("重复的汉字：%s", text)
		}
		levels[char] = uint8(level)
		return nil
	})
	return levels, err
}

// Apply levels after usage ranking, so usage cannot move a rare character ahead
// of a more common level. Phrase positions and exact/completion groups stay fixed.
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
