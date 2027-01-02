// Command cpa-gateway-identity is a CLIProxyAPI plugin, built as a C shared
// library. The C interface comes from CLIProxyAPI's examples/plugin/frontend-auth.
package main

/*
#include <stdint.h>
#include <stdlib.h>

typedef struct {
	void* ptr;
	size_t len;
} cliproxy_buffer;

typedef int (*cliproxy_host_call_fn)(void*, const char*, const uint8_t*, size_t, cliproxy_buffer*);
typedef void (*cliproxy_host_free_fn)(void*, size_t);

typedef struct {
	uint32_t abi_version;
	void* host_ctx;
	cliproxy_host_call_fn call;
	cliproxy_host_free_fn free_buffer;
} cliproxy_host_api;

typedef int (*cliproxy_plugin_call_fn)(char*, uint8_t*, size_t, cliproxy_buffer*);
typedef void (*cliproxy_plugin_free_fn)(void*, size_t);
typedef void (*cliproxy_plugin_shutdown_fn)(void);

typedef struct {
	uint32_t abi_version;
	cliproxy_plugin_call_fn call;
	cliproxy_plugin_free_fn free_buffer;
	cliproxy_plugin_shutdown_fn shutdown;
} cliproxy_plugin_api;

extern int cliproxyPluginCall(char*, uint8_t*, size_t, cliproxy_buffer*);
extern void cliproxyPluginFree(void*, size_t);
extern void cliproxyPluginShutdown(void);

// Shutdown does not clear this: CPA never frees the interface, and a reload of the same
// file shares this variable.
static const cliproxy_host_api* host_api;

static void keep_host_api(const cliproxy_host_api* host) {
	host_api = host;
}

static void call_host(const char* method, const uint8_t* request, size_t request_len) {
	cliproxy_buffer response = {NULL, 0};
	if (host_api == NULL || host_api->call == NULL) {
		return;
	}
	host_api->call(host_api->host_ctx, method, request, request_len, &response);
	if (response.ptr != NULL && host_api->free_buffer != NULL) {
		host_api->free_buffer(response.ptr, response.len);
	}
}
*/
import "C"

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	abiVersion         uint32 = 1
	authenticateMethod        = "frontend_auth.authenticate"
)

// version is set by the build with -X main.version=...
var version = "dev"

var secret atomic.Value

var warner = &warnings{write: logWarning}

type envelope struct {
	OK     bool           `json:"ok"`
	Result any            `json:"result,omitempty"`
	Error  *envelopeError `json:"error,omitempty"`
}

type envelopeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func main() {}

//export cliproxy_plugin_init
func cliproxy_plugin_init(host *C.cliproxy_host_api, plugin *C.cliproxy_plugin_api) C.int {
	if plugin == nil {
		return 1
	}
	C.keep_host_api(host)
	plugin.abi_version = C.uint32_t(abiVersion)
	plugin.call = C.cliproxy_plugin_call_fn(C.cliproxyPluginCall)
	plugin.free_buffer = C.cliproxy_plugin_free_fn(C.cliproxyPluginFree)
	plugin.shutdown = C.cliproxy_plugin_shutdown_fn(C.cliproxyPluginShutdown)
	return 0
}

//export cliproxyPluginCall
func cliproxyPluginCall(method *C.char, request *C.uint8_t, requestLen C.size_t, response *C.cliproxy_buffer) C.int {
	if response != nil {
		response.ptr = nil
		response.len = 0
	}
	if method == nil {
		writeResponse(response, failure("", "invalid_method", "method is required"))
		return 1
	}
	name := C.GoString(method)
	// A panic that leaves this function ends the whole CPA process.
	defer func() {
		if recover() != nil {
			writeResponse(response, failure(name, "plugin_error", "the plugin failed"))
		}
	}()
	writeResponse(response, handleMethod(name, C.GoBytes(unsafe.Pointer(request), C.int(requestLen))))
	return 0
}

//export cliproxyPluginFree
func cliproxyPluginFree(ptr unsafe.Pointer, _ C.size_t) {
	C.free(ptr)
}

//export cliproxyPluginShutdown
func cliproxyPluginShutdown() {}

// logWarning writes to CPA's log, which shows the message and drops fields that it
// does not know.
func logWarning(message string) {
	raw, err := json.Marshal(map[string]string{"level": "warn", "message": "gateway-identity: " + message})
	if err != nil {
		return
	}
	method, request := C.CString("host.log"), C.CBytes(raw)
	defer C.free(unsafe.Pointer(method))
	defer C.free(request)
	C.call_host(method, (*C.uint8_t)(request), C.size_t(len(raw)))
}

func handleMethod(method string, request []byte) envelope {
	switch method {
	case "plugin.register", "plugin.reconfigure":
		var in struct {
			ConfigYAML []byte `json:"config_yaml"`
		}
		if err := json.Unmarshal(request, &in); err != nil {
			return failure(method, "invalid_request", "the request is not valid JSON")
		}
		value := secretFrom(in.ConfigYAML)
		secret.Store(value)
		warner.report(settingsProblem(value), time.Now())
		return envelope{OK: true, Result: registration()}
	case "frontend_auth.identifier":
		return envelope{OK: true, Result: map[string]string{"identifier": "gateway"}}
	case authenticateMethod:
		var in struct{ Headers http.Header }
		if err := json.Unmarshal(request, &in); err != nil {
			return failure(method, "invalid_request", "the request is not valid JSON")
		}
		want, _ := secret.Load().(string)
		answer, problem := decide(want, in.Headers)
		warner.report(problem, time.Now())
		return envelope{OK: true, Result: answer}
	default:
		return failure(method, "unknown_method", "unknown method: "+method)
	}
}

// registration describes the plugin to CPA, which refuses one without a name,
// version, author or repository. Schema 7 is the first that can omit the body.
func registration() any {
	return map[string]any{
		"schema_version": 7,
		"metadata": map[string]any{
			"Name":             "Gateway identity",
			"Version":          version,
			"Author":           "jrmatherly",
			"GitHubRepository": "https://github.com/jrmatherly/cpa-gateway-identity",
			"ConfigFields": []map[string]string{{
				"Name":        "secret",
				"Type":        "string",
				"Description": "The value of the x-gateway-token header that your gateway sends, at least 32 characters. Leave it empty to read it from the environment variable " + secretVariable,
			}},
		},
		"capabilities": map[string]bool{
			"frontend_auth_provider":           true,
			"frontend_auth_provider_omit_body": true,
		},
	}
}

// failure answers a call that went wrong. CPA reads an error to an authenticate
// call as "declined", so the plugin says that itself.
func failure(method, code, message string) envelope {
	if method == authenticateMethod {
		return envelope{OK: true, Result: decision{}}
	}
	return envelope{Error: &envelopeError{Code: code, Message: message}}
}

func writeResponse(response *C.cliproxy_buffer, answer envelope) {
	raw, err := json.Marshal(answer)
	if response == nil || err != nil {
		return
	}
	response.ptr = C.CBytes(raw)
	response.len = C.size_t(len(raw))
}
