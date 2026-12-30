//go:build cgo

package main

/*
#include <stdint.h>
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"runtime/debug"
	"sync"
	"unsafe"

	"taosu/core"
	"taosu/dicts"
	"taosu/ios/mobile"
)

var state struct {
	sync.Mutex
	once       sync.Once
	dictionary *core.Dictionary
	err        error
	next       uint64
	engines    map[uint64]*mobile.Engine
}

//export TaosuCreate
func TaosuCreate() C.uint64_t {
	state.Lock()
	defer state.Unlock()
	state.once.Do(func() {
		debug.SetMemoryLimit(24 << 20)
		state.dictionary, state.err = core.LoadBundledDictionary(dicts.Files)
		state.engines = make(map[uint64]*mobile.Engine)
		debug.FreeOSMemory()
	})
	if state.err != nil {
		return 0
	}
	state.next++
	state.engines[state.next] = mobile.New(state.dictionary.Lookup)
	return C.uint64_t(state.next)
}

//export TaosuDestroy
func TaosuDestroy(handle C.uint64_t) {
	state.Lock()
	defer state.Unlock()
	delete(state.engines, uint64(handle))
}

//export TaosuRequest
func TaosuRequest(handle C.uint64_t, action *C.char, key C.int, text *C.char) *C.char {
	state.Lock()
	defer state.Unlock()
	response := mobile.Response{Error: "输入会话已关闭"}
	if engine := state.engines[uint64(handle)]; engine != nil {
		if key < 0 || key > 255 {
			response.Error = "无效按键"
		} else {
			response = engine.Request(C.GoString(action), core.Key(key), C.GoString(text))
		}
	}
	data, err := json.Marshal(response)
	if err != nil {
		return C.CString(`{"error":"输入结果编码失败"}`)
	}
	return C.CString(string(data))
}

//export TaosuFree
func TaosuFree(value *C.char) { C.free(unsafe.Pointer(value)) }

func main() {}
