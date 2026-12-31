package core

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// Keyboard uses a small supplemental index so that syncing never rebuilds
// the full bundled dictionary inside the memory-limited iOS extension.
type Keyboard struct {
	base    *Dictionary
	roots   map[rune]string
	Usage   *UserStore
	Worker  *SyncWorker
	current atomic.Pointer[keyboardIndex]
}
type keyboardIndex struct {
	user  *UserSnapshot
	extra *Dictionary
}

func NewKeyboard(base *Dictionary, dir string) (*Keyboard, error) {
	s, err := NewUserStore(dir)
	if err != nil {
		return nil, err
	}
	k := &Keyboard{base: base, Usage: s, roots: base.WubiRoots()}
	k.reload()
	k.Worker = NewSyncWorker(s, k.reload)
	go func() {
		for range s.changed {
			for s.Save() != nil {
				time.Sleep(time.Second)
			}
		}
	}()
	return k, nil
}
func (k *Keyboard) reload() {
	// Serialize publication with local additions and sync writes.
	k.Usage.writeMu.Lock()
	defer k.Usage.writeMu.Unlock()
	if u, err := LoadUser(k.Usage.Directory); err == nil {
		k.publish(u)
	}
}

func (k *Keyboard) publish(u *UserSnapshot) {
	rows := frequencyRows(u, k.roots, k.base.Contains, 0)
	k.current.Store(&keyboardIndex{u, newDictionary(rows, nil)})
}

// WubiRoots returns the same single-character codes for indexing and collection.
func (d *Dictionary) WubiRoots() map[rune]string {
	roots := make(map[rune]string)
	priorities := map[rune]dictionaryRow{}
	for _, row := range d.wubi {
		updateRoot(row, roots, priorities)
	}
	return roots
}

func (k *Keyboard) CanCollect(word, prefix string) bool {
	code := k.PhraseCode(word)
	idx := k.current.Load()
	return prefix != "" && strings.HasPrefix(code, prefix) && !k.base.Contains(word) && idx != nil && !idx.extra.Contains(word) && !idx.user.Excluded(word, code)
}

func (k *Keyboard) PhraseCode(word string) string {
	return PhraseCode(word, k.roots)
}

// Wubi-only phrases use the same durable supplemental index as synced words.
func (k *Keyboard) AddWubiPhrase(word string) error {
	code := k.PhraseCode(word)
	if code == "" {
		return errors.New("无法生成五笔编码")
	}
	if k.base.Contains(word) {
		return errors.New("词条已存在")
	}
	s := k.Usage
	return s.withSyncFiles(func(u *UserSnapshot) error {
		if u.Excluded(word, code) {
			return errors.New("词条已被排除")
		}
		if u.Counts[word] != 0 {
			return errors.New("词条已存在")
		}
		u.Counts[word] = 1
		if err := AtomicWrite(filepath.Join(s.Directory, "frequencies.txt"), frequencyData(u, s.syncEnabled())); err != nil {
			return errors.New("保存失败，请重试")
		}
		s.mu.Lock()
		s.refreshCounts(u.Counts)
		s.lastRecord = time.Now()
		s.mu.Unlock()
		k.publish(u)
		s.syncDirty()
		return nil
	})
}

func (k *Keyboard) Lookup(mode Mode, code string) []Candidate {
	idx := k.current.Load()
	values := k.base.Lookup(mode, code)
	if idx == nil {
		return values
	}
	if mode == Wubi {
		values = append(values, idx.extra.Lookup(mode, code)...)
	}
	filtered := values[:0]
	for _, c := range values {
		full := ""
		if mode == Wubi {
			full = code + c.Hint
		}
		if !idx.user.Excluded(c.Text, full) {
			filtered = append(filtered, c)
		}
	}
	k.base.rankStandardLevels(filtered)
	k.Usage.Rank(filtered, mode, code)
	return filtered
}

// StartSync runs only after the extension has obtained full access. A reset
// archives the old cursor once, even if iOS kills the keyboard before it
// can acknowledge the request. Never discard local counts or exclusions.
func (k *Keyboard) StartSync(data string, notify func(string, bool)) error {
	var req struct {
		SyncConfig
		Revision string
		Reset    string
		Force    bool
	}
	if err := json.Unmarshal([]byte(data), &req); err != nil {
		return err
	}
	if _, err := req.identity(); err != nil {
		return err
	}
	k.Worker.Stop()
	if req.Reset != "" {
		id, err := hex.DecodeString(req.Reset)
		if err != nil || len(id) != 16 {
			return errors.New("无效重置请求")
		}
		err = k.Usage.withSyncFiles(func(_ *UserSnapshot) error {
			dir := k.Usage.Directory
			backup := filepath.Join(dir, "sync-state."+req.Reset+".bak")
			if _, err := os.Stat(backup); err == nil {
				return nil
			} else if !os.IsNotExist(err) {
				return err
			}
			err := os.Rename(filepath.Join(dir, "sync-state.json"), backup)
			if os.IsNotExist(err) {
				return AtomicWrite(backup, nil)
			}
			return err
		})
		if err != nil {
			return errors.New("同步状态备份失败")
		}
	}
	if _, err := k.Usage.syncState(req.SyncConfig); err != nil {
		return err
	}
	k.Worker.start(&req.SyncConfig, req.Force, func(success bool) {
		notify(req.Revision, success)
	})
	return nil
}

// LookupHanziPinyin preserves every metadata character, including rare homophones.
func (k *Keyboard) LookupHanziPinyin(code string) []Candidate {
	values := k.base.LookupHanziPinyin(code)
	k.Usage.Rank(values, Pinyin, code)
	return values
}
