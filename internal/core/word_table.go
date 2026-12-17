package core

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Word tables store readings and ranks; generated codes live only in the snapshot.
func loadWordTable(path string, roots map[rune]string) (wubi, pinyin []dictionaryRow, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.Comma = '\t'
	header, err := reader.Read()
	if err != nil {
		return nil, nil, err
	}
	if strings.Join(header, "\t") != "word\tpinyin\tfrequency_rank\tvariants" {
		return nil, nil, fmt.Errorf("%s：词表字段无效", path)
	}
	for line := 2; ; line++ {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s:%d：%w", path, line, err)
		}
		rank, err := strconv.Atoi(fields[2])
		word := fields[0]
		if err != nil || rank <= 0 || !validWord(word) || utf8.RuneCountInString(word) > 4 {
			return nil, nil, fmt.Errorf("%s:%d：词目或频序无效", path, line)
		}
		weight := 1 / float64(rank)
		for _, reading := range strings.Split(fields[1], "、") {
			normal, ok := wordTableReading(reading)
			if !ok {
				return nil, nil, fmt.Errorf("%s:%d：拼音无效：%s", path, line, reading)
			}
			code, spelling := normalizedCode(normal, true)
			pinyin = append(pinyin, dictionaryRow{word, code, spelling, len(pinyin), weight})
		}
		if utf8.RuneCountInString(word) > 1 && IsHanzi(word) {
			code := PhraseCode(word, roots)
			if code == "" {
				return nil, nil, fmt.Errorf("%s:%d：缺少组词所需的单字全码：%s", path, line, word)
			}
			wubi = append(wubi, dictionaryRow{word, code, "", len(wubi), weight})
		}
	}
	return wubi, pinyin, nil
}

func wordTableReading(text string) (string, bool) {
	var result strings.Builder
	for _, c := range strings.ToLower(text) {
		switch {
		case strings.ContainsRune("āáǎà", c):
			c = 'a'
		case strings.ContainsRune("ēéěè", c):
			c = 'e'
		case strings.ContainsRune("īíǐì", c):
			c = 'i'
		case strings.ContainsRune("ōóǒò", c):
			c = 'o'
		case strings.ContainsRune("ūúǔù", c):
			c = 'u'
		case strings.ContainsRune("üǖǘǚǜ", c):
			c = 'v'
		case c >= '1' && c <= '5':
			continue
		}
		result.WriteRune(c)
	}
	return normalizeReading(result.String())
}
