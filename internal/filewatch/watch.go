// Package filewatch waits for native filesystem notifications without polling.
package filewatch

import (
	"path/filepath"
	"sync"
)

type Watcher struct {
	Events chan struct{}
	Errors chan error
	stop   func()
	once   sync.Once
}

func (w *Watcher) Close() { w.once.Do(w.stop) }
func (w *Watcher) notify() {
	select {
	case w.Events <- struct{}{}:
	default:
	}
}
func (w *Watcher) fail(err error) {
	select {
	case w.Errors <- err:
	default:
	}
}
func directories(paths []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, path := range paths {
		directory := filepath.Dir(path)
		if !seen[directory] {
			seen[directory] = true
			result = append(result, directory)
		}
	}
	return result
}
