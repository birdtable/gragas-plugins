package main

import (
	"path"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Compare says of each config file of the project's own that it is not seen: commitlint resolves a config only when
// it runs, and a rule of the project's own wins over the built file's. A package.json or package.yaml with no
// commitlint key is no config. It gives no line and no missing rule, so nothing is said to be held or weaker.
func (Commitlint) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	for _, f := range req.Own {
		if base := path.Base(f.Path); base == "package.json" || base == "package.yaml" {
			if doc, ok := mapping(f.Data.Raw()); ok && doc["commitlint"] == nil {
				continue
			}
		}
		out.Unseen = append(out.Unseen, wire.Unread{File: f.Path,
			Why: "this plugin does not compare a commitlint config, so how its rules stand against the rulebook is not told"})
	}
	return out, nil
}
