package main

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // a git object is named by its SHA-1
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// gitNames are the names git reads as its own, in any case. git~1 is how Windows may name .git.
var gitNames = []string{".git", ".gitattributes", ".gitmodules", "git~1"}

// refuseGit refuses a path of an example with a part git would read as its own: an attributes file can make a change
// read as binary, with no lines. Windows drops a name's trailing dots and spaces, and reads a backslash as a slash.
func refuseGit(at, path string) error {
	for part := range strings.SplitSeq(strings.ReplaceAll(path, `\`, "/"), "/") {
		if slices.Contains(gitNames, strings.TrimRight(strings.ToLower(part), ". ")) {
			return plugin.Refusedf(at, "the file %q of an example has a part git reads as its own", path)
		}
	}
	return nil
}

// objectName is the name git gives an object: the plugin computes the names, and the run holds git to them.
func objectName(kind string, data []byte) []byte {
	raw := append([]byte(kind+" "+strconv.Itoa(len(data))+"\x00"), data...)
	sum := sha1.Sum(raw) //nolint:gosec // a git object is named by its SHA-1
	return sum[:]
}

// treeName is the name of the tree of files, by their paths, and of the trees below it.
func treeName(files map[string]string) ([]byte, error) {
	blobs, folders := map[string]string{}, map[string]map[string]string{}
	for path, text := range files {
		name, rest, below := strings.Cut(path, "/")
		if !below {
			blobs[name] = text
			continue
		}
		if folders[name] == nil {
			folders[name] = map[string]string{}
		}
		folders[name][rest] = text
	}
	// git orders a tree by name, a folder as if its name ended in a slash.
	rows := map[string]string{}
	for name := range blobs {
		rows[name] = name
	}
	for name := range folders {
		if _, both := blobs[name]; both {
			return nil, plugin.Refusedf("/body/fixtures", "the example has %q as a file and as a folder", name)
		}
		rows[name+"/"] = name
	}
	var tree []byte
	for _, key := range slices.Sorted(maps.Keys(rows)) {
		name := rows[key]
		mode, sum := "100644", []byte(nil)
		if key == name {
			sum = objectName("blob", []byte(blobs[name]))
		} else {
			below, err := treeName(folders[name])
			if err != nil {
				return nil, err
			}
			mode, sum = "40000", below
		}
		tree = append(append(tree, mode+" "+name+"\x00"...), sum...)
	}
	return objectName("tree", tree), nil
}

// who is the one author and committer, at one time, so that one example is one pair of commits on every machine.
const who = "example <example@invalid> 0 +0000"

// commit writes a commit of files to a fast-import stream, on the branch's last commit if there is one, and gives the
// name git has to give it. Every content goes in by its length, so none of it is read as a command of the stream.
func commit(stream *bytes.Buffer, files map[string]string, parent, message string) (string, error) {
	tree, err := treeName(files)
	if err != nil {
		return "", err
	}
	body := fmt.Sprintf("tree %x\n", tree)
	if parent != "" {
		body += "parent " + parent + "\n"
	}
	body += "author " + who + "\ncommitter " + who + "\n\n" + message + "\n"
	fmt.Fprintf(stream, "commit refs/heads/main\nauthor %s\ncommitter %s\ndata %d\n%s\n", who, who, len(message)+1, message)
	for _, path := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(stream, "M 100644 inline %s\ndata %d\n%s\n", path, len(files[path]), files[path])
	}
	return hex.EncodeToString(objectName("commit", []byte(body))), nil
}

// repository is the repository of an example, as the stream git fast-import makes it from: the commit of base, and on
// it the commit of head, on main. base holds every path head no longer has, since no command takes a file away.
func repository(base, head map[string]string) (stream []byte, before, after string, err error) {
	for _, files := range []map[string]string{base, head} {
		for _, path := range slices.Sorted(maps.Keys(files)) {
			if err := refusePath("/body/fixtures", path); err != nil {
				return nil, "", "", err
			}
		}
	}
	var out bytes.Buffer
	if before, err = commit(&out, base, "", "base"); err != nil {
		return nil, "", "", err
	}
	if after, err = commit(&out, head, before, "head"); err != nil {
		return nil, "", "", err
	}
	out.WriteString("done\n")
	return out.Bytes(), before, after, nil
}

// refusePath refuses a path the stream would not carry as written, and one git reads as its own.
func refusePath(at, path string) error {
	if strings.ContainsFunc(path, func(r rune) bool { return r == '"' || unicode.IsControl(r) }) {
		return plugin.Refusedf(at, "the file %q of an example has a control character or a quote in its name", path)
	}
	return refuseGit(at, path)
}
