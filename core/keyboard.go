package core

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Keyboard uses a small supplemental index so that syncing never rebuilds
// the full bundled dictionary inside the memory-limited iOS extension.
type Keyboard struct {
	base    *Dictionary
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
	k := &Keyboard{base: base, Usage: s}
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
	u, err := LoadUser(k.Usage.Directory)
	if err != nil {
		return
	}
	roots := map[rune]string{}
	priorities := map[rune]dictionaryRow{}
	for _, row := range k.base.wubi {
		updateRoot(row, roots, priorities)
	}
	rows := frequencyRows(u, roots, k.base.Contains, 0)
	k.current.Store(&keyboardIndex{u, newDictionary(rows, nil)})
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
