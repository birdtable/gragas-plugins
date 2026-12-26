package main

import (
	"encoding/json"
	"sync"
)

// printedConfig is the members of a printed config that this plugin reads for itself, each still undecoded: a config
// may hold anything under them.
type printedConfig struct {
	Rules         json.RawMessage `json:"rules"`
	Plugins       json.RawMessage `json:"plugins"`
	Settings      json.RawMessage `json:"settings"`
	LinterOptions json.RawMessage `json:"linterOptions"`
	err           error
}

// prints holds each print by its bytes, so that one is decoded once however many readers ask for it.
var prints sync.Map

func decoded(data []byte) (printedConfig, error) {
	if held, ok := prints.Load(string(data)); ok {
		p := held.(printedConfig)
		return p, p.err
	}
	var p printedConfig
	p.err = json.Unmarshal(data, &p)
	prints.Store(string(data), p)
	return p, p.err
}

// member decodes one member of a print into v, which is left alone where the print does not hold it.
func member(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}
