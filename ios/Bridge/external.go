//go:build cgo

package main

/*
#include <stdlib.h>
typedef void (*TaosuProgress)(const char *);
static inline void sendProgress(TaosuProgress callback, const char *message) {
	if (callback) callback(message);
}
*/
import "C"

import (
	"encoding/json"
	"runtime/debug"
	"unsafe"

	"taosu/ios/lexicon"
)

//export TaosuBuildIndex
func TaosuBuildIndex(directory, path *C.char, download C.int, progress C.TaosuProgress) *C.char {
	defer debug.FreeOSMemory()
	err := lexicon.Update(C.GoString(directory), C.GoString(path), download != 0, func(s string) {
		message := C.CString(s)
		defer C.free(unsafe.Pointer(message))
		C.sendProgress(progress, message)
	})
	if err != nil {
		return C.CString(err.Error())
	}
	return nil
}

//export TaosuLookupIndex
func TaosuLookupIndex(path, code *C.char) *C.char {
	state.Lock()
	k := state.keyboard
	state.Unlock()
	if k == nil {
		return nil
	}
	words := lexicon.Lookup(C.GoString(path), C.GoString(code), k.CanCollect)
	if len(words) == 0 {
		return nil
	}
	data, _ := json.Marshal(words)
	return C.CString(string(data))
}
