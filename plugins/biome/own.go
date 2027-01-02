package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ownName is the project's file of its own lines: each holds one named file to a higher number than the rules'.
const ownName = "project.json"

// ownLine is one line of it. At is the line of the file its number stands on, which is what gragas records.
type ownLine struct {
	Path    string `json:"path"`
	Number  int    `json:"-"`
	Reason  string `json:"-"`
	Exit    string `json:"exit"`
	Expires string `json:"expires"`
	At      int    `json:"-"`
}

var (
	ownKeys = []string{"path", "number", "reason", "exit", "owner", "expires"}
	// exitForm is what gragas takes as the artifact of an exemption: an issue, or a file of the project.
	exitForm = regexp.MustCompile(`^(?:[a-z][a-z0-9-]*/[a-z][a-z0-9-]*#[0-9]+|[A-Za-z0-9._][A-Za-z0-9._/-]*\.[a-z]+)$`)
)

// ownLines reads the file, strictly: a key written twice or a path named twice would leave two texts to choose from.
// The error is said of the project's file, which its writer has to mend.
func ownLines(text string) ([]ownLine, error) {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	r := &ownReader{text: text, d: d}
	var out []ownLine
	listed := false
	err := r.object(func(key string) error {
		if key != "exemptions" {
			return fmt.Errorf("%q is no key of it: it holds \"exemptions\" alone", key)
		}
		listed = true
		return r.list(func() error {
			line, err := r.line()
			if err != nil {
				return err
			}
			if slices.ContainsFunc(out, func(l ownLine) bool { return l.Path == line.Path }) {
				return fmt.Errorf("%q is named twice", line.Path)
			}
			out = append(out, line)
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("there is text after the document")
	}
	if !listed {
		return nil, errors.New("it holds no \"exemptions\"")
	}
	return out, nil
}

type ownReader struct {
	text string
	d    *json.Decoder
}

func (r *ownReader) delim(want json.Delim) error {
	t, err := r.d.Token()
	if err != nil {
		return fmt.Errorf("it is no JSON: %w", err)
	}
	if t != want {
		return fmt.Errorf("a %q is wanted where %v stands", want, t)
	}
	return nil
}

// object calls member for each key, which reads its value; a key written twice is refused.
func (r *ownReader) object(member func(string) error) error {
	if err := r.delim('{'); err != nil {
		return err
	}
	seen := map[string]bool{}
	for r.d.More() {
		t, err := r.d.Token()
		if err != nil {
			return fmt.Errorf("it is no JSON: %w", err)
		}
		// In an object the decoder gives a string here, or an error.
		key := t.(string)
		if seen[key] {
			return fmt.Errorf("the key %q is written twice", key)
		}
		seen[key] = true
		if err := member(key); err != nil {
			return err
		}
	}
	return r.delim('}')
}

func (r *ownReader) list(element func() error) error {
	if err := r.delim('['); err != nil {
		return err
	}
	for r.d.More() {
		if err := element(); err != nil {
			return err
		}
	}
	return r.delim(']')
}

func (r *ownReader) line() (ownLine, error) {
	var out ownLine
	words := map[string]string{}
	err := r.object(func(key string) error {
		if !slices.Contains(ownKeys, key) {
			return fmt.Errorf("%q is no key of a line: a line holds %s", key, strings.Join(ownKeys, ", "))
		}
		t, err := r.d.Token()
		if err != nil {
			return fmt.Errorf("it is no JSON: %w", err)
		}
		if key != "number" {
			s, ok := t.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return fmt.Errorf("%q takes words", key)
			}
			words[key] = s
			return nil
		}
		n, ok := t.(json.Number)
		if ok {
			out.Number, err = strconv.Atoi(n.String())
		}
		if !ok || err != nil || out.Number < 1 {
			return errors.New("\"number\" takes a whole number from 1")
		}
		out.At, err = r.alone(out.Number)
		return err
	})
	if err != nil {
		return out, err
	}
	for _, key := range ownKeys {
		if _, ok := words[key]; !ok && (key != "number" || out.At == 0) {
			return out, fmt.Errorf("a line holds no %q", key)
		}
	}
	out.Path, out.Reason, out.Exit, out.Expires = words["path"], words["reason"], words["exit"], words["expires"]
	return out, checked(out)
}

// alone is the line of the number just read, which stands there by itself: gragas holds a recorded line by that
// line's text, so a number beside something else, or apart from its key, would not be held.
func (r *ownReader) alone(n int) (int, error) {
	end := int(r.d.InputOffset())
	start := strings.LastIndexByte(r.text[:end], '\n') + 1
	rest, _, _ := strings.Cut(r.text[end:], "\n")
	whole := strings.TrimSpace(r.text[start:end] + rest)
	if !regexp.MustCompile(`^"number"\s*:\s*` + strconv.Itoa(n) + `\s*,?$`).MatchString(whole) {
		return 0, errors.New("\"number\" and its value stand alone on a line")
	}
	return 1 + strings.Count(r.text[:end], "\n"), nil
}

func checked(l ownLine) error {
	switch {
	case path.Clean(l.Path) != l.Path || path.IsAbs(l.Path) || l.Path == ".." || strings.HasPrefix(l.Path, "../") || strings.Contains(l.Path, `\`):
		return fmt.Errorf("%q is no clean path from the project's root", l.Path)
	case strings.ContainsAny(l.Path, globMeta) || strings.HasPrefix(l.Path, "!"):
		return fmt.Errorf("%q holds what Biome reads as a pattern, so a line can't name that file", l.Path)
	case !slices.Contains(commented, path.Ext(l.Path)):
		return fmt.Errorf("%q has none of the endings the run lints", l.Path)
	case !exitForm.MatchString(l.Exit):
		return fmt.Errorf("the exit %q is no issue like owner/repo#12 and no file", l.Exit)
	case !strings.Contains(l.Exit, "#") && !fs.ValidPath(l.Exit):
		return fmt.Errorf("the exit %q is no file inside the project", l.Exit)
	}
	if day, err := time.Parse(time.DateOnly, l.Expires); err != nil || day.Format(time.DateOnly) != l.Expires {
		return fmt.Errorf("expires %q is no date written as YYYY-MM-DD", l.Expires)
	}
	return nil
}

// held is the lines as the run script takes them: what it has to judge when it runs.
func held(lines []ownLine) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	if err := enc.Encode(append([]ownLine{}, lines...)); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}
