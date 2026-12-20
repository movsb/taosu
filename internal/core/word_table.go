package core

import (
	"encoding/csv"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Word tables store readings and ranks; generated codes live only in the snapshot.
func loadWordTable(path string, roots map[rune]string) (wubi, pinyin []dictionaryRow, err error) {
	return loadWordTableFS(os.DirFS(filepath.Dir(path)), filepath.Base(path), roots)
}

func loadWordTableFS(files fs.FS, path string, roots map[rune]string) (wubi, pinyin []dictionaryRow, err error) {
	file, err := files.Open(path)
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
			normal, ok := NormalizePinyinReading(reading)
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

// NormalizePinyinReading converts dictionary readings to lowercase, toneless syllables.
func NormalizePinyinReading(text string) (string, bool) {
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
		case strings.ContainsRune("ńǹň", c):
			c = 'n'
		case c == 'ḿ':
			c = 'm'
		case unicode.Is(unicode.Mn, c):
			continue
		case c >= '1' && c <= '5':
			continue
		}
		result.WriteRune(c)
	}
	return normalizeReading(result.String())
}

// LoadInternalCharacters supplies on-demand queries with internal character data
// without loading the internal phrase tables or any user/external Wubi roots.
func LoadInternalCharacters(resources string) (map[rune]string, map[string][]string, error) {
	return LoadInternalCharactersFS(os.DirFS(filepath.Join(resources, "dicts")))
}

// LoadInternalCharactersFS reads only single-character data from the supplied resources.
func LoadInternalCharactersFS(files fs.FS) (map[rune]string, map[string][]string, error) {
	paths, err := internalPaths(files)
	if err != nil {
		return nil, nil, err
	}
	var wubi, pinyin []dictionaryRow
	for _, path := range paths {
		if !strings.HasSuffix(path, ".txt") {
			continue
		}
		isPinyin := strings.HasPrefix(filepath.Base(path), "pinyin")
		rows, err := loadRowsFS(files, path, isPinyin)
		if err != nil {
			return nil, nil, err
		}
		if isPinyin {
			pinyin = append(pinyin, rows...)
		} else {
			wubi = append(wubi, rows...)
		}
	}
	roots := internalCharacterRoots(wubi)
	for _, path := range paths {
		if filepath.Base(path) != "words_1.tsv" {
			continue
		}
		_, rows, err := loadWordTableFS(files, path, roots)
		if err != nil {
			return nil, nil, err
		}
		pinyin = append(pinyin, rows...)
	}
	metadataRows, err := loadHanziReadings(files)
	if err != nil {
		return nil, nil, err
	}
	pinyin = append(pinyin, metadataRows...)
	readings := make(map[string][]string)
	for _, row := range pinyin {
		if utf8.RuneCountInString(row.text) == 1 && !contains(readings[row.text], row.code) {
			readings[row.text] = append(readings[row.text], row.code)
		}
	}
	return roots, readings, nil
}

func internalCharacterRoots(rows []dictionaryRow) map[rune]string {
	roots := make(map[rune]string)
	for _, row := range rows {
		if utf8.RuneCountInString(row.text) == 1 && len(row.code) >= 2 && row.code[0] != 'z' {
			c, _ := utf8.DecodeRuneInString(row.text)
			if len(row.code) > len(roots[c]) {
				roots[c] = row.code
			}
		}
	}
	return roots
}
