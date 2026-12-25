package main

import "github.com/birdtable/gragas-plugin-sdk/wire"

// The calls build and compare of plugin contract 4, as its plan writes them. The types are the plugin's own until the
// SDK has them.

type scopedEntry struct {
	wire.PresetEntry
	Files  []string `json:"files"`
	Exempt []string `json:"exempt"`
}

type packageEntries struct {
	Folder  string        `json:"folder"`
	Tags    []string      `json:"tags"`
	Entries []scopedEntry `json:"entries"`
}

// decision is one thing a project decided of a rule: it is left out, has a level, or has another value. Empty folders
// is everywhere.
type decision struct {
	Rule    string      `json:"rule"`
	Level   string      `json:"level,omitempty"`
	Key     string      `json:"key,omitempty"`
	Target  wire.Target `json:"target,omitempty"`
	Value   wire.Value  `json:"value,omitempty"`
	Until   string      `json:"until,omitempty"`
	Folders []string    `json:"folders,omitempty"`
}

type buildRequest struct {
	ToolVersion string           `json:"tool_version"`
	VersionFrom string           `json:"version_from"`
	Mark        *string          `json:"mark"`
	Inputs      []wire.File      `json:"inputs"`
	Places      map[string]any   `json:"places"`
	Packages    []packageEntries `json:"packages"`
	Own         []wire.File      `json:"own"`
	LeftOut     []decision       `json:"left_out"`
	Level       []decision       `json:"level"`
	Changed     []decision       `json:"changed"`
	Shown       []decision       `json:"shown"`
	StandsAt    *string          `json:"stands_at"`
}

type builtFile struct {
	Path   string `json:"path"`
	Text   string `json:"text"`
	Role   string `json:"role"`
	Folder string `json:"folder"`
}

type notDone struct {
	Rule    string   `json:"rule"`
	What    string   `json:"what"`
	Folders []string `json:"folders"`
	Why     string   `json:"why"`
}

type requirement struct {
	Name     string   `json:"name"`
	Versions string   `json:"versions"`
	Rules    []string `json:"rules"`
}

type addLine struct {
	Folder string `json:"folder"`
	File   string `json:"file"`
	At     string `json:"at"`
	Form   string `json:"form"`
	Target string `json:"target"`
}

// buildResponse is the answer of build. golangci-lint requires nothing and a project adds no line for it.
type buildResponse struct {
	Files    []builtFile   `json:"files"`
	Requires []requirement `json:"requires"`
	Lines    []addLine     `json:"lines"`
	NotDone  []notDone     `json:"not_done"`
	Notes    []string      `json:"notes,omitempty"`
}

type compareRequest struct {
	ToolVersion string           `json:"tool_version"`
	Packages    []packageEntries `json:"packages"`
	Built       []wire.File      `json:"built"`
	Own         []wire.File      `json:"own"`
}

// comparedLine is one line of an own file. Looser is true where the project's value is the looser of the two, false
// where ours is, and left out where they are equal or neither is known to be.
type comparedLine struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	EndLine int      `json:"end_line"`
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
	Verdict string   `json:"verdict"`
	Ours    any      `json:"ours,omitempty"`
	Theirs  any      `json:"theirs,omitempty"`
	Looser  *bool    `json:"looser,omitempty"`
}

type missingRule struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
}

type unreadFile struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

type compareResponse struct {
	Lines   []comparedLine `json:"lines"`
	Missing []missingRule  `json:"missing"`
	Unread  []unreadFile   `json:"unread"`
}

const (
	roleBuilt = "built"
	roleShown = "shown"

	verdictCovered  = "covered"
	verdictStricter = "stricter"
	verdictWeaker   = "weaker"
	verdictExtra    = "extra"
	verdictTwice    = "twice"
)
