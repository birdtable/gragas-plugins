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

// threshold says which numbers of a limit are none: off is one that switches its check off, and unknown one that
// stands for the tool's own default, which is not known here. byDefault is whether the check is on where no number is.
type threshold struct {
	off, unknown func(float64) bool
	byDefault    bool
}

var thresholds = map[string]threshold{
	"cyclop.max-complexity":  {off: none, unknown: zero, byDefault: true},
	"cyclop.package-average": {off: func(n float64) bool { return n <= 0 }, unknown: none},
	"funlen.lines":           {off: negative, unknown: zero, byDefault: true},
	"funlen.statements":      {off: negative, unknown: zero, byDefault: true},
}

func none(float64) bool       { return false }
func zero(n float64) bool     { return n == 0 }
func negative(n float64) bool { return n < 0 }

// switchesOff is whether v is a number that switches the setting's check off.
func switchesOff(setting string, v any) bool {
	n, ok := number(v)
	t, has := thresholds[setting]
	return ok && has && t.off(n)
}

// stricter compares two values of the setting at "<linter>.<key>": -1 where a is the stricter, 1 where b is, and 0
// where they are equal. A number that switches the check off is looser than any limit. False is a pair with no known
// direction.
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
	offA, offB := switchesOff(setting, a), switchesOff(setting, b)
	t, has := thresholds[setting]
	switch {
	case x == y || offA && offB:
		return 0, true
	case offA:
		return 1, true
	case offB:
		return -1, true
	case has && (t.unknown(x) || t.unknown(y)):
		return 0, false
	case x < y:
		return -sign, true
	}
	return sign, true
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
