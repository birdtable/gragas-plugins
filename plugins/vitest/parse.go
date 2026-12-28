package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// value is one value of the config. An object holds its members; any other value is its tokens.
type value struct {
	line    int
	members map[string][]value // an object's, each key with every value given for it
	// opaque says why an object's members are not all known: a spread, a computed key or a form that is not read.
	opaque string
	// shadowed: a member that is not read stands after this one, and may put another value in its place.
	shadowed bool
	tokens   []token
}

func (v value) object() bool { return v.members != nil }

// refused is a file that could not be read: past the limits of lex.go, or text that does not split into tokens or
// pair its brackets. Every other error of config is a file that was read and holds what can't be seen whole.
type refused struct{ error }

// config is the object the file's one default export gives. A file is read only where it holds nothing but imports
// and that export: an object literal, or defineConfig of vitest or vite around one.
func config(src string) (value, error) {
	tokens, err := lex(src)
	if err != nil {
		return value{}, refused{err}
	}
	var found *value
	define := false
	fail := func(line int, what string) (value, error) { return value{}, fmt.Errorf("line %d: %s", line, what) }
	for i := 0; i < len(tokens); {
		t := tokens[i]
		switch {
		case t.is(";"):
			i++
		case t.is("import"):
			names := []string{}
			j := i + 1
			for ; j < len(tokens) && tokens[j].kind != str; j++ {
				if n := tokens[j]; n.kind != word && !n.is("{") && !n.is("}") && !n.is(",") && !n.is("*") {
					return fail(n.line, "an import that is not read")
				}
				names = append(names, tokens[j].text)
			}
			if j == len(tokens) {
				return fail(t.line, "an import that is not read")
			}
			if k := slices.Index(names, "defineConfig"); k >= 0 {
				from := tokens[j].text
				// A renamed import would give the name to another function.
				if (from != "vitest/config" && from != "vite") || (k > 0 && names[k-1] == "as") || (k+1 < len(names) && names[k+1] == "as") {
					return fail(t.line, "defineConfig is not the one of vitest or vite")
				}
				define = true
			}
			i = j + 1
		case t.is("export") && found == nil && i+2 < len(tokens) && tokens[i+1].is("default"):
			j := i + 2
			wrapped := define && tokens[j].is("defineConfig") && j+1 < len(tokens) && tokens[j+1].is("(")
			if wrapped {
				j += 2
			}
			if j >= len(tokens) || !tokens[j].is("{") {
				return fail(t.line, "the default export is not an object literal")
			}
			end, err := closing(tokens, j)
			if err != nil {
				return value{}, refused{fmt.Errorf("line %d: %w", tokens[j].line, err)}
			}
			v := parse(tokens[j:end+1], 0)
			found = &v
			i = end + 1
			if wrapped {
				if i < len(tokens) && tokens[i].is(",") {
					i++
				}
				if i >= len(tokens) || !tokens[i].is(")") {
					return fail(t.line, "defineConfig is given more than one object")
				}
				i++
			}
		default:
			return fail(t.line, "a statement other than an import and one default export")
		}
	}
	if found == nil {
		return fail(1, "no default export")
	}
	return *found, nil
}

// closing is the index of the bracket that closes the one at i.
func closing(tokens []token, i int) (int, error) {
	stack := []string{}
	pair := map[string]string{"}": "{", "]": "[", ")": "("}
	for ; i < len(tokens); i++ {
		t := tokens[i]
		if t.kind != punct {
			continue
		}
		switch t.text {
		case "{", "[", "(":
			stack = append(stack, t.text)
			if len(stack) > maxDepth {
				return 0, errors.New("nested too deep")
			}
		case "}", "]", ")":
			if len(stack) == 0 || stack[len(stack)-1] != pair[t.text] {
				return 0, errors.New("brackets that do not pair")
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i, nil
			}
		}
	}
	return 0, errors.New("a bracket that does not close")
}

// parse is the value of tokens whose brackets pair.
func parse(tokens []token, depth int) value {
	v := value{line: tokens[0].line, tokens: tokens}
	if end, err := closing(tokens, 0); !tokens[0].is("{") || err != nil || end != len(tokens)-1 || depth > maxDepth {
		return v
	}
	v.members = map[string][]value{}
	body := tokens[1 : len(tokens)-1]
	for i := 0; i < len(body); {
		// One member ends at a comma outside every bracket.
		j := i
		for ; j < len(body) && !body[j].is(","); j++ {
			if body[j].is("{") || body[j].is("[") || body[j].is("(") {
				end, _ := closing(body, j)
				j = end
			}
		}
		m := body[i:j]
		i = j + 1
		switch {
		case len(m) >= 3 && (m[0].kind == word || m[0].kind == str) && m[1].is(":") && !strings.Contains(m[0].text, `\`) && m[0].text != "__proto__":
			v.members[m[0].text] = append(v.members[m[0].text], parse(m[2:], depth+1))
		case len(m) == 1 && m[0].kind == word:
			v.members[m[0].text] = append(v.members[m[0].text], value{line: m[0].line, tokens: m})
		default:
			for _, same := range v.members {
				for i := range same {
					same[i].shadowed = true
				}
			}
			if v.opaque == "" {
				line := v.line
				if len(m) > 0 {
					line = m[0].line
				}
				v.opaque = fmt.Sprintf("line %d: a spread, a computed key or a member that is not read", line)
			}
		}
	}
	return v
}
