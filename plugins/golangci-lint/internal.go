package main

import "github.com/birdtable/gragas-plugin-sdk/wire"

// The settings build is a step inside this plugin and no operation of the contract. These are what it takes and gives.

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
	Files   []presetFile
	Notes   []string
	NotDone []wire.NotDone
}
