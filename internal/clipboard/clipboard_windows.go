package clipboard

import (
	"fmt"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")

func ReadText() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	opened, _, err := user32.NewProc("OpenClipboard").Call(0)
	if opened == 0 {
		return "", err
	}
	defer user32.NewProc("CloseClipboard").Call()
	handle, _, _ := user32.NewProc("GetClipboardData").Call(13) // CF_UNICODETEXT
	if handle == 0 {
		return "", fmt.Errorf("剪贴板中没有文本")
	}
	size, _, _ := kernel32.NewProc("GlobalSize").Call(handle)
	if size == 0 {
		return "", nil
	}
	address, _, err := kernel32.NewProc("GlobalLock").Call(handle)
	if address == 0 {
		return "", err
	}
	defer kernel32.NewProc("GlobalUnlock").Call(handle)
	count := min(size/2, 1025)
	units := unsafe.Slice((*uint16)(unsafe.Pointer(address)), int(count))
	for i, unit := range units {
		if unit == 0 {
			return string(utf16.Decode(units[:i])), nil
		}
	}
	return "", fmt.Errorf("剪贴板文本过长")
}
