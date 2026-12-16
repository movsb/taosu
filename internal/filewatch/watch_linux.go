package filewatch

import (
	"errors"
	"os"
	"syscall"
)

func New(paths []string) (*Watcher, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "taosu-filewatch")
	for _, directory := range directories(paths) {
		if _, err := syscall.InotifyAddWatch(fd, directory, syscall.IN_CREATE|syscall.IN_DELETE|syscall.IN_MODIFY|syscall.IN_MOVED_TO|syscall.IN_MOVED_FROM|syscall.IN_ATTRIB); err != nil {
			file.Close()
			return nil, err
		}
	}
	w := &Watcher{Events: make(chan struct{}, 1), Errors: make(chan error, 1)}
	done := make(chan struct{})
	w.stop = func() { file.Close(); <-done }
	go func() {
		defer close(done)
		defer file.Close()
		buffer := make([]byte, 4096)
		for {
			if _, err := file.Read(buffer); err != nil {
				if !errors.Is(err, os.ErrClosed) {
					w.fail(err)
				}
				return
			}
			w.notify()
		}
	}()
	return w, nil
}
