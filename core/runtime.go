package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"taosu/core/calculator"
)

type Snapshot struct {
	Dictionary *Dictionary
	User       *UserSnapshot
	Report     MergeReport
	revision   uint64
}

// Runtime shares immutable dictionary snapshots and user data across input sessions.
// Explicit reloads, input mutations and idle saves run off the key handling path.
type Runtime struct {
	Resources, Directory string
	dictionaryFiles      fs.FS
	Usage                *UserStore
	worker               *SyncWorker
	Calculations         calculator.Memory
	current              atomic.Pointer[Snapshot]
	lastError            atomic.Pointer[string]
	generation           atomic.Uint64
	revision             atomic.Uint64
	queue                chan struct{}
	cancel               context.CancelFunc
	done                 chan struct{}
	mutation             sync.Mutex
	reloading            atomic.Bool
}

func NewRuntime(resources, directory string) (*Runtime, error) {
	return NewRuntimeWithDictionaries(resources, directory, nil)
}

// NewRuntimeWithDictionaries uses immutable bundled resources when files is non-nil.
// A nil filesystem preserves disk-backed fixtures and development tooling.
func NewRuntimeWithDictionaries(resources, directory string, files fs.FS) (*Runtime, error) {
	usage, err := NewUserStore(directory)
	if err != nil {
		return nil, err
	}
	r := &Runtime{Resources: resources, Directory: directory, dictionaryFiles: files, Usage: usage, queue: make(chan struct{}, 1), done: make(chan struct{})}
	snapshot, err := r.load(true)
	if err != nil {
		return nil, err
	}
	r.publish(snapshot)
	// Loading builds temporary rows, maps and reports. Reclaim them once here,
	// rather than leaving the startup allocation peak resident while idle.
	debug.FreeOSMemory()
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.worker = NewSyncWorker(usage, r.RequestReload)
	r.worker.Start()
	go r.run(ctx)
	return r, nil
}
func (r *Runtime) publish(snapshot *Snapshot) {
	snapshot.revision = r.revision.Add(1)
	r.current.Store(snapshot)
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
	snapshot.Dictionary.rankStandardLevels(filtered)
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
func (r *Runtime) sourceFiles() ([]string, error) {
	var internal []string
	if r.dictionaryFiles == nil {
		var err error
		internal, err = internalDictionaryPaths(r.Resources)
		if err != nil {
			return nil, err
		}
		internal = append(internal, filepath.Join(r.Resources, "dicts", "wubi86"), filepath.Join(r.Resources, "dicts", "words"), filepath.Join(r.Resources, "dicts", "metadata", "hanzi.tsv"))
	}
	files := []string{
		filepath.Join(r.Directory, "wubi.txt"), filepath.Join(r.Directory, "pinyin.txt"),
		filepath.Join(r.Directory, "manual.txt"), filepath.Join(r.Directory, "excluded.txt"), filepath.Join(r.Directory, "frequencies.txt"), filepath.Join(r.Directory, "settings.json"),
	}
	return append(files, internal...), nil
}
func (r *Runtime) sourceStamp() (string, error) {
	files, err := r.sourceFiles()
	if err != nil {
		return "", err
	}
	var result strings.Builder
	for _, path := range files {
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
func (r *Runtime) load(cleanup bool) (*Snapshot, error) {
	stamp, err := r.sourceStamp()
	if err != nil {
		return nil, err
	}
	var levels map[rune]uint8
	var w, p []dictionaryRow
	if r.dictionaryFiles == nil {
		levels, err = loadStandardLevels(filepath.Join(r.Resources, "dicts", "metadata", "hanzi.tsv"))
		if err == nil {
			w, p, err = loadInternalRows(r.Resources)
		}
	} else {
		var metadata fs.File
		metadata, err = r.dictionaryFiles.Open("metadata/hanzi.tsv")
		if err == nil {
			levels, err = readStandardLevels(metadata)
			metadata.Close()
		}
		if err == nil {
			w, p, err = loadInternalRowsFS(r.dictionaryFiles)
		}
	}
	if err != nil {
		return nil, err
	}
	var internalWords, internalCodes map[string]bool
	if cleanup {
		internalWords = make(map[string]bool)
		internalCodes = make(map[string]bool)
		for _, row := range w {
			internalCodes[row.text+"\t"+row.code] = true
		}
		for _, rows := range [][]dictionaryRow{w, p} {
			for _, row := range rows {
				internalWords[row.text] = true
			}
		}
	}
	userWubi, err := loadOptionalRows(filepath.Join(r.Directory, "wubi.txt"), false)
	if err != nil {
		return nil, err
	}
	userPinyin, err := loadOptionalRows(filepath.Join(r.Directory, "pinyin.txt"), true)
	if err != nil {
		return nil, err
	}
	w = appendDictionaryRows(w, userWubi)
	p = appendDictionaryRows(p, userPinyin)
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
	dictionary, report := mergeDictionaryRows(w, p, user, enabled)
	dictionary.standardLevels = levels
	if after, err := r.sourceStamp(); err != nil || after != stamp {
		return nil, fmt.Errorf("加载时词库发生变化，请再次手动重新加载词库")
	}
	if cleanup {
		changed, err := r.Usage.cleanDictionaryFiles(internalWords, internalCodes)
		if err != nil {
			user.Issues = append(user.Issues, "清理个人词库失败："+err.Error())
		}
		if changed {
			return r.load(false)
		}
	}
	if err := report.Write(filepath.Join(r.Directory, "tmp")); err != nil {
		user.Issues = append(user.Issues, "无法写入合并报告："+err.Error())
	}
	if err := AtomicWrite(filepath.Join(r.Directory, "tmp/dictionary-load-issues.log"), []byte(strings.Join(user.Issues, "\n"))); err != nil {
		user.Issues = append(user.Issues, err.Error())
	}
	return &Snapshot{Dictionary: dictionary, User: user, Report: report.Summary()}, nil
}
func (r *Runtime) run(ctx context.Context) {
	defer close(r.done)
	var saveTimer *time.Timer
	var saveDue <-chan time.Time
	defer func() {
		if saveTimer != nil {
			saveTimer.Stop()
		}
	}()
	armSave := func(delay time.Duration) {
		if saveTimer == nil {
			saveTimer = time.NewTimer(delay)
		} else {
			if !saveTimer.Stop() {
				select {
				case <-saveTimer.C:
				default:
				}
			}
			saveTimer.Reset(delay)
		}
		saveDue = saveTimer.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.Usage.changed:
			if delay, pending := r.Usage.saveDelay(time.Now()); pending {
				armSave(delay)
			}
		case <-saveDue:
			saveDue = nil
			if delay, pending := r.Usage.saveDelay(time.Now()); pending {
				if delay > 0 {
					armSave(delay)
				} else if err := r.Usage.Save(); err != nil {
					r.setError(err)
					armSave(time.Minute)
				}
			}
		case <-r.queue:
			r.reloading.Store(true)
			generation := r.generation.Load()
			snapshot, err := r.load(false)
			r.mutation.Lock()
			if generation == r.generation.Load() {
				if err == nil {
					// Disk I/O is serialized separately from Record/Rank.
					usageErr := r.Usage.reloadCounts()
					if usageErr == nil {
						r.publish(snapshot)
					} else {
						err = usageErr
					}
				}
				r.setError(err)
			}
			r.mutation.Unlock()
			debug.FreeOSMemory()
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
	r.Usage.record(word, true)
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
	r.Usage.syncDirty()
	old := r.Snapshot()
	r.publish(&Snapshot{Dictionary: old.Dictionary, User: user, Report: old.Report})
	r.RequestReload()
	return nil
}
func (r *Runtime) Close() error { r.worker.Stop(); r.cancel(); <-r.done; return r.Usage.Save() }
