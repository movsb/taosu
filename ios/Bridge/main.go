//go:build cgo

package main

/*
#include <stdint.h>
#include <stdlib.h>
typedef void (*TaosuSyncCallback)(const char *, int);
static inline void syncResult(TaosuSyncCallback callback, const char *revision, int success) {
	callback(revision, success);
}
*/
import "C"

import (
	"encoding/json"
	"runtime/debug"
	"sync"
	"unsafe"

	"taosu/core"
	"taosu/core/unicodesearch"
	"taosu/dicts"
	"taosu/ios/mobile"
)

var state struct {
	sync.Mutex
	once       sync.Once
	dictionary *core.Dictionary
	keyboard   *core.Keyboard
	err        error
	next       uint64
	engines    map[uint64]*mobile.Engine
}

//export TaosuCreate
func TaosuCreate(directory *C.char) C.uint64_t {
	state.Lock()
	defer state.Unlock()
	state.once.Do(func() {
		debug.SetMemoryLimit(24 << 20)
		state.dictionary, state.err = core.LoadBundledDictionary(dicts.Files)
		if state.err == nil && C.GoString(directory) != "" {
			state.keyboard, _ = core.NewKeyboard(state.dictionary, C.GoString(directory))
		}
		state.engines = make(map[uint64]*mobile.Engine)
		debug.FreeOSMemory()
	})
	if state.err != nil {
		return 0
	}
	state.next++
	var engine *mobile.Engine
	if state.keyboard != nil {
		engine = mobile.NewKeyboard(state.keyboard)
	} else {
		engine = mobile.NewDictionary(state.dictionary)
	}
	state.engines[state.next] = engine
	return C.uint64_t(state.next)
}

//export TaosuSync
func TaosuSync(data *C.char, callback C.TaosuSyncCallback) *C.char {
	k := state.keyboard
	if k == nil {
		if data == nil {
			return nil
		}
		return C.CString("本地存储不可用")
	}
	if data == nil || callback == nil {
		k.Worker.Stop()
		return nil
	}
	err := k.StartSync(C.GoString(data), func(revision string, success bool) {
		value := C.CString(revision)
		defer C.free(unsafe.Pointer(value))
		var ok C.int
		if success {
			ok = 1
		}
		C.syncResult(callback, value, ok)
	})
	if err != nil {
		return C.CString(err.Error())
	}
	return nil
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

//export TaosuSearchUnicode
func TaosuSearchUnicode(query *C.char) *C.char {
	results, err := mobile.SearchUnicode(C.GoString(query))
	reply := struct {
		Results []unicodesearch.Result `json:"results"`
		Error   string                 `json:"error,omitempty"`
	}{Results: results}
	if err != nil {
		reply.Error = err.Error()
	}
	data, encodeErr := json.Marshal(reply)
	if encodeErr != nil {
		return C.CString(`{"results":[],"error":"查询结果编码失败"}`)
	}
	return C.CString(string(data))
}

//export TaosuEmojiGroups
func TaosuEmojiGroups() *C.char {
	groups, err := unicodesearch.EmojiGroups()
	reply := struct {
		Groups []unicodesearch.EmojiGroup `json:"groups"`
		Error  string                     `json:"error,omitempty"`
	}{Groups: groups}
	if err != nil {
		reply.Error = err.Error()
	}
	data, encodeErr := json.Marshal(reply)
	if encodeErr != nil {
		return C.CString(`{"groups":[],"error":"表情结果编码失败"}`)
	}
	return C.CString(string(data))
}

func main() {}
