package filewatch

import (
	"fmt"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var findFirst = kernel.NewProc("FindFirstChangeNotificationW")
var findNext = kernel.NewProc("FindNextChangeNotification")
var findClose = kernel.NewProc("FindCloseChangeNotification")
var createEvent = kernel.NewProc("CreateEventW")
var setEvent = kernel.NewProc("SetEvent")
var waitMultiple = kernel.NewProc("WaitForMultipleObjects")

func New(paths []string) (*Watcher, error) {
	stop, _, err := createEvent.Call(0, 1, 0, 0)
	if stop == 0 {
		return nil, err
	}
	handles := []uintptr{stop}
	cleanup := func() {
		for _, handle := range handles[1:] {
			findClose.Call(handle)
		}
		syscall.CloseHandle(syscall.Handle(stop))
	}
	for _, directory := range directories(paths) {
		path, err := syscall.UTF16PtrFromString(directory)
		if err != nil {
			cleanup()
			return nil, err
		}
		// Direct children only: reports and lock files in tmp must not wake us.
		handle, _, err := findFirst.Call(uintptr(unsafe.Pointer(path)), 0, 0x01|0x02|0x04|0x08|0x10)
		if handle == ^uintptr(0) {
			cleanup()
			return nil, err
		}
		handles = append(handles, handle)
	}
	w := &Watcher{Events: make(chan struct{}, 1), Errors: make(chan error, 1)}
	done := make(chan struct{})
	w.stop = func() { setEvent.Call(stop); <-done }
	go func() {
		defer close(done)
		defer cleanup()
		for {
			index, _, err := waitMultiple.Call(uintptr(len(handles)), uintptr(unsafe.Pointer(&handles[0])), 0, 0xffffffff)
			if index == 0 {
				return
			}
			if index >= uintptr(len(handles)) {
				w.fail(fmt.Errorf("等待词库变化失败：%w", err))
				return
			}
			if ok, _, err := findNext.Call(handles[index]); ok == 0 {
				w.fail(err)
				return
			}
			w.notify()
		}
	}()
	return w, nil
}
