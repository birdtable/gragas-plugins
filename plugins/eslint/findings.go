package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// unusedDirective is how ESLint's own messages of reportUnusedDisableDirectives open: a disable comment that
// silences nothing, and an enable comment with no disable before it. ESLint gives them no ruleId.
var unusedDirective = []string{"Unused eslint-disable directive", "Unused eslint-enable directive"}

// waiverCited is the justification of a disable comment written in the form of plugin.json's waive.
var waiverCited = regexp.MustCompile(`^gragas waiver \S`)

// Findings is the declarative read of every file's result of a run, each finding on its file, with what ESLint prints
// that is no rule's finding. An unused directive
// is a finding of the setting that reports it. A file ESLint could not parse, and any other message with no ruleId,
// answers that the tool did not run, with ESLint's words: it is no finding of a rule, and the file is not clean. The finding of a ban
// takes its key from the mark in its message, and one with no mark keeps the plain key.
func (e Eslint) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	named, why, err := keyed(req)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	if why != "" {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	resp, err := e.everyFile(named)
	if err != nil {
		return resp, err
	}
	for i, f := range resp.Findings {
		if m := foundMark.FindStringSubmatch(f.Message); m != nil && slices.Contains(banRules, coreRule(f.Key)) {
			resp.Findings[i].Key = coreRule(f.Key) + ":" + m[1]
		}
	}
	slices.SortStableFunc(resp.Findings, func(a, b wire.Finding) int {
		for _, c := range []int{strings.Compare(a.Path, b.Path), a.Line - b.Line, a.Column - b.Column, strings.Compare(a.Key, b.Key)} {
			if c != 0 {
				return c
			}
		}
		return strings.Compare(a.Message, b.Message)
	})
	return resp, nil
}

// everyFile is the declarative read of each result of the run's output, with the result's filePath on its findings.
// The adapter's output form reads the messages of one result and names no path, and a run can lint many files, so
// the read is made once a result. A run or an output that this cannot split is the declarative read's to name.
func (e Eslint) everyFile(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	at, files := results(req)
	if files == nil {
		return e.Plugin.Findings(req)
	}
	all := wire.FindingsResponse{Ran: true, Findings: []wire.Finding{}}
	linted := map[string]bool{}
	outside := false
	for _, f := range files {
		var path string
		if json.Unmarshal(f["filePath"], &path) != nil || path == "" {
			return wire.FindingsResponse{}, plugin.Unreadablef("/have", "a result of eslint names no filePath")
		}
		data, err := json.Marshal([]map[string]json.RawMessage{f})
		if err != nil {
			return wire.FindingsResponse{}, err
		}
		one := req
		one.Have = slices.Clone(req.Have)
		one.Have[at].Stdout = &wire.Bytes{Data: data}
		// The exit is the whole run's and is judged once, below: a clean file of a run that exited 1 is not an unread run.
		one.Have[at].Exit = new(int)
		resp, err := e.Plugin.Findings(one)
		if err != nil || !resp.Ran {
			return resp, err
		}
		at := cut(path, req.Scratch)
		linted[at] = true
		outside = outside || at == path
		for _, found := range resp.Findings {
			found.Path = at
			all.Findings = append(all.Findings, found)
		}
	}
	for _, fixture := range req.Fixtures {
		if !linted[strings.TrimPrefix(fixture, "./")] {
			why := "eslint answered for no result of " + fixture + ", so it was not linted"
			if outside {
				why = "eslint named a file that is not under the scratch folder as the run named it (it may print the folder's resolved name), so " + fixture + " is not known to be linted"
			}
			return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
		}
	}
	if exit := *req.Have[at].Exit; exit != 0 && len(all.Findings) == 0 {
		why := fmt.Sprintf("eslint exited %d and no finding was read from its output, so it did not run", exit)
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	return all, nil
}

// cut is path without the scratch folder. Where the folder is a Windows one, with a drive letter or a share name, \ is
// read as / in both before the cut: the request names the folder with / and eslint prints \. A path that is not under
// the folder is as it was.
func cut(path, dir string) string {
	d := strings.ReplaceAll(dir, `\`, "/")
	if !strings.HasPrefix(d, "//") && (len(d) < 2 || d[1] != ':') {
		return scratch.Path(path, dir)
	}
	p := strings.ReplaceAll(path, `\`, "/")
	if at := scratch.Path(p, d); at != p {
		return at
	}
	return path
}

// results is where the run stands in have and its output's results, or none where the run did not end as one that
// linted or its output is not a list of results.
func results(req wire.FindingsRequest) (int, []map[string]json.RawMessage) {
	at := -1
	for i, r := range req.Have {
		if r.Kind == wire.KindRun {
			at = i
		}
	}
	if at < 0 {
		return at, nil
	}
	run := req.Have[at]
	if run.Exit == nil || *run.Exit < 0 || *run.Exit > 1 || run.Stdout == nil || (run.Cut != nil && *run.Cut) {
		return at, nil
	}
	var files []map[string]json.RawMessage
	if json.Unmarshal(run.Stdout.Data, &files) != nil {
		return at, nil
	}
	return at, files
}

const (
	noRuleWhy     = "eslint printed a message of no rule, which is no finding and not a clean file: "
	unmatchedFile = "File ignored because no matching configuration was supplied."
)

// onlyUnmatched says that no object of the config takes the file, so ESLint linted nothing of it. A .css file is the
// stylesheet a pair of the Tailwind rules holds beside the file it judges.
func onlyUnmatched(messages []any) bool {
	if len(messages) != 1 {
		return false
	}
	msg, ok := messages[0].(object)
	return ok && msg["ruleId"] == nil && msg["fatal"] != true && text(msg, "message") == unmatchedFile
}

// keyed is the request with a key on every message of the run that has no ruleId, or why the run is not one, where a
// message can have none. A run that did not end as one that linted, and output that is not the JSON formatter's, are left for the
// declarative read to name.
func keyed(req wire.FindingsRequest) (wire.FindingsRequest, string, error) {
	at := -1
	for i, r := range req.Have {
		if r.Kind == wire.KindRun {
			at = i
		}
	}
	if at < 0 {
		return req, "", nil
	}
	run := req.Have[at]
	if run.Exit == nil || *run.Exit < 0 || *run.Exit > 1 || run.Stdout == nil || (run.Cut != nil && *run.Cut) {
		return req, "", nil
	}
	var files []map[string]any
	dec := json.NewDecoder(bytes.NewReader(run.Stdout.Data))
	dec.UseNumber()
	if dec.Decode(&files) != nil {
		return req, "", nil
	}
	changed, linted, dropped := false, false, false
	for _, f := range files {
		messages, _ := f["messages"].([]any)
		switch path, _ := f["filePath"].(string); {
		case !onlyUnmatched(messages):
			linted = true
		case strings.HasSuffix(path, ".css"):
			messages = []any{}
			f["messages"], changed, dropped = messages, true, true
		}
		if told := silenced(f); len(told) > 0 {
			messages = append(slices.Clone(messages), told...)
			f["messages"], changed = messages, true
		}
		delete(f, "suppressedMessages")
		for _, m := range messages {
			msg, ok := m.(object)
			if !ok {
				continue
			}
			said := text(msg, "message")
			switch {
			case msg["fatal"] == true:
				return req, "eslint could not read the file, so it was not linted: " + said, nil
			case msg["ruleId"] != nil:
			case slices.ContainsFunc(unusedDirective, func(p string) bool { return strings.HasPrefix(said, p) }):
				msg["ruleId"], changed = directivesKey, true
			default:
				return req, noRuleWhy + said, nil
			}
		}
	}
	if dropped && !linted {
		return req, noRuleWhy + unmatchedFile, nil
	}
	if !changed {
		return req, "", nil
	}
	data, err := marshal(files)
	if err != nil {
		return req, "", err
	}
	req.Have = slices.Clone(req.Have)
	req.Have[at].Stdout = &wire.Bytes{Data: data}
	return req, "", nil
}

// silenced is the messages of one result that ESLint suppressed, each saying so after its own words, so that a ban's
// mark stays where it is read. A waiver cited in a comment is said too and takes nothing away: whether it stands is not
// seen here.
func silenced(file map[string]any) []any {
	suppressed, _ := file["suppressedMessages"].([]any)
	var out []any
	for _, m := range suppressed {
		msg, ok := m.(object)
		if !ok {
			continue
		}
		msg["message"] = text(msg, "message") + " (silenced by " + silencedBy(msg) + ")"
		delete(msg, "suppressions")
		out = append(out, msg)
	}
	return out
}

// silencedBy names what suppressed the message: the suppressions file, or a disable comment with the waiver it cites.
func silencedBy(msg object) string {
	all, _ := msg["suppressions"].([]any)
	by := "a disable comment"
	for _, s := range all {
		one, ok := s.(object)
		switch {
		case !ok:
		case text(one, "kind") == "file":
			return "the suppressions file"
		case waiverCited.MatchString(text(one, "justification")):
			by = "a disable comment: " + text(one, "justification")
		}
	}
	return by
}
