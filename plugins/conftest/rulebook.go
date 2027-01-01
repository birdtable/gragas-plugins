package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The rulebook's policies run apart from the project's own, in one run with every setting as a flag, so the project's
// conftest.toml changes nothing there. Conftest reads each JSON or YAML file by its ending and hands all of them to a
// policy as one input. The manifest's run line starts the script build writes, which is the same run over the files git
// tracks of those the entries name, with the config and capabilities file build writes; a proof places its own copies of
// both, and never takes an example's.

// capabilities is what a policy of the rulebook may call: OPA 1.21.1's list, without what reaches the network, the
// process, the clock or chance, and with none of Conftest's own functions, two of which read any file.
//
//go:embed capabilities.json
var capabilities []byte

const (
	builtConfig        = "c.toml"
	builtCapabilities  = "caps.json"
	builtScript        = "run.sh"
	placedCapabilities = ".gragas-conftest/capabilities.json"
	placedConfig       = ".gragas-conftest/conftest.toml"
)

// marked is the capabilities file as build writes it: the mark stands on its first line, under a key OPA passes over.
func marked(mark string) string {
	text := strings.TrimSuffix(string(capabilities), "\n") + "\n"
	if mark == "" {
		return text
	}
	var quoted strings.Builder
	enc := json.NewEncoder(&quoted)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(mark)
	return `{"//":` + strings.TrimSuffix(quoted.String(), "\n") + ",\n" + strings.TrimPrefix(text, "{")
}

// runFlags is the words of the rulebook's run, the proof's and the project's alike, but for "--" and what follows.
// Each policy is named by its file: Conftest loads every .rego below a folder, and one a project adds there could take
// the rulebook's failures out with an exception.
func runFlags(config, caps string, policies []string) []string {
	argv := []string{"test", "--config-file", config, "--capabilities", caps}
	for _, p := range policies {
		argv = append(argv, "--policy", p)
	}
	return append(argv, "--parser=", "--combine", "--all-namespaces", "--show-builtin-errors",
		"--no-fail=false", "--ignore=", "--data=", "--update=")
}

// scriptHead is the project's run from git's list up to Conftest. A name is split from the next at a line's end alone,
// no pattern is expanded, and "./" before it keeps "-" and "--no-fail" names. Whatever cannot be judged ends the run red:
// also a file of another ending, which Conftest would read by another parser, one of them a program.
var scriptHead = `[ -n "$names" ] || { echo 'conftest: git names no file of the policies' >&2; exit 1; }
nl='
'
case "$nl$names" in *"$nl\""*) echo 'conftest: git quotes a file name, which is not judged' >&2; exit 1 ;; esac
names=$(printf '%s\n' "$names" | sed 's,^,./,')
IFS=$nl
set -- $names
for n; do
	[ ! -d "$n" ] || { printf 'conftest: %s is a folder, which is not judged\n' "$n" >&2; exit 1; }
	case $n in
	*.json | *.yaml | *.yml) ;;
	*) printf 'conftest: %s is not JSON or YAML by its ending, and is not judged\n' "$n" >&2; exit 1 ;;
	esac
done
` + documents

// documents ends the run red for a YAML file of which Conftest 0.71.1 would read a part alone, without a word. It
// splits documents at "---" with the file's line end, CRLF where the file holds one, on both sides, so any other
// marker or line end leaves what follows unread. One awk reads every file, the names on its input, so no count of
// files is too long for it. A CR is kept on Windows, where an awk may drop it. A file that is not there fails
// Conftest by itself. The one thing awk cannot see, whether the last line of a CRLF file ends in LF or not at all,
// it hands to tail.
//
//go:embed documents.sh
var documents string

const listed = "git -c core.quotePath=false ls-files --"

// scripted is a policy as the script names it: its entries' patterns, each checked by patterned, the list it asks, and
// whether it reads its files by their lines.
type scripted struct {
	name     string
	patterns []string
	list     string
	report   string
	today    bool
	lines    bool
}

// pnpmLicences is the one list the script makes: a fixed word, so no project's or rulebook's text gets into the script.
const pnpmLicences = "pnpm-licences"

// licenceList makes pnpm's list of every project's packages in a folder of its own, which the policy knows by its
// whole path: git's files all start with "./". The project's .pnpmfile.cjs stays out, and no setting of the project's
// narrows the list: the variables keep optional packages in, and a line of pnpm-workspace.yaml starting with "only",
// "dev" or "production" ends the run red, since pnpm 11 keeps that file's "dev" over the variable. No flag asks for
// both kinds of dependency: "--production --dev" leaves one kind out on pnpm 11 and both on pnpm 12.
const licenceList = `[ ! -f pnpm-workspace.yaml ] || ! grep -q -E "^[\"']?(only|dev|production)[\"']?[[:space:]]*:" pnpm-workspace.yaml ||
	{ echo 'conftest: pnpm-workspace.yaml sets only, dev or production, which narrows the licence list: take it out' >&2; exit 1; }
export pnpm_config_ignore_pnpmfile=true pnpm_config_optional=true pnpm_config_dev=null pnpm_config_production=null
pnpm -r licenses list --json >"$lists/pnpm-licences.json" ||
	{ echo 'conftest: pnpm did not list the licences' >&2; exit 1; }
[ -s "$lists/pnpm-licences.json" ] || { echo 'conftest: pnpm listed nothing' >&2; exit 1; }
`

// ownFolder makes the folder for what a run makes itself. A policy knows each file there by its whole path.
const ownFolder = `lists=$(mktemp -d) || exit 1
trap 'rm -rf "$lists"' EXIT
case $lists in /* | [A-Za-z]:/*) ;; *) echo 'conftest: the temporary folder is not named from the root: set TMPDIR to a full path' >&2; exit 1 ;; esac
`

// reportFiles is where each report a policy may ask for stands, below the folder the script runs in.
var reportFiles = map[string]string{
	"agnix":              "reports/agnix.json",
	"dependency-cruiser": "reports/dependency-cruiser.json",
	"go":                 "reports/go.json",
	"lychee":             "reports/lychee.json",
	"node":               "reports/node.xml",
	"playwright":         "reports/playwright.json",
	"vitest":             "reports/vitest.json",
}

// freshReports is the script's look at the reports asked, before it copies them: each is a file of the project's own
// folder reports, not in git, dated no later than now and no earlier than any file git knows or would take. Each
// command's own exit is looked at. The words %[1]s are the reports' paths, and %[2]s leaves every report out of git's
// list of new files.
//
//go:embed fresh-reports.sh
var freshReports string

// copied is how a report gets into the run's folder. Conftest reads a file of one JSON value, and go test writes one a
// line, so Go's lines become an array; a line cut off leaves no JSON. Node's report is XML, which a parser may read
// though it is cut off, so its last line is looked at.
func copied(report, to string) string {
	from := reportFiles[report]
	switch report {
	case "go":
		return `LC_ALL=C awk 'BEGIN { print "[" } NF { if (n++) print ","; print } END { print "]" }' ` + from + ` >"` + to + `" || exit 1` + "\n"
	case "node":
		return `last=$(LC_ALL=C awk '{ sub(/\r$/, "") } NF { l = $0 } END { print l }' ` + from + `) || exit 1
[ "$last" = '</testsuites>' ] || red ` + from + ` 'is cut off: its last line is not </testsuites>'
cp ` + from + ` "` + to + `" || exit 1
`
	}
	return "cp " + from + ` "` + to + `" || exit 1` + "\n"
}

// todayFile writes the day in UTC, which a policy cannot ask for itself: its clock is shut off.
const todayFile = `today=$(LC_ALL=C date -u +%Y-%m-%d) || exit 1
printf '{"today":"%s"}\n' "$today" >"$lists/today.json" || exit 1
`

// extras is the script's part that makes the inputs git's list does not hold, in the folder ownFolder makes, and the
// words that hand them to Conftest.
func extras(ours []scripted) (made, handed string) {
	var reports []string
	licences, today := false, false
	for _, p := range ours {
		licences = licences || p.list == pnpmLicences
		today = today || p.today
		if p.report != "" {
			reports = append(reports, p.report)
		}
	}
	slices.Sort(reports)
	reports = slices.Compact(reports)
	if len(reports) > 0 {
		var paths []string
		others := ""
		for _, w := range slices.Sorted(maps.Keys(reportFiles)) {
			others += " ':(exclude)" + reportFiles[w] + "'"
		}
		for _, w := range reports {
			paths = append(paths, reportFiles[w])
		}
		made += fmt.Sprintf(freshReports, strings.Join(paths, " "), others)
		for _, w := range reports {
			name := "report-" + w + path.Ext(reportFiles[w])
			made += copied(w, "$lists/"+name)
			handed += ` "$lists/` + name + `"`
		}
	}
	// After the reports: nothing pnpm does counts against their age.
	if licences {
		made += licenceList
		handed += ` "$lists/pnpm-licences.json"`
	}
	if today {
		made += todayFile
		handed += ` "$lists/today.json"`
	}
	return made, handed
}

// patternRe is what a pattern may hold: between single quotes in the script none of these ends them, and after
// ":(glob)" none adds another of git's magic words.
var patternRe = regexp.MustCompile(`^[A-Za-z0-9/._*-]+$`)

// patterned is whether p names files below the project's folder: "." or an empty part would name more, ".." others.
func patterned(p string) bool {
	return patternRe.MatchString(p) && !slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool {
		return part == "" || part == "." || part == ".."
	})
}

func pathspecs(patterns []string) string {
	var out strings.Builder
	for _, p := range slices.Compact(slices.Sorted(slices.Values(patterns))) {
		out.WriteString(" ':(glob)" + p + "'")
	}
	return out.String()
}

// script is the start script build writes. Nothing stands in it but the mark, the policies' names and their patterns,
// none of which holds a sign a shell reads between single quotes.
func script(mark string, ours []scripted) string {
	var policies, parsed, lines []string
	list := false
	for _, p := range ours {
		policies = append(policies, presetsDir+"/"+p.name+".rego")
		if p.lines {
			lines = append(lines, p.patterns...)
		} else {
			parsed = append(parsed, p.patterns...)
		}
		list = list || p.list == pnpmLicences
	}
	text := ""
	if mark != "" {
		text = "# " + mark + "\n"
	}
	text += "set -euf\n"
	if parsed != nil {
		text += "names=$(" + listed + pathspecs(parsed) + ")\n"
	}
	if lines != nil {
		text += "texts=$(" + listed + pathspecs(lines) + ")\n"
	}
	// A policy with no file would be green over the other policies' files, without a word.
	if len(ours) > 1 {
		for _, p := range ours {
			text += "[ -n \"$(" + listed + pathspecs(p.patterns) + ")\" ] || echo 'conftest: no file git tracks is one of the policy " + p.name + "' >&2\n"
		}
	}
	flags := runFlags(presetsDir+"/"+builtConfig, presetsDir+"/"+builtCapabilities, policies)
	run := program + " " + strings.Join(flags, " ") + " -- \"$@\""
	made, handed := extras(ours)
	if lines != nil {
		text += ownFolder + textHead(lines)
		handed += ` "$lists/` + textName + `"`
	}
	if parsed != nil {
		text += scriptHead
	} else {
		text += "set --\n"
	}
	switch {
	case handed == "":
		return text + "exec " + run + "\n"
	case lines == nil:
		text += ownFolder
	}
	// No exec: the folder goes when the shell ends, which ends with Conftest's own code.
	return text + made + run + handed + "\n"
}

// said is what build writes above a policy, for the findings and the entries to read. Options are the entry's options
// but for the text, each as stated, and Added says that build ended the text's last line. The text is never said here:
// it is read from below, so that a policy edited under its header gives other options.
type said struct {
	Severity wire.Severity              `json:"severity"`
	Options  map[string]json.RawMessage `json:"options,omitempty"`
	Added    bool                       `json:"added,omitempty"`
}

const headerStart = "# gragas-run: "

func header(h said) string {
	text, _ := json.Marshal(h)
	return headerStart + string(text) + "\n"
}

// built is a policy file of the rulebook, as it stands in the project.
type built struct {
	path, name string
	severity   wire.Severity
	lines      bool
	// options are the entry's options, as the rulebook's binding holds them.
	options wire.Value
}

// split is the policy files that were read: the project's own, and the rulebook's. It refuses a file of the rulebook's
// folder that is not what build writes there, since every file of a package is one policy.
func split(have []wire.Result, fixtures []string) ([]wire.File, []built, error) {
	var theirs []wire.File
	var ours []built
	seen := map[string]bool{}
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			// A proof's files are no policy, and one that lies where policies load from is refused by the plan.
			if !strings.HasSuffix(f.Path, ".rego") || seen[f.Path] || slices.Contains(fixtures, f.Path) {
				continue
			}
			seen[f.Path] = true
			if !strings.HasPrefix(f.Path, presetsDir+"/") {
				theirs = append(theirs, f)
				continue
			}
			p, err := readBuilt("/have", presetsDir+"/", f.Path, f.Data.Text())
			if err != nil {
				return nil, nil, err
			}
			ours = append(ours, p)
		}
	}
	slices.SortFunc(ours, func(a, b built) int { return strings.Compare(a.name, b.name) })
	return theirs, ours, nil
}

// rulebooks parts what was gathered as split does, and adds the rulebook's policies that the config hands in to the
// placed ones, by name. Entries, a proof's plan and its findings all ask here, so they hold the same policies.
//
// The policy folders are read in round 0, or in round 1 after a config with no bytes. Where round 0 read them, no
// policy is taken from a later round: a read of the files' folder gives the handed policies too, which split would take
// for the project's own.
func rulebooks(config []wire.Config, have []wire.Result, fixtures []string) ([]wire.File, []built, error) {
	if !bareConfig(config) {
		have = slices.DeleteFunc(slices.Clone(have), func(r wire.Result) bool { return r.Round > 0 })
	}
	theirs, placed, err := split(have, fixtures)
	if err != nil {
		return nil, nil, err
	}
	given, err := handed(config, placed)
	if err != nil {
		return nil, nil, err
	}
	ours := slices.Concat(placed, given)
	slices.SortFunc(ours, func(a, b built) int { return strings.Compare(a.name, b.name) })
	return theirs, ours, nil
}

// handed is the rulebook's policies among the files of a config, as gragas hands a built file back: a bare
// <name>.rego that starts with the header build writes. Each is held to what a placed one is held to, and a name
// stands once among them and the placed files. A proof places its config beside its files, so a run takes the policy
// from that name.
func handed(config []wire.Config, placed []built) ([]built, error) {
	seen := map[string]bool{}
	for _, p := range placed {
		seen[p.name] = true
	}
	var out []built
	for i, c := range config {
		if c.Data == nil || c.Path != path.Base(c.Path) || !strings.HasSuffix(c.Path, ".rego") {
			continue
		}
		text := c.Data.Text()
		if _, below, _ := strings.Cut(text, "\n"); !strings.HasPrefix(text, headerStart) && !strings.HasPrefix(below, headerStart) {
			continue
		}
		at := fmt.Sprintf("/config/%d/data", i)
		p, err := readBuilt(at, "", c.Path, text)
		if err != nil {
			return nil, err
		}
		if seen[p.name] {
			return nil, plugin.Refusedf(at, "the policy %s is handed in twice", p.name)
		}
		seen[p.name] = true
		out = append(out, p)
	}
	return out, nil
}

// readBuilt is the policy file at name, which is to stand in the folder dir. at is where a refusal points.
func readBuilt(at, dir, name, text string) (built, error) {
	p := built{path: name, name: strings.TrimSuffix(path.Base(name), ".rego")}
	blanked, line, why := blank(text)
	if why != "" {
		return p, plugin.Refusedf(at, "%s line %d: %s", name, line, why)
	}
	h, body, found := readHeader(text)
	if !found || name != dir+p.name+".rego" || !policyName.MatchString(p.name) || regoPackage(blanked) != "gragas."+p.name {
		return p, plugin.Refusedf(at, "%s is not a policy the rulebook wrote; gragas preset --apply writes its files again", name)
	}
	if h.Added {
		body = strings.TrimSuffix(body, "\n")
	}
	options := map[string]any{"rego": body}
	for key, v := range h.Options {
		options[key] = v
	}
	written, err := json.Marshal(options)
	var stated policy
	if err == nil {
		err = json.Unmarshal(written, &stated)
	}
	if err != nil || unserved(stated) != "" {
		return p, plugin.Refusedf(at, "%s states options the rulebook does not write; gragas preset --apply writes its files again", name)
	}
	p.severity, p.lines, p.options = h.Severity, stated.Read == readLines, wire.Value(written)
	return p, nil
}

// readHeader is what a built policy says above its text, and the text. The header is the first line, or the one below
// the mark. It is false where there is none, or one with anything build does not write.
func readHeader(text string) (h said, body string, ok bool) {
	rest, ok := strings.CutPrefix(text, headerStart)
	if !ok {
		_, below, _ := strings.Cut(text, "\n")
		rest, ok = strings.CutPrefix(below, headerStart)
	}
	if !ok {
		return h, "", false
	}
	line, body, _ := strings.Cut(rest, "\n")
	dec := json.NewDecoder(strings.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&h); err != nil || dec.InputOffset() != int64(len(line)) {
		return h, "", false
	}
	for key := range h.Options {
		if !slices.Contains(statedKeys, key) {
			return h, "", false
		}
	}
	return h, body, h.Severity == wire.SeverityError || h.Severity == wire.SeverityWarning
}

// statedKeys are the options a header may state: every one of a policy's but its text.
var statedKeys = []string{"list", "report", "today", "read"}

// own is the policy paths of the config that are the project's.
func own(policy []string) []string {
	var out []string
	for _, p := range policy {
		if p != presetsDir && !strings.HasPrefix(p, presetsDir+"/") {
			out = append(out, p)
		}
	}
	return out
}

// projectRuns is false only where the rulebook's policies are the only ones: Conftest fails a run with none.
func projectRuns(theirs []wire.File, ours []built) bool { return len(theirs) > 0 || len(ours) == 0 }

func readsLines(p built) bool { return p.lines }

func parses(p built) bool { return !p.lines }

// parsedByEnding is whether Conftest reads the file by its ending, as the script holds a project's files to.
func parsedByEnding(f string) bool {
	return slices.Contains([]string{".json", ".yaml", ".yml"}, path.Ext(f))
}

// ofTheRun is whether a proof's file stands for one the script makes in the run, which no document of the files' text
// holds.
func ofTheRun(f string) bool {
	name := path.Base(f)
	if name == "today.json" || name == pnpmLicences+".json" {
		return true
	}
	for word, at := range reportFiles {
		if name == "report-"+word+path.Ext(at) {
			return true
		}
	}
	return false
}

// rulebookSteps is the one run over the rulebook's policies. "--" ends the flags: a file named --no-fail would be one.
// Where a policy reads lines, the run places the document of the fixtures' text, and Conftest parses the others only
// for a policy that reads them parsed.
func rulebookSteps(ours []built, fixtures []string, have []wire.Result) ([]wire.Step, error) {
	if len(ours) == 0 {
		return nil, nil
	}
	policies := make([]string, len(ours))
	for i, p := range ours {
		policies[i] = "{scratch}/" + p.path
	}
	// The words added change what is printed, which only a proof reads.
	argv := append(runFlags("{scratch}/"+placedConfig, "{scratch}/"+placedCapabilities, policies),
		"--suppress-exceptions=false", "--quiet=false", "--output", "json", "--no-color", "--")
	place := []wire.File{
		{Path: placedCapabilities, Data: wire.Bytes{Data: capabilities}},
		{Path: placedConfig, Data: wire.Bytes{Data: []byte{}}},
	}
	lines := slices.ContainsFunc(ours, readsLines)
	for _, f := range fixtures {
		if !lines || ofTheRun(f) || slices.ContainsFunc(ours, parses) && parsedByEnding(f) {
			argv = append(argv, "{scratch}/"+f)
		}
	}
	if lines {
		files, err := fixtureFiles(have, slices.DeleteFunc(slices.Clone(fixtures), ofTheRun))
		if err != nil {
			return nil, err
		}
		place = append(place, wire.File{Path: placedDocument, Data: wire.Bytes{Data: textOf(files)}})
		argv = append(argv, "{scratch}/"+placedDocument)
	}
	return []wire.Step{{Run: &wire.Run{Program: program, Argv: argv, Level: wire.LevelIsolated, Place: place}}}, nil
}

// rulebookFindings is the findings of the rulebook's run, or why it did not run. Every policy has a result with
// something checked, since a result of nothing is a policy that never fired; and every finding names, as its file, one
// of the files asked, since the input is all of them at once.
func rulebookFindings(ours []built, runs []wire.Result, dir string, fixtures []string) ([]wire.Finding, string) {
	// The script judges no other file, so a proof over one would show what no project sees.
	if len(ours) > 0 && !slices.ContainsFunc(ours, readsLines) {
		for _, f := range fixtures {
			if !parsedByEnding(f) && path.Base(f) != "report-node.xml" {
				return nil, fmt.Sprintf("the rulebook's policies read .json, .yaml and .yml, and %s is none", f)
			}
		}
	}
	want := min(len(ours), 1)
	if len(runs) != want {
		return nil, fmt.Sprintf("the rulebook's policies need %d runs, and %d were gathered", want, len(runs))
	}
	out := []wire.Finding{}
	if want == 0 {
		return out, ""
	}
	results, _, why := printed(runs[0], dir)
	if why != "" {
		return nil, why
	}
	checked := map[string]bool{}
	for _, r := range results {
		if len(r.Exceptions) > 0 {
			return nil, fmt.Sprintf("conftest reported exceptions in %s, so a rule they name did not fire", r.Ns)
		}
		at := slices.IndexFunc(ours, func(p built) bool { return "gragas."+p.name == r.Ns })
		if at < 0 {
			continue
		}
		if r.Successes+len(r.Failures)+len(r.Warnings) > 0 {
			checked[r.Ns] = true
		}
		// The run line's exit code comes from the rule's word, so a finding of the other word is not what a project sees.
		switch severity := ours[at].severity; {
		case severity == wire.SeverityWarning && len(r.Failures) > 0:
			return nil, fmt.Sprintf("the policy %s is at warning and gave a failure", ours[at].name)
		case severity != wire.SeverityWarning && len(r.Warnings) > 0:
			return nil, fmt.Sprintf("the policy %s is at error and gave a warning", ours[at].name)
		}
		for _, m := range slices.Concat(r.Failures, r.Warnings) {
			// The document names a file as a project's run does, from "./".
			file := strings.TrimPrefix(scratch.Path(m.Metadata.File, dir), "./")
			if !slices.Contains(fixtures, file) {
				return nil, fmt.Sprintf("a finding of the policy %s names no file that was asked about", ours[at].name)
			}
			out = append(out, wire.Finding{Key: ours[at].name, Message: m.Msg, Path: file, Severity: ours[at].severity})
		}
	}
	for _, p := range ours {
		if !checked["gragas."+p.name] {
			return nil, fmt.Sprintf("conftest checked nothing of the policy %s", p.name)
		}
	}
	return out, ""
}
