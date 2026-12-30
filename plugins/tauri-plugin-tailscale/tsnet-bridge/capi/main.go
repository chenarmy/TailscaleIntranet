package main

/*
#include <stdlib.h>
*/
import "C"
import (
	"encoding/json"
	"unsafe"

	"tsnet-bridge/core"
)

//export tsnet_start
func tsnet_start(reqJSON *C.char) *C.char {
	var req core.StartRequest
	if reqJSON != nil {
		raw := C.GoString(reqJSON)
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			snap := core.StatusSnapshot{
				BackendState: "Stopped",
				IPs:          []string{},
				Peers:        []core.PeerInfo{},
				Error:        "invalid start request JSON: " + err.Error(),
			}
			return C.CString(snap.MarshalJSONString())
		}
	}
	return C.CString(core.DefaultManager.Start(req).MarshalJSONString())
}

//export tsnet_status
func tsnet_status() *C.char {
	return C.CString(core.DefaultManager.Status().MarshalJSONString())
}

//export tsnet_stop
func tsnet_stop() *C.char {
	return C.CString(core.DefaultManager.Stop().MarshalJSONString())
}

//export tsnet_logout
func tsnet_logout() *C.char {
	return C.CString(core.DefaultManager.Logout().MarshalJSONString())
}

//export tsnet_free
func tsnet_free(ptr *C.char) {
	if ptr != nil {
		C.free(unsafe.Pointer(ptr))
	}
}

func main() {}
