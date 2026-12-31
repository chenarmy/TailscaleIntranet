package main

/*
#include <stdlib.h>
*/
import "C"
import (
	"encoding/json"
	"fmt"
	"unsafe"

	"tsnet-bridge/core"
)

func runSafe(fn func() core.StatusSnapshot) (snap core.StatusSnapshot) {
	defer func() {
		if r := recover(); r != nil {
			snap = core.StatusSnapshot{
				BackendState: "Stopped",
				IPs:          []string{},
				Peers:        []core.PeerInfo{},
				Error:        fmt.Sprintf("tsnet panic: %v", r),
			}
		}
	}()
	return fn()
}

//export tsnet_start
func tsnet_start(reqJSON *C.char) *C.char {
	return C.CString(runSafe(func() core.StatusSnapshot {
		var req core.StartRequest
		if reqJSON != nil {
			raw := C.GoString(reqJSON)
			if err := json.Unmarshal([]byte(raw), &req); err != nil {
				return core.StatusSnapshot{
					BackendState: "Stopped",
					IPs:          []string{},
					Peers:        []core.PeerInfo{},
					Error:        "invalid start request JSON: " + err.Error(),
				}
			}
		}
		return core.DefaultManager.Start(req)
	}).MarshalJSONString())
}

//export tsnet_status
func tsnet_status() *C.char {
	return C.CString(runSafe(core.DefaultManager.Status).MarshalJSONString())
}

//export tsnet_stop
func tsnet_stop() *C.char {
	return C.CString(runSafe(core.DefaultManager.Stop).MarshalJSONString())
}

//export tsnet_logout
func tsnet_logout() *C.char {
	return C.CString(runSafe(core.DefaultManager.Logout).MarshalJSONString())
}

//export tsnet_free
func tsnet_free(ptr *C.char) {
	if ptr != nil {
		C.free(unsafe.Pointer(ptr))
	}
}

func main() {}
