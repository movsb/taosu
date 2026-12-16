// Package filelock provides nonblocking OS locks compatible with the native hosts.
package filelock

import (
	"os"
	"path/filepath"
)

type Lock struct{ file *os.File }

func Acquire(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		f.Close()
		return nil, err
	}
	return &Lock{f}, nil
}
func (l *Lock) Close() error { return l.file.Close() }
