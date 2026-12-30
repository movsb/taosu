package core

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"taosu/core/filelock"
)

type UserSnapshot struct {
	Manual        map[string]string
	ExcludedWords map[string]bool
	ExcludedCodes map[string]bool
	Counts        map[string]uint64
	Issues        []string
}

func (u *UserSnapshot) Excluded(word, code string) bool {
	return u.ExcludedWords[word] || u.ExcludedCodes[word+"\t"+code]
}
func readUserLines(path string, consume func(string, string) error) error {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("用户文件不是普通文件：%s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return readUserRows(f, filepath.Base(path), consume)
}

func readUserRows(input io.Reader, name string, consume func(string, string) error) error {
	s := bufio.NewScanner(input)
	s.Buffer(make([]byte, 4096), 1024*1024)
	for line := 1; s.Scan(); line++ {
		text := s.Text()
		if line == 1 {
			text = strings.TrimPrefix(text, "\ufeff")
		}
		text = strings.TrimSpace(strings.SplitN(text, "#", 2)[0])
		if text == "" {
			continue
		}
		if !utf8.ValidString(text) {
			return fmt.Errorf("%s 第 %d 行不是 UTF-8", name, line)
		}
		fields := strings.SplitN(text, "\t", 2)
		value := ""
		if len(fields) == 2 {
			value = strings.TrimSpace(fields[1])
		}
		if err := consume(strings.TrimSpace(fields[0]), value); err != nil {
			return fmt.Errorf("%s 第 %d 行：%w", name, line, err)
		}
	}
	return s.Err()
}
func LoadUser(directory string) (*UserSnapshot, error) {
	u := &UserSnapshot{Manual: make(map[string]string), ExcludedWords: make(map[string]bool), ExcludedCodes: make(map[string]bool), Counts: make(map[string]uint64)}
	if err := readUserLines(filepath.Join(directory, "excluded.txt"), func(word, code string) error {
		if code == "" {
			u.ExcludedWords[word] = true
		} else if validWubi(code) {
			u.ExcludedCodes[word+"\t"+code] = true
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := readUserLines(filepath.Join(directory, "manual.txt"), func(word, value string) error {
		reading, ok := normalizeReading(value)
		if !ok || !validWord(word) {
			return fmt.Errorf("格式应为：词语<Tab>拼音")
		}
		u.Manual[word] = reading
		return nil
	}); err != nil {
		u.Manual = make(map[string]string)
		u.Issues = append(u.Issues, "跳过 manual.txt："+err.Error())
	}
	if err := readUserLines(filepath.Join(directory, "frequencies.txt"), func(word, value string) error {
		count, err := strconv.ParseUint(value, 10, 64)
		if err == nil && count > u.Counts[word] {
			u.Counts[word] = count
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return u, nil
}
func normalizeReading(text string) (string, bool) {
	parts := strings.FieldsFunc(strings.ToLower(text), func(c rune) bool { return c == ' ' || c == '\'' })
	if len(parts) == 0 {
		return "", false
	}
	for _, part := range parts {
		if strings.Trim(part, "abcdefghijklmnopqrstuvwxyz") != "" {
			return "", false
		}
	}
	return strings.Join(parts, " "), true
}
func validWubi(code string) bool {
	return len(code) >= 1 && len(code) <= 4 && strings.Trim(code, "abcdefghijklmnopqrstuvwxyz") == ""
}
func validWord(word string) bool {
	return word != "" && utf8.ValidString(word) && !strings.ContainsAny(word, "\x00\r\n\t#") && strings.TrimSpace(word) == word
}
func IsHanzi(word string) bool {
	if word == "" {
		return false
	}
	for _, c := range word {
		if !(c >= 0x3400 && c <= 0x4dbf || c >= 0x4e00 && c <= 0x9fff || c >= 0xf900 && c <= 0xfaff || c >= 0x20000 && c <= 0x2fa1f || c >= 0x30000 && c <= 0x323af) {
			return false
		}
	}
	return true
}
func AtomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".taosu-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func appendRecord(path, record string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	data = append(data, []byte(record+"\n")...)
	return AtomicWrite(path, data)
}

// UserStore serializes writes and shares usage across all sessions in the service.
// OS file locks and read/merge/write also preserve updates from older native hosts.
type UserStore struct {
	Directory               string
	mu                      sync.Mutex
	writeMu                 sync.Mutex
	counts, pending         map[string]uint64
	lastRecord              time.Time
	changed, dirty, syncNow chan struct{}
}

func NewUserStore(directory string) (*UserStore, error) {
	if err := finishSync(directory); err != nil {
		return nil, err
	}
	u, err := LoadUser(directory)
	if err != nil {
		return nil, err
	}
	return &UserStore{Directory: directory, counts: u.Counts, pending: make(map[string]uint64), dirty: make(chan struct{}, 1), syncNow: make(chan struct{}, 1), changed: make(chan struct{}, 1)}, nil
}
func saturatingAdd(a, b uint64) uint64 {
	if b > math.MaxUint64-a {
		return math.MaxUint64
	}
	return a + b
}
func (s *UserStore) Record(word string) {
	if !validWord(word) {
		return
	}
	s.record(word, false)
}
func (s *UserStore) record(word string, initial bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if initial && s.counts[word] > 0 {
		return
	}
	s.counts[word] = saturatingAdd(s.counts[word], 1)
	s.pending[word] = saturatingAdd(s.pending[word], 1)
	s.lastRecord = time.Now()
	s.syncDirty()
	select {
	case s.changed <- struct{}{}:
	default:
	}
}
func (s *UserStore) Rank(candidates []Candidate, mode Mode, code string) {
	if mode != Pinyin && !(mode == Wubi && len(code) >= 1 && len(code) <= 4) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.Exact != b.Exact {
			return a.Exact
		}
		return s.counts[a.Text] > s.counts[b.Text]
	})
}

// reloadCounts serializes disk snapshots with saves, without holding the input
// mutex while reading. This prevents both stale usage publication and typing stalls.
func (s *UserStore) reloadCounts() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	user, err := LoadUser(s.Directory)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshCounts(user.Counts)
	return nil
}
func (s *UserStore) refreshCounts(counts map[string]uint64) {
	s.counts = make(map[string]uint64, len(counts))
	for word, count := range counts {
		s.counts[word] = count
	}
	for word, delta := range s.pending {
		s.counts[word] = saturatingAdd(s.counts[word], delta)
	}
}
func (s *UserStore) saveDelay(now time.Time) (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return 10*time.Minute - now.Sub(s.lastRecord), len(s.pending) > 0
}
func (s *UserStore) SaveIfDue(now time.Time) error {
	if delay, pending := s.saveDelay(now); !pending || delay > 0 {
		return nil
	}
	return s.Save()
}
func (s *UserStore) Save() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	pending := make(map[string]uint64, len(s.pending))
	for word, delta := range s.pending {
		pending[word] = delta
	}
	s.mu.Unlock()
	if len(pending) == 0 {
		return nil
	}
	lock, err := filelock.Acquire(filepath.Join(s.Directory, "tmp/frequencies.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := finishSync(s.Directory); err != nil {
		return err
	}
	current, err := LoadUser(s.Directory)
	if err != nil {
		return err
	}
	for word, delta := range pending {
		current.Counts[word] = saturatingAdd(current.Counts[word], delta)
	}
	if err := AtomicWrite(filepath.Join(s.Directory, "frequencies.txt"), frequencyData(current, s.syncEnabled())); err != nil {
		return err
	}
	s.mu.Lock()
	for word, delta := range pending {
		remaining := s.pending[word] - delta
		if remaining == 0 {
			delete(s.pending, word)
		} else {
			s.pending[word] = remaining
		}
	}
	s.refreshCounts(current.Counts)
	s.mu.Unlock()
	return nil
}
func (s *UserStore) AddPhrase(word, reading string) error {
	if !validWord(word) || !IsHanzi(word) {
		return fmt.Errorf("请输入汉字词语")
	}
	normal, ok := normalizeReading(reading)
	if !ok || len(strings.Fields(normal)) != utf8.RuneCountInString(word) {
		return fmt.Errorf("拼音音节数与汉字数不一致")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	lock, err := filelock.Acquire(filepath.Join(s.Directory, "tmp/manual.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := finishSync(s.Directory); err != nil {
		return err
	}
	current, err := LoadUser(s.Directory)
	if err != nil {
		return err
	}
	if len(current.Issues) > 0 {
		return fmt.Errorf("%s", current.Issues[0])
	}
	if _, exists := current.Manual[word]; exists {
		return fmt.Errorf("词条已存在")
	}
	return appendRecord(filepath.Join(s.Directory, "manual.txt"), word+"\t"+normal)
}
func (s *UserStore) Exclude(word, code string) error {
	if !validWord(word) || (code != "" && !validWubi(code)) {
		return fmt.Errorf("无效词语或五笔编码")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	lock, err := filelock.Acquire(filepath.Join(s.Directory, "tmp/excluded.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := finishSync(s.Directory); err != nil {
		return err
	}
	current, err := LoadUser(s.Directory)
	if err != nil {
		return err
	}
	if current.Excluded(word, code) {
		return nil
	}
	record := word
	if code != "" {
		record += "\t" + code
	}
	return appendRecord(filepath.Join(s.Directory, "excluded.txt"), record)
}

// cleanDictionaryFiles runs once after the initial dictionary has loaded.
// Validate whole files before filtering, and preserve comments and retained rows.
func (s *UserStore) cleanDictionaryFiles(internalWords, internalCodes map[string]bool) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	changed := false
	for _, name := range []string{"manual", "excluded"} {
		if name == "excluded" && s.syncEnabled() {
			continue
		}
		err := func() error {
			lock, err := filelock.Acquire(filepath.Join(s.Directory, "tmp", name+".lock"))
			if err != nil {
				return err
			}
			defer lock.Close()
			path := filepath.Join(s.Directory, name+".txt")
			data, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := readUserRows(strings.NewReader(string(data)), name+".txt", func(word, value string) error {
				if !validWord(word) {
					return fmt.Errorf("无效词条")
				}
				if name == "manual" {
					if _, ok := normalizeReading(value); !ok {
						return fmt.Errorf("无效拼音")
					}
				} else if value != "" && !validWubi(value) {
					return fmt.Errorf("无效五笔编码")
				}
				return nil
			}); err != nil {
				return err
			}
			var kept strings.Builder
			removed := false
			for i, line := range strings.SplitAfter(string(data), "\n") {
				text := line
				if i == 0 {
					text = strings.TrimPrefix(text, "\ufeff")
				}
				text = strings.TrimSpace(strings.SplitN(text, "#", 2)[0])
				fields := strings.SplitN(text, "\t", 2)
				word := strings.TrimSpace(fields[0])
				present := internalWords[word]
				if name == "excluded" && len(fields) == 2 {
					code := strings.TrimSpace(fields[1])
					if code != "" {
						present = internalCodes[word+"\t"+code]
					}
				}
				if word != "" && (name == "manual") == present {
					removed = true
					continue
				}
				kept.WriteString(line)
			}
			if !removed {
				return nil
			}
			if err := AtomicWrite(path, []byte(kept.String())); err != nil {
				return err
			}
			changed = true
			return nil
		}()
		if err != nil {
			return changed, err
		}
	}
	return changed, nil
}

func frequencyData(current *UserSnapshot, preserve bool) []byte {
	keys := make([]string, 0, len(current.Counts))
	for word, count := range current.Counts {
		if count > 0 && (preserve || !current.Excluded(word, "")) && validWord(word) {
			keys = append(keys, word)
		}
	}
	sort.Strings(keys)
	var data strings.Builder
	for _, word := range keys {
		fmt.Fprintf(&data, "%s\t%d\n", word, current.Counts[word])
	}
	return []byte(data.String())
}
func (s *UserStore) syncEnabled() bool {
	for _, name := range []string{"sync.json", "sync-state.json"} {
		if _, err := os.Stat(filepath.Join(s.Directory, name)); err == nil {
			return true
		}
	}
	return false
}
