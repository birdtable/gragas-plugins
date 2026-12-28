package main

// Trial code, on a branch that is never merged: how often each part of Entries runs and for how long. A part's time
// includes the parts it calls.

import (
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

type span struct {
	calls int
	total time.Duration
}

var spans = map[string]*span{}

// parsed counts, by the print's digest, how often the entries of one print are read.
var parsed = map[string]int{}

func timed(name string) func() {
	began := time.Now()
	return func() {
		s := spans[name]
		if s == nil {
			s = &span{}
			spans[name] = s
		}
		s.calls++
		s.total += time.Since(began)
	}
}

func countPrint(have []wire.Result) {
	if len(have) == 0 || have[len(have)-1].Stdout == nil {
		return
	}
	data := have[len(have)-1].Stdout.Data
	sum := sha256.Sum256(data)
	parsed[fmt.Sprintf("%x, %7d bytes", sum[:4], len(data))]++
}

func writeTrace(w io.Writer) {
	fmt.Fprintf(w, "%-22s %6s %10s\n", "part", "calls", "ms")
	for _, name := range slices.Sorted(maps.Keys(spans)) {
		fmt.Fprintf(w, "%-22s %6d %10.1f\n", name, spans[name].calls, float64(spans[name].total.Microseconds())/1000)
	}
	fmt.Fprintln(w, "reads of one print (digest, size: times)")
	for _, key := range slices.Sorted(maps.Keys(parsed)) {
		fmt.Fprintf(w, "  %s: %d\n", key, parsed[key])
	}
}
