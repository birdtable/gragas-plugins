package main

import "github.com/birdtable/gragas-plugin-sdk/wire"

// The settings build and the merge of the project's file into it are two steps inside this plugin, and no operation of
// the contract. These are what they take and give.

type presetRequest struct {
	ToolVersion string
	Mark        string
	Inputs      []wire.File
	Entries     []wire.PresetEntry
}

type presetFile struct {
	Path string
	Text string
}

type presetResponse struct {
	Files []presetFile
	Notes []string
}

type mergeRequest struct {
	ToolVersion string
	Preset      []wire.File
	Project     []wire.File
	Entries     []wire.PresetEntry
}

type mergeResponse struct {
	Merged bool
	Files  []presetFile
	Notes  []string
}
