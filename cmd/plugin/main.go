package main

// #include "abi.h"
import "C"

import (
	"cpa-client-usage/internal/plugin"
	"errors"
	"unsafe"
)

var runtime = plugin.Runtime{Host: callHost}

func main() {}

//export cliproxy_plugin_init
func cliproxy_plugin_init(host *C.cliproxy_host_api, api *C.cliproxy_plugin_api) C.int {
	if host == nil || api == nil || host.abi_version != 1 {
		return 1
	}
	C.cu_set_host(host)
	api.abi_version = 1
	api.call = C.cliproxy_plugin_call_fn(C.cliproxyPluginCall)
	api.free_buffer = C.cliproxy_plugin_free_fn(C.cliproxyPluginFree)
	api.shutdown = C.cliproxy_plugin_shutdown_fn(C.cliproxyPluginShutdown)
	return 0
}

//export cliproxyPluginCall
func cliproxyPluginCall(method *C.char, request *C.uint8_t, n C.size_t, response *C.cliproxy_buffer) C.int {
	if response == nil {
		return 1
	}
	response.ptr = nil
	response.len = 0
	if method == nil || uint64(n) > 16*1024*1024 || n > 0 && request == nil {
		return 1
	}
	var raw []byte
	if n > 0 {
		raw = C.GoBytes(unsafe.Pointer(request), C.int(n))
	}
	out := runtime.Call(C.GoString(method), raw)
	if len(out) == 0 {
		return 1
	}
	response.ptr = C.CBytes(out)
	response.len = C.size_t(len(out))
	return 0
}

//export cliproxyPluginFree
func cliproxyPluginFree(p unsafe.Pointer, n C.size_t) {
	if p != nil {
		C.free(p)
	}
}

//export cliproxyPluginShutdown
func cliproxyPluginShutdown() { runtime.Close() }

func callHost(method string, raw []byte) ([]byte, error) {
	m := C.CString(method)
	defer C.free(unsafe.Pointer(m))
	var p *C.uint8_t
	if len(raw) > 0 {
		p = (*C.uint8_t)(C.CBytes(raw))
		defer C.free(unsafe.Pointer(p))
	}
	var out C.cliproxy_buffer
	if C.cu_call_host(m, p, C.size_t(len(raw)), &out) != 0 {
		return nil, errors.New("host callback failed")
	}
	if out.ptr == nil {
		return nil, errors.New("empty host callback")
	}
	defer C.cu_free_host(out.ptr, out.len)
	if uint64(out.len) > 16*1024*1024 {
		return nil, errors.New("host response too large")
	}
	return C.GoBytes(out.ptr, C.int(out.len)), nil
}
