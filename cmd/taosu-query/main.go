// TaosuQuery is a short-lived, platform-independent dictionary query helper.
// Usage: TaosuQuery {wubi|pinyin} [--resources DIRECTORY] [--data DIRECTORY] [--index-dir DIRECTORY] CODE
// stdout: JSON object with words and character readings; stderr: diagnostic; nonzero exit: failed query.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"taosu/dicts"
	"taosu/dicts/external"
	"taosu/internal/core"
	"taosu/internal/unicodesearch"
)

type dictionaryPath struct {
	files fs.FS
	name  string
}

func (source dictionaryPath) scan(consume func(string)) error {
	f, err := source.files.Open(source.name)
	if err != nil {
		return err
	}
	defer f.Close()
	// ReadString has no fixed line-size limit, including for user-supplied dictionaries.
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			consume(strings.TrimRight(line, "\r\n"))
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func validCode(code string) bool {
	if len(code) < 1 || len(code) > 4 {
		return false
	}
	for _, c := range code {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

type queryResponse struct {
	Words    []string            `json:"words"`
	Readings map[string][]string `json:"readings"`
}

func isHanzi(c rune) bool { return core.IsHanzi(string(c)) }

func phraseCode(word string, roots map[rune]string) string {
	chars := []rune(word)
	if len(chars) == 1 && isHanzi(chars[0]) && len(roots[chars[0]]) >= 2 {
		return roots[chars[0]]
	}
	return core.PhraseCode(word, roots)
}

// Match a prefix against single-character readings without enumerating complete
// pronunciation combinations. Positions track only the unconsumed query.
func matchReadings(word, code, separator string, readings map[string][]string) (match, exact bool) {
	positions := []int{0}
	var next []int
	first := true
	for _, char := range word {
		options := readings[string(char)]
		if len(options) == 0 {
			return false, false
		}
		next = next[:0]
		for _, pos := range positions {
			for _, option := range options {
				if !first {
					option = separator + option
				}
				if pos >= len(code) {
					end := len(code) + 1
					if !slices.Contains(next, end) {
						next = append(next, end)
					}
					break
				}
				remaining := code[pos:]
				end := pos + len(option)
				if strings.HasPrefix(option, remaining) && end > len(code) {
					end = len(code) + 1 // Prefix consumed, but the full spelling is longer.
				} else if !strings.HasPrefix(remaining, option) {
					continue
				}
				if !slices.Contains(next, end) {
					next = append(next, end)
				}
			}
		}
		if len(next) == 0 {
			return false, false
		}
		positions, next = next, positions
		first = false
	}
	return slices.Contains(positions, len(code)) || slices.Contains(positions, len(code)+1), slices.Contains(positions, len(code))
}

func query(resources, data, code string) ([]string, error) {
	result, err := queryDetailed(resources, data, code)
	return result.Words, err
}

func queryDetailed(resources, data, code string) (queryResponse, error) {
	return queryByMode(resources, data, code, false)
}

func queryByMode(resources, data, code string, pinyin bool) (queryResponse, error) {
	return queryByModeFS(resources, data, code, pinyin, os.DirFS(filepath.Join(resources, "dicts")))
}

func queryByModeFS(resources, data, code string, pinyin bool, internal fs.FS) (queryResponse, error) {
	if pinyin {
		if strings.Trim(code, "'") == "" || strings.ContainsFunc(code, func(c rune) bool {
			return c != '\'' && (c < 'a' || c > 'z')
		}) {
			return queryResponse{}, fmt.Errorf("拼音编码只能包含小写字母和音节分隔符")
		}
	} else if !validCode(code) {
		return queryResponse{}, fmt.Errorf("编码必须为一至四个小写字母")
	}
	excluded := map[string]bool{}
	userFiles := os.DirFS(data)
	resourceFiles := os.DirFS(resources)
	err := (dictionaryPath{userFiles, "excluded.txt"}).scan(func(line string) {
		word := strings.Trim(strings.TrimSpace(strings.SplitN(line, "#", 2)[0]), "\ufeff")
		if word != "" {
			excluded[word] = true
		}
	})
	if err != nil && !os.IsNotExist(err) {
		return queryResponse{}, err
	}
	type match struct {
		word  string
		exact bool
	}
	matches := []match{}
	// Only internal single-character codes may determine external Wubi codes.
	roots, allReadings, err := core.LoadInternalCharactersFS(internal)
	if err != nil {
		return queryResponse{}, err
	}
	if _, err := os.Stat(resources); err != nil {
		return queryResponse{}, err
	}
	separator := ""
	if pinyin && strings.Contains(code, "'") {
		separator = "'"
	}
	var sources []dictionaryPath
	for _, directory := range []dictionaryPath{
		{external.Files, "bundle"},
		{resourceFiles, "dicts/external/bundle"},
		{resourceFiles, "external"},
		{userFiles, "external"},
	} {
		if directory.files == nil {
			continue
		}
		err := fs.WalkDir(directory.files, directory.name, func(name string, entry fs.DirEntry, err error) error {
			if os.IsNotExist(err) && name == directory.name {
				return nil
			}
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(name, ".txt") {
				sources = append(sources, dictionaryPath{directory.files, name})
			}
			return nil
		})
		if err != nil {
			return queryResponse{}, err
		}
	}
	var unannotated []dictionaryPath
	for _, source := range sources {
		hasUnannotated := false
		err := source.scan(func(line string) {
			word, reading, ok := externalRow(line)
			if !ok || excluded[word] {
				return
			}
			if reading == "" {
				hasUnannotated = true
				return
			}
			for _, variant := range strings.Split(reading, "、") {
				normal, ok := core.NormalizePinyinReading(variant)
				if !ok {
					continue
				}
				syllables := strings.Fields(normal)
				chars := []rune(word)
				if len(syllables) == len(chars) {
					for i, char := range chars {
						key := string(char)
						if !slices.Contains(allReadings[key], syllables[i]) {
							allReadings[key] = append(allReadings[key], syllables[i])
						}
					}
				}
				spelling := phraseCode(word, roots)
				if pinyin {
					spelling = strings.Join(syllables, separator)
				}
				if spelling != "" && strings.HasPrefix(spelling, code) && (pinyin || !excluded[word+"\t"+spelling]) {
					matches = append(matches, match{word, spelling == code})
				}
			}
		})
		if err != nil {
			return queryResponse{}, err
		}
		if hasUnannotated {
			unannotated = append(unannotated, source)
		}
	}
	// Word-only sources can still use internal roots and known character readings.
	for _, source := range unannotated {
		err := source.scan(func(line string) {
			word, reading, ok := externalRow(line)
			if !ok || reading != "" || excluded[word] {
				return
			}
			if pinyin {
				if matched, exact := matchReadings(word, code, separator, allReadings); matched {
					matches = append(matches, match{word, exact})
				}
			} else if spelling := phraseCode(word, roots); spelling != "" && strings.HasPrefix(spelling, code) && !excluded[word+"\t"+spelling] {
				matches = append(matches, match{word, spelling == code})
			}
		})
		if err != nil {
			return queryResponse{}, err
		}
	}

	sort.SliceStable(matches, func(i, j int) bool { return matches[i].exact && !matches[j].exact })
	words := []string{}
	seen := map[string]bool{}
	for _, m := range matches {
		if !seen[m.word] {
			seen[m.word] = true
			words = append(words, m.word)
		}
	}
	readings := map[string][]string{}
	for _, word := range words {
		for _, c := range word {
			key := string(c)
			if values := allReadings[key]; len(values) > 0 {
				readings[key] = values
			}
		}
	}
	return queryResponse{words, readings}, nil
}

// External dictionaries contain only a word and an optional Pinyin reading.
func externalRow(line string) (word, reading string, ok bool) {
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	fields := strings.Split(line, "\t")
	if len(fields) > 2 || strings.TrimSpace(fields[0]) != fields[0] || fields[0] == "" {
		return "", "", false
	}
	if len(fields) == 2 {
		reading = fields[1]
	}
	return fields[0], reading, true
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "unicode" {
		results, err := unicodesearch.Search(os.Args[2], 50)
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(results)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) < 2 || (os.Args[1] != "wubi" && os.Args[1] != "pinyin") {
		fmt.Fprintln(os.Stderr, "usage: TaosuQuery {wubi|pinyin} [--resources DIRECTORY] [--data DIRECTORY] [--index-dir DIRECTORY] CODE")
		fmt.Fprintln(os.Stderr, "       TaosuQuery unicode QUERY")
		if len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
			return
		}
		os.Exit(2)
	}
	mode := os.Args[1]
	options := flag.NewFlagSet(mode, flag.ExitOnError)
	resources := options.String("resources", "", "资源目录；默认根据查询程序位置定位")
	data := options.String("data", "", "用户词库目录；默认使用系统用户数据目录")
	indexDirectory := options.String("index-dir", "", "将查询结果导出到指定索引目录")
	options.Usage = func() {
		fmt.Fprintf(options.Output(), "usage: TaosuQuery %s [--resources DIRECTORY] [--data DIRECTORY] [--index-dir DIRECTORY] CODE\n", mode)
		options.PrintDefaults()
	}
	options.Parse(os.Args[2:])
	if options.NArg() != 1 {
		options.Usage()
		os.Exit(2)
	}
	if *resources == "" {
		executable, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		*resources = resourceDirectory(executable, runtime.GOOS)
	}
	if *data == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		name := "Taosu"
		if runtime.GOOS == "darwin" {
			name = "桃酥"
		}
		*data = filepath.Join(config, name)
	}
	internal := dicts.Files
	if internal == nil {
		internal = os.DirFS(filepath.Join(*resources, "dicts"))
	}
	words, err := queryByModeFS(*resources, *data, options.Arg(0), mode == "pinyin", internal)
	if err == nil {
		if *indexDirectory != "" {
			err = writeQueryIndices(*indexDirectory, words)
		} else {
			err = json.NewEncoder(os.Stdout).Encode(words)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func resourceDirectory(executable, platform string) string {
	directory := filepath.Dir(executable)
	if platform == "darwin" && filepath.Base(directory) == "MacOS" && filepath.Base(filepath.Dir(directory)) == "Contents" {
		return filepath.Join(filepath.Dir(directory), "Resources")
	}
	if platform == "windows" {
		return filepath.Join(directory, "resources")
	}
	return directory
}

// Optional TAOSIDX1 export: a 24-byte header, 24-byte
// little-endian records, then UTF-8 text/code bytes. Consumers map it read-only.
type indexItem struct{ text, code string }

func writeIndex(path string, items []indexItem) (err error) {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	writer := bufio.NewWriter(file)
	var size uint64
	for _, item := range items {
		size += uint64(len(item.text) + len(item.code))
	}
	if size > math.MaxUint32 {
		return fmt.Errorf("查询结果超过索引大小限制")
	}
	if _, err = writer.WriteString("TAOSIDX1"); err != nil {
		return err
	}
	if err = binary.Write(writer, binary.LittleEndian, uint64(len(items))); err != nil {
		return err
	}
	if err = binary.Write(writer, binary.LittleEndian, size); err != nil {
		return err
	}
	var offset uint32
	for _, item := range items {
		record := [6]uint32{offset, uint32(len(item.text)), offset + uint32(len(item.text)), uint32(len(item.code)), 0, 0}
		if err = binary.Write(writer, binary.LittleEndian, record); err != nil {
			return err
		}
		offset += uint32(len(item.text) + len(item.code))
	}
	for _, item := range items {
		if _, err = writer.WriteString(item.text); err != nil {
			return err
		}
		if _, err = writer.WriteString(item.code); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func writeQueryIndices(directory string, response queryResponse) error {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	words := make([]indexItem, 0, len(response.Words))
	for _, word := range response.Words {
		words = append(words, indexItem{text: word})
	}
	if err := writeIndex(filepath.Join(directory, "words.index"), words); err != nil {
		return err
	}
	keys := make([]string, 0, len(response.Readings))
	for key := range response.Readings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	readings := []indexItem{}
	for _, key := range keys {
		for _, value := range response.Readings[key] {
			readings = append(readings, indexItem{text: value, code: key})
		}
	}
	return writeIndex(filepath.Join(directory, "readings.index"), readings)
}
