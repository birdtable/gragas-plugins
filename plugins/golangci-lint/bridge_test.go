package main

import (
	"bytes"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ask serves one request and reads the answer.
func ask(t *testing.T, contract int, op, body string) wire.Response {
	t.Helper()
	p := newTest(t)
	req := `{"contract":` + strconv.Itoa(contract) + `,"features":[],"op":"` + op + `","body":` + body + `}`
	var out bytes.Buffer
	if code := serve(bytes.NewReader([]byte(req)), &out, p, p); code != 0 {
		t.Fatalf("serve %d", code)
	}
	var resp wire.Response
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	return resp
}

const (
	rankBody  = `{"tool_version":"2.15.0","pairs":[{"key":"govet","aspect":"value","preset":true,"found":true}]}`
	buildBody = `{"tool_version":"2.15.0","version_from":"installed","inputs":[],"places":{},` +
		`"packages":[{"folder":"","tags":[],"entries":[]}],"own":[],"left_out":[],"level":[],"changed":[],"shown":[]}`
	compareBody = `{"tool_version":"2.15.0","packages":[],"built":[{"path":".golangci.yml","data":{"text":"{}"}}],"own":[],"results":[]}`
)

// Risk: the bridge hands contract 3 to a caller of contract 3, or serves a contract it was not written for.
func TestTheBridgeServesContractFourAlone(t *testing.T) {
	for _, n := range []int{3, 5} {
		for op, body := range map[string]string{"rank": rankBody, "build": buildBody, "compare": compareBody} {
			resp := ask(t, n, op, body)
			if resp.Error == nil || resp.Error.Code != wire.CodeUnsupported {
				t.Errorf("%s of contract %d: %+v, want unsupported", op, n, resp)
			}
		}
	}
}

// Risk: an operation that does not come through. plan, entries and findings are TestCases' requests, which go the
// same way.
func TestEachOperationGoesThroughTheBridge(t *testing.T) {
	for op, body := range map[string]string{"rank": rankBody, "build": buildBody, "compare": compareBody} {
		if resp := ask(t, contractServed, op, body); resp.Error != nil {
			t.Errorf("%s: %+v", op, *resp.Error)
		}
		// A member the contract does not name is ignored, as the SDK ignores it.
		more := `{"of_a_later_contract":true,` + body[1:]
		if resp := ask(t, contractServed, op, more); resp.Error != nil {
			t.Errorf("%s with an unknown member: %+v", op, *resp.Error)
		}
	}
}

func TestWhatTheBridgeDoesNotAnswer(t *testing.T) {
	for _, c := range []struct {
		op, body string
		code     wire.Code
	}{
		{"preset", `{}`, wire.CodeUnsupported},
		{"merge", `{}`, wire.CodeUnsupported},
		{"report", `{}`, wire.CodeUnsupported},
		{"comments", `{}`, wire.CodeUnsupported},
		{"build", `{}`, wire.CodeBug},
		{"compare", `{"tool_version":"2.15.0","packages":[],"built":[],"own":[]}`, wire.CodeBug},
		{"compare", `{"tool_version":"3.0.0","packages":[],"built":[],"own":[],"results":[]}`, wire.CodeUnsupported},
		{"findings", `{"tool_version":"2.15.0","have":[{"paths":[]}]}`, wire.CodeBug},
	} {
		resp := ask(t, contractServed, c.op, c.body)
		if resp.Error == nil || resp.Error.Code != c.code {
			t.Errorf("%s %s: %+v, want %s", c.op, c.body, resp.Error, c.code)
		}
	}
}
