package main

import "github.com/birdtable/gragas-plugin-sdk/wire"

// Compare has nothing to say of a project's files: the run line sets every setting of the rulebook's run as a flag, so
// no conftest.toml keeps a policy from running. It sees no command line that is not that one.
func (Conftest) Compare(wire.CompareRequest) (wire.CompareResponse, error) {
	return wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}, nil
}
