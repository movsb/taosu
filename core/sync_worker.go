package core

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// SyncWorker is shared by desktop and keyboard hosts. Access changes cancel
// in-flight requests. Record never waits for an HTTP request or disk write.
type SyncWorker struct {
	store  *UserStore
	reload func()
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	last   time.Time
}

func NewSyncWorker(s *UserStore, reload func()) *SyncWorker {
	return &SyncWorker{store: s, reload: reload}
}

func (w *SyncWorker) Start() { w.start(nil, false, nil) }

// Keyboard hosts supply their credentials in memory and receive completion
// notifications. Desktop hosts read sync.json when a sync starts.
func (w *SyncWorker) start(config *SyncConfig, force bool, notify func(bool)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.done = make(chan struct{})
	if force {
		w.last = time.Time{}
	}
	go w.run(ctx, w.done, config, notify)
}

func (w *SyncWorker) Stop() {
	w.mu.Lock()
	if w.cancel == nil {
		w.mu.Unlock()
		return
	}
	w.cancel()
	w.cancel = nil
	done := w.done
	w.mu.Unlock()
	<-done
}
func (s *UserStore) RequestSync() {
	select {
	case s.syncNow <- struct{}{}:
	default:
	}
}
func (s *UserStore) syncDirty() {
	select {
	case s.dirty <- struct{}{}:
	default:
	}
}

func (w *SyncWorker) run(ctx context.Context, done chan struct{}, config *SyncConfig, notify func(bool)) {
	defer close(done)
	s := w.store
	w.mu.Lock()
	last := w.last
	delay := time.Until(last.Add(time.Minute))
	w.mu.Unlock()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	var idle <-chan time.Time
	var debounce *time.Timer
	defer func() {
		if debounce != nil {
			debounce.Stop()
		}
	}()
	var backoff time.Duration
	enabled := !last.IsZero()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.syncNow:
		case <-s.dirty:
			if enabled && backoff == 0 {
				if debounce == nil {
					debounce = time.NewTimer(15 * time.Second)
				} else {
					debounce.Reset(15 * time.Second)
				}
				idle = debounce.C
			}
			continue
		case <-timer.C:
		case <-idle:
		}
		idle = nil
		timer.Stop()
		var cfg SyncConfig
		var err error
		if config != nil {
			cfg = *config
		} else {
			err = readJSON(filepath.Join(s.Directory, "sync.json"), &cfg)
		}
		enabled = !os.IsNotExist(err)
		message := "未启用同步"
		if enabled {
			if err == nil {
				var changed bool
				changed, err = s.SyncOnce(ctx, cfg)
				if changed {
					w.reload()
				}
			}
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				backoff = min(5*time.Minute, max(15*time.Second, backoff*2))
				timer.Reset(backoff)
				message = "同步失败，稍后重试"
			} else {
				backoff = 0
				timer.Reset(5 * time.Minute)
				message = "同步成功 " + time.Now().Format("01-02 15:04:05")
			}
			if notify != nil {
				notify(err == nil)
			} else {
				_ = AtomicWrite(filepath.Join(s.Directory, "tmp/sync-status.txt"), []byte(message+"\n"))
			}
		}
		w.mu.Lock()
		if enabled && err == nil {
			w.last = time.Now()
		}
		w.mu.Unlock()
	}
}
