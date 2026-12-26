package main

import (
	"encoding/json"
	"slices"
)

// lowerIsStricter are the settings that are a limit a finding crosses from below, so a smaller number finds more.
// higherIsStricter are those a finding crosses from above. A setting in neither list has no known direction, and
// neither of two values of it is called stricter.
var (
	lowerIsStricter = []string{
		"cyclop.max-complexity", "cyclop.package-average", "dupl.threshold", "funlen.lines", "funlen.statements",
		"gocognit.min-complexity", "goconst.min-len", "goconst.min-occurrences", "gocyclo.min-complexity",
		"lll.line-length", "nakedret.max-func-lines", "nestif.min-complexity",
	}
	higherIsStricter = []string{"maintidx.under"}
)

// stricter compares two values of the setting at "<linter>.<key>": -1 where a is the stricter, 1 where b is, and 0
// where they are equal. False is a pair with no known direction.
func stricter(setting string, a, b any) (int, bool) {
	x, okA := number(a)
	y, okB := number(b)
	sign := 0
	switch {
	case slices.Contains(lowerIsStricter, setting):
		sign = 1
	case slices.Contains(higherIsStricter, setting):
		sign = -1
	}
	if !okA || !okB || sign == 0 {
		return 0, false
	}
	switch {
	case x < y:
		return -sign, true
	case x > y:
		return sign, true
	}
	return 0, true
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}
