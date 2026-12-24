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
	Inputs      []wire.File      `json:"inputs"`
	Packages    []packageEntries `json:"packages"`
	Own         []wire.File      `json:"own"`
	LeftOut     []decision       `json:"left_out"`
	Level       []decision       `json:"level"`
	Changed     []decision       `json:"changed"`
	Shown       []decision       `json:"shown"`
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

type buildResponse struct {
	Files   []builtFile `json:"files"`
	NotDone []notDone   `json:"not_done"`
	Notes   []string    `json:"notes,omitempty"`
}

type compareRequest struct {
	Packages []packageEntries `json:"packages"`
	Built    []wire.File      `json:"built"`
	Own      []wire.File      `json:"own"`
}

type comparedLine struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	EndLine int      `json:"end_line"`
	Rule    string   `json:"rule,omitempty"`
	Folders []string `json:"folders"`
	Verdict string   `json:"verdict"`
	Ours    string   `json:"ours,omitempty"`
	Theirs  string   `json:"theirs"`
	Looser  string   `json:"looser,omitempty"`
}

type compareResponse struct {
	Lines  []comparedLine `json:"lines"`
	Unread []comparedLine `json:"unread"`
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
