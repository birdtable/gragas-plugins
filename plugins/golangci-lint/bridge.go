package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The plugin SDK speaks contract 3. This file speaks contract 4 over it, and goes when the SDK speaks contract 4:
// build and compare are answered here, and plan, entries, findings and rank are handed to the SDK.
//
// Those four differ between the two contracts in optional members alone. plan's independent, entries' except,
// findings' read and a read step's names are never said: the manifest needs none of the features that carry them,
// and no step asks for names. result's paths and left_out are of a read with names, so a request that holds one is
// answered bug and not read without it.

const (
	contractServed = 4
	contractSDK    = 3

	maxRequest  = 32 << 20
	maxResponse = 16 << 20
)

// serve answers one request. It returns 0 when the answer was written, and 1 when it was not.
func serve(in io.Reader, out io.Writer, p *plug, sdk plugin.Plugin) int {
	raw, err := io.ReadAll(io.LimitReader(in, maxRequest+1))
	if err != nil {
		return write(out, failed(wire.CodeBug, "the request could not be read: "+err.Error(), ""))
	}
	env, number, op, body, ok := readEnvelope(raw)
	if !ok || len(raw) > maxRequest {
		// The SDK says what is wrong with it: each of its checks of an envelope comes before its check of the number.
		return plugin.ServeIO(bytes.NewReader(raw), out, sdk)
	}
	if number != contractServed {
		return write(out, failed(wire.CodeUnsupported, "this plugin is written for contract 4", ""))
	}
	switch op {
	case "plan", "entries", "findings", "rank":
		if at := namesRead(body); at != "" {
			return write(out, failed(wire.CodeBug, "this plugin asks no read of names, and the request holds the answer of one", at))
		}
		env["contract"] = json.RawMessage(`3`)
		asSDK, err := json.Marshal(env)
		if err != nil {
			return write(out, failed(wire.CodeBug, "the request could not be handed on: "+err.Error(), ""))
		}
		return plugin.ServeIO(bytes.NewReader(asSDK), out, sdk)
	case "build":
		return write(out, answer(body, p.build, finishBuild,
			"tool_version", "version_from", "inputs", "places", "packages", "own", "left_out", "level", "changed", "shown"))
	case "compare":
		return write(out, answer(body, p.compare, finishCompare, "tool_version", "packages", "built", "own", "results"))
	}
	return write(out, failed(wire.CodeUnsupported, "this plugin does not provide the operation "+op, ""))
}

// readEnvelope reads the four members of a request. False is a request the SDK answers bug.
func readEnvelope(raw []byte) (env map[string]json.RawMessage, number int, op string, body json.RawMessage, ok bool) {
	if json.Unmarshal(raw, &env) != nil || env == nil {
		return nil, 0, "", nil, false
	}
	for _, k := range []string{"contract", "features", "op", "body"} {
		if v, held := env[k]; !held || string(bytes.TrimSpace(v)) == "null" {
			return nil, 0, "", nil, false
		}
	}
	var features []string
	body = bytes.TrimSpace(env["body"])
	if json.Unmarshal(env["contract"], &number) != nil || json.Unmarshal(env["features"], &features) != nil ||
		json.Unmarshal(env["op"], &op) != nil || len(body) == 0 || body[0] != '{' {
		return nil, 0, "", nil, false
	}
	return env, number, op, body, true
}

// namesRead is the pointer of the first member of a gathered result that only a read with names has, or "".
func namesRead(body json.RawMessage) string {
	var b struct {
		Have []map[string]json.RawMessage `json:"have"`
	}
	if json.Unmarshal(body, &b) != nil {
		return "" // the SDK says why it does not read
	}
	for _, r := range b.Have {
		for _, k := range []string{"paths", "left_out"} {
			if _, held := r[k]; held {
				return "/have"
			}
		}
	}
	return ""
}

// answer decodes the body of build or compare, holds it to its required members and the tool version range, calls the
// operation and finishes its answer. A member it does not know is ignored, as the SDK ignores it.
func answer[Req interface{ version() string }, Resp any](body json.RawMessage, call func(Req) (Resp, error),
	finish func(*Resp), required ...string) (out wire.Response) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(body, &members); err != nil {
		return failed(wire.CodeBug, "the request body does not read: "+err.Error(), "/body")
	}
	for _, k := range required {
		if v, held := members[k]; !held || string(bytes.TrimSpace(v)) == "null" {
			return failed(wire.CodeBug, "the body has no "+k, "/"+k)
		}
	}
	var req Req
	if err := json.Unmarshal(body, &req); err != nil {
		return failed(wire.CodeBug, "the request body does not read: "+err.Error(), "/body")
	}
	if err := served(req.version()); err != nil {
		return failed(wire.CodeUnsupported, err.Error(), "")
	}
	defer func() {
		if r := recover(); r != nil {
			out = failed(wire.CodeBug, "the plugin panicked", "")
		}
	}()
	resp, err := call(req)
	if err != nil {
		var we *wire.Error
		if errors.As(err, &we) && slices.Contains([]wire.Code{wire.CodeUnsupported, wire.CodeRefused, wire.CodeBug}, we.Code) {
			return failed(we.Code, we.Message, we.Path)
		}
		return failed(wire.CodeBug, err.Error(), "")
	}
	finish(&resp)
	b, err := encodeJSON(resp)
	if err != nil {
		return failed(wire.CodeBug, "the answer could not be written as JSON: "+err.Error(), "")
	}
	return wire.Response{OK: b}
}

// served is nil for a tool version in the range.
func served(version string) error {
	r, err := declarative.ParseRange(toolVersions)
	if err != nil {
		return err
	}
	if in, err := declarative.InRange(r, version); err != nil || !in {
		return errors.New("this plugin serves golangci-lint " + toolVersions)
	}
	return nil
}

func (r buildRequest) version() string   { return r.ToolVersion }
func (r compareRequest) version() string { return r.ToolVersion }

// finishBuild writes each list of folders as a list: a decision for everywhere has none, and the contract takes no null.
func finishBuild(r *buildResponse) {
	for i := range r.NotDone {
		if r.NotDone[i].Folders == nil {
			r.NotDone[i].Folders = []string{}
		}
		r.NotDone[i].Why = clipped(r.NotDone[i].Why, 1024)
	}
}

func finishCompare(r *compareResponse) {
	for i := range r.Lines {
		if r.Lines[i].Folders == nil {
			r.Lines[i].Folders = []string{}
		}
	}
}

// clipped is s in at most n bytes, cut between two characters.
func clipped(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func failed(code wire.Code, message, path string) wire.Response {
	if len(path) > 1024 {
		path = ""
	}
	return wire.Response{Error: &wire.Error{Code: code, Message: clipped(message, 2048), Path: path}}
}

// encodeJSON writes v as the SDK writes an answer: one document and one newline, with no HTML escaping.
func encodeJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return b.Bytes(), err
}

func write(out io.Writer, resp wire.Response) int {
	b, err := encodeJSON(resp)
	if err != nil || len(b) > maxResponse {
		b, _ = encodeJSON(failed(wire.CodeBug, "the answer could not be written, or is over the 16 MiB a response may be", ""))
	}
	if _, err := out.Write(b); err != nil {
		return 1
	}
	return 0
}
