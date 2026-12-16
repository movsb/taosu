package filewatch

import (
	"errors"
	"os"
	"syscall"
)

func New(paths []string) (*Watcher, error) {
	queue, err := syscall.Kqueue()
	if err != nil {
		return nil, err
	}
	syscall.CloseOnExec(queue)
	reader, writer, err := os.Pipe()
	if err != nil {
		syscall.Close(queue)
		return nil, err
	}
	files := make(map[string]*os.File)
	cleanup := func() {
		for _, file := range files {
			file.Close()
		}
		reader.Close()
		writer.Close()
		syscall.Close(queue)
	}
	var wake syscall.Kevent_t
	syscall.SetKevent(&wake, int(reader.Fd()), syscall.EVFILT_READ, syscall.EV_ADD)
	if _, err := syscall.Kevent(queue, []syscall.Kevent_t{wake}, nil, nil); err != nil {
		cleanup()
		return nil, err
	}
	targets := append(append([]string{}, paths...), directories(paths)...)
	refresh := func() error {
		for _, path := range targets {
			info, err := os.Stat(path)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			if file := files[path]; file != nil {
				old, statErr := file.Stat()
				if err == nil && statErr == nil && os.SameFile(info, old) {
					continue
				}
				file.Close()
				delete(files, path)
			}
			if os.IsNotExist(err) {
				continue
			}
			fd, err := syscall.Open(path, syscall.O_EVTONLY|syscall.O_CLOEXEC, 0)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			file := os.NewFile(uintptr(fd), path)
			var event syscall.Kevent_t
			syscall.SetKevent(&event, fd, syscall.EVFILT_VNODE, syscall.EV_ADD|syscall.EV_CLEAR)
			event.Fflags = syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_DELETE | syscall.NOTE_RENAME | syscall.NOTE_REVOKE
			if _, err := syscall.Kevent(queue, []syscall.Kevent_t{event}, nil, nil); err != nil {
				file.Close()
				return err
			}
			files[path] = file
		}
		return nil
	}
	if err := refresh(); err != nil {
		cleanup()
		return nil, err
	}
	w := &Watcher{Events: make(chan struct{}, 1), Errors: make(chan error, 1)}
	done := make(chan struct{})
	w.stop = func() { _, _ = writer.Write([]byte{1}); <-done }
	go func() {
		defer close(done)
		defer cleanup()
		events := make([]syscall.Kevent_t, 16)
		for {
			n, err := syscall.Kevent(queue, nil, events, nil)
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			if err != nil {
				w.fail(err)
				return
			}
			for _, event := range events[:n] {
				if event.Ident == uint64(reader.Fd()) {
					return
				}
				if event.Flags&syscall.EV_ERROR != 0 {
					w.fail(syscall.Errno(event.Data))
					return
				}
			}
			// Atomic replacement changes the inode. Re-arm files as well as parents.
			if err := refresh(); err != nil {
				w.fail(err)
				return
			}
			w.notify()
		}
	}()
	return w, nil
}
