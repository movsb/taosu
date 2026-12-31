// Package lexicon builds and reads the iOS shared, offline Wubi index.
package lexicon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
	"unicode/utf16"

	"taosu/core"
	"taosu/core/externaldicts/engine"
	"taosu/core/externaldicts/wanxiang"
	"taosu/dicts"
)

const (
	magic     = "TSWB02\x00\x00"
	buckets   = 26 * 26 * 26 * 26
	header    = len(magic) + 4 // followed by number of words in little endian
	dataStart = header + 4*(buckets+1)
)

var le = binary.LittleEndian

// Each code prefix describes a contiguous range of four-letter buckets.
func interval(code string) (int, int) {
	if len(code) < 1 || len(code) > 4 {
		return 0, 0
	}
	i, width := 0, buckets
	for _, c := range []byte(code) {
		if c < 'a' || c > 'z' {
			return 0, 0
		}
		width /= 26
		i += int(c-'a') * width
	}
	return i, i + width
}

func Update(directory, path string, download bool, progress func(string)) error {
	sources := wanxiang.Sources()
	if download {
		u := engine.Downloader{Directory: directory, Sources: sources, Force: true, Progress: func(i, n int) {
			progress(fmt.Sprintf("正在检查并下载分表 %d / %d", i, n))
		}}
		if _, err := u.Check(context.Background(), time.Now()); err != nil {
			return err
		}
	}
	progress("正在准备五笔编码")
	base, err := core.LoadBundledDictionary(dicts.Files)
	if err != nil {
		return err
	}
	return build(directory, path, sources, base.WubiRoots(), base.Contains, progress)
}

func build(directory, path string, sources []engine.Source, roots map[rune]string, known func(string) bool, progress func(string)) error {
	state, err := engine.ReadState(directory)
	if err != nil {
		return err
	}
	groups := make([][]string, buckets)
	for i, src := range sources {
		progress(fmt.Sprintf("正在建立索引 %d / %d", i+1, len(sources)))
		data, err := os.ReadFile(filepath.Join(directory, src.Name+".txt"))
		if err != nil {
			return fmt.Errorf("缺少分表 %s，请重新下载", src.Name)
		}
		record := state[src.Name]
		if record.URL != src.URL || record.Digest != engine.Digest(data) {
			return fmt.Errorf("分表 %s 校验失败", src.Name)
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			word, _, ok := bytes.Cut(sc.Bytes(), []byte{'\t'})
			if !ok || known(string(word)) {
				continue
			}
			code := core.PhraseCode(string(word), roots)
			if code == "" {
				continue
			}
			id, _ := interval(code)
			groups[id] = append(groups[id], string(word))
		}
		if err := sc.Err(); err != nil {
			return err
		}
	}
	progress("正在保存索引")
	buf := make([]byte, dataStart, dataStart+22<<20)
	copy(buf, magic)
	var count uint32
	seen := map[string]bool{}
	for i, words := range groups {
		le.PutUint32(buf[header+4*i:], uint32(len(buf)))
		clear(seen)
		for _, w := range words {
			if seen[w] {
				continue
			}
			seen[w] = true
			for _, c := range w {
				if c > 0xffff {
					a, b := utf16.EncodeRune(c)
					buf = le.AppendUint16(buf, uint16(a))
					buf = le.AppendUint16(buf, uint16(b))
				} else {
					buf = le.AppendUint16(buf, uint16(c))
				}
			}
			buf = le.AppendUint16(buf, 0)
			count++
		}
	}
	if count == 0 {
		return errors.New("没有可索引的五笔词条")
	}
	le.PutUint32(buf[len(magic):], count)
	le.PutUint32(buf[dataStart-4:], uint32(len(buf)))
	return core.AtomicWrite(path, buf)
}

// Lookup opens a new descriptor per query so replacement never mixes generations.
// Short prefixes are bounded independently of the size of the shared dictionary.
func Lookup(path, code string, accept func(string, string) bool) []string {
	lo, hi := interval(code)
	if hi == 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var tag [len(magic)]byte
	if _, err = f.ReadAt(tag[:], 0); err != nil || string(tag[:]) != magic {
		return nil
	}
	offset := func(i int) int64 {
		var b [4]byte
		if _, err := f.ReadAt(b[:], int64(header+4*i)); err != nil {
			return -1
		}
		return int64(le.Uint32(b[:]))
	}
	a, b := offset(lo), offset(hi)
	info, err := f.Stat()
	if err != nil || a < int64(dataStart) || a >= b || b > info.Size() || a%2 != 0 || b%2 != 0 || offset(buckets) != info.Size() {
		return nil
	}
	data, err := io.ReadAll(io.NewSectionReader(f, a, min(b-a, 64<<10)))
	if err != nil {
		return nil
	}
	var result []string
	var word []uint16
	for len(data) >= 2 {
		c := le.Uint16(data)
		data = data[2:]
		if c != 0 {
			word = append(word, c)
			continue
		}
		text := string(utf16.Decode(word))
		word = word[:0]
		if accept(text, code) {
			result = append(result, text)
			if len(result) >= 128 && len(code) < 4 {
				break
			}
		}
	}
	return result
}
