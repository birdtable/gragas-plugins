package main

import (
	"slices"
	"strings"
)

// nodes is the names of Node 22's own modules, the Node the recordings run on: module.builtinModules as derived from the
// lib folder and lib/internal/bootstrap/realm.js of https://github.com/nodejs/node at branch v22.x. A name a newer Node
// adds ends a run as not run until it is added here.
var nodes = strings.Fields(`
_http_agent _http_client _http_common _http_incoming _http_outgoing _http_server _stream_duplex _stream_passthrough
_stream_readable _stream_transform _stream_wrap _stream_writable _tls_common _tls_wrap assert assert/strict async_hooks
buffer child_process cluster console constants crypto dgram diagnostics_channel dns dns/promises domain events fs
fs/promises http http2 https inspector inspector/promises module net os path path/posix path/win32 perf_hooks process
punycode querystring readline readline/promises repl stream stream/consumers stream/promises stream/web string_decoder
sys timers timers/promises tls trace_events tty url util util/types v8 vm wasi worker_threads zlib`)

// prefixed is the modules of Node 22 that are its own only with node: before the name (schemelessBlockList of realm.js).
var prefixed = []string{"sea", "sqlite", "test", "test/reporters"}

// isNodes is whether a resolved name is one of Node's own, with node: or without it. The report may give a prefixed
// module without its node:, and how a dependency was written says which it was (isWritten).
func isNodes(resolved string) bool {
	name := strings.TrimPrefix(resolved, "node:")
	return slices.Contains(nodes, name) || slices.Contains(prefixed, name)
}

// isWritten is whether a dependency, as the file wrote it and as it resolved, is one of Node's own modules.
func isWritten(module, resolved string) bool {
	name := strings.TrimPrefix(resolved, "node:")
	return slices.Contains(nodes, name) || (strings.HasPrefix(module, "node:") && slices.Contains(prefixed, name))
}
