package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Snapshot struct {
	Dictionary *Dictionary
	User       *UserSnapshot
	Report     MergeReport
	Stamp      string
}

// Runtime shares immutable dictionary snapshots and user data across input sessions.
// File watching, rebuilding and idle saves run off the key handling path.
type Runtime struct {
	Resources, Directory string
	Usage                *UserStore
	current              atomic.Pointer[Snapshot]
	lastError            atomic.Pointer[string]
	generation           atomic.Uint64
	queue                chan struct{}
	cancel               context.CancelFunc
	done                 chan struct{}
	mutation             sync.Mutex
	reloading            atomic.Bool
}

func NewRuntime(resources, directory string) (*Runtime, error) {
	usage, err := NewUserStore(directory)
	if err != nil {
		return nil, err
	}
	r := &Runtime{Resources: resources, Directory: directory, Usage: usage, queue: make(chan struct{}, 1), done: make(chan struct{})}
	snapshot, err := r.load()
	if err != nil {
		return nil, err
	}
	r.current.Store(snapshot)
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go r.run(ctx)
	return r, nil
}
func (r *Runtime) Busy() bool          { return r.reloading.Load() || len(r.queue) > 0 }
func (r *Runtime) Snapshot() *Snapshot { return r.current.Load() }
func (r *Runtime) Error() string {
	if err := r.lastError.Load(); err != nil {
		return *err
	}
	return ""
}
func (r *Runtime) setError(err error) {
	text := ""
	if err != nil {
		text = err.Error()
	}
	r.lastError.Store(&text)
}
func (r *Runtime) Lookup(mode Mode, code string) []Candidate {
	snapshot := r.Snapshot()
	values := snapshot.Dictionary.Lookup(mode, code)
	filtered := values[:0]
	for _, c := range values {
		fullCode := ""
		if mode == Wubi {
			fullCode = code + c.Hint
		}
		if !snapshot.User.Excluded(c.Text, fullCode) {
			filtered = append(filtered, c)
		}
	}
	r.Usage.Rank(filtered, mode, code)
	return filtered
}
func (r *Runtime) RequestReload() {
	r.generation.Add(1)
	select {
	case r.queue <- struct{}{}:
	default:
	}
}
func (r *Runtime) stamp() (string, error) {
	var result strings.Builder
	for _, path := range []string{
		filepath.Join(r.Resources, "wubi86_jidian.txt"), filepath.Join(r.Resources, "pinyin_simp.txt"),
		filepath.Join(r.Directory, "manual.txt"), filepath.Join(r.Directory, "excluded.txt"), filepath.Join(r.Directory, "frequencies.txt"), filepath.Join(r.Directory, "settings.json"),
	} {
		info, err := os.Stat(path)
		if os.IsNotExist(err) {
			fmt.Fprintln(&result, path, "missing")
			continue
		}
		if err != nil {
			return "", err
		}
		fmt.Fprintln(&result, path, info.ModTime().UnixNano(), info.Size(), info.Mode())
	}
	return result.String(), nil
}
func (r *Runtime) load() (*Snapshot, error) {
	stamp, err := r.stamp()
	if err != nil {
		return nil, err
	}
	base, err := LoadDictionary(filepath.Join(r.Resources, "wubi86_jidian.txt"), filepath.Join(r.Resources, "pinyin_simp.txt"))
	if err != nil {
		return nil, err
	}
	user, err := LoadUser(r.Directory)
	if err != nil {
		return nil, err
	}
	enabled := true
	data, err := os.ReadFile(filepath.Join(r.Directory, "settings.json"))
	if err == nil {
		var settings struct {
			Merge *bool `json:"mergePinyinIntoWubi"`
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(data), "\ufeff")), &settings); err != nil {
			user.Issues = append(user.Issues, "设置文件无效，使用默认设置："+err.Error())
		} else if settings.Merge != nil {
			enabled = *settings.Merge
		}
	} else if !os.IsNotExist(err) {
		user.Issues = append(user.Issues, "无法读取设置，使用默认设置："+err.Error())
	}
	dictionary, report := MergeDictionary(base, user, enabled)
	if after, err := r.stamp(); err != nil || after != stamp {
		return nil, fmt.Errorf("加载时词库发生变化，稍后重试")
	}
	if err := report.Write(filepath.Join(r.Directory, "tmp")); err != nil {
		user.Issues = append(user.Issues, "无法写入合并报告："+err.Error())
	}
	if err := AtomicWrite(filepath.Join(r.Directory, "tmp/dictionary-load-issues.log"), []byte(strings.Join(user.Issues, "\n"))); err != nil {
		user.Issues = append(user.Issues, err.Error())
	}
	return &Snapshot{dictionary, user, report.Summary(), stamp}, nil
}
func (r *Runtime) run(ctx context.Context) {
	defer close(r.done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.Usage.SaveIfDue(time.Now()); err != nil {
				r.setError(err)
			}
			stamp, err := r.stamp()
			if err != nil {
				r.setError(err)
			} else if stamp != r.Snapshot().Stamp {
				r.RequestReload()
			}
		case <-r.queue:
			r.reloading.Store(true)
			generation := r.generation.Load()
			snapshot, err := r.load()
			r.mutation.Lock()
			if generation == r.generation.Load() {
				if err == nil {
					// Re-read under the usage mutex, so an intervening save cannot
					// replace fresh counts with a stale pre-save snapshot.
					r.Usage.mu.Lock()
					fresh, usageErr := LoadUser(r.Directory)
					if usageErr == nil {
						r.Usage.refreshCounts(fresh.Counts)
					}
					r.Usage.mu.Unlock()
					if usageErr == nil {
						r.current.Store(snapshot)
					} else {
						err = usageErr
					}
				}
				r.setError(err)
			}
			r.mutation.Unlock()
			r.reloading.Store(false)
		}
	}
}
func (r *Runtime) AddPhrase(word, reading string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if r.Snapshot().Dictionary.Contains(word) {
		return fmt.Errorf("词条已存在")
	}
	if err := r.Usage.AddPhrase(word, reading); err != nil {
		return err
	}
	r.RequestReload()
	return nil
}
func (r *Runtime) Exclude(word, code string) error {
	r.mutation.Lock()
	defer r.mutation.Unlock()
	if err := r.Usage.Exclude(word, code); err != nil {
		return err
	}
	user, err := LoadUser(r.Directory)
	if err != nil {
		return err
	}
	old := r.Snapshot()
	r.current.Store(&Snapshot{old.Dictionary, user, old.Report, old.Stamp})
	r.RequestReload()
	return nil
}
func (r *Runtime) Close() error { r.cancel(); <-r.done; return r.Usage.Save() }
