// Command danger is the Danger plugin of plugin contract 4.
package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1" //nolint:gosec // a git object is named by its SHA-1
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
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

// objects are the loose objects of a repository, by their path below .git.
type objects map[string][]byte

// add keeps one object and gives its name.
func (o objects) add(kind string, data []byte) ([]byte, error) {
	raw := append([]byte(kind+" "+strconv.Itoa(len(data))+"\x00"), data...)
	sum := sha1.Sum(raw) //nolint:gosec // a git object is named by its SHA-1
	var packed bytes.Buffer
	w := zlib.NewWriter(&packed)
	if _, err := w.Write(raw); err != nil {
		return nil, plugin.Bugf("an object of the example's repository: %v", err)
	}
	if err := w.Close(); err != nil {
		return nil, plugin.Bugf("an object of the example's repository: %v", err)
	}
	name := hex.EncodeToString(sum[:])
	o["objects/"+name[:2]+"/"+name[2:]] = packed.Bytes()
	return sum[:], nil
}

// tree keeps the tree of files, by their paths, and the trees below it.
func (o objects) tree(files map[string]string) ([]byte, error) {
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
		mode, sum, err := "100644", []byte(nil), error(nil)
		if key == name {
			sum, err = o.add("blob", []byte(blobs[name]))
		} else {
			mode = "40000"
			sum, err = o.tree(folders[name])
		}
		if err != nil {
			return nil, err
		}
		tree = append(append(tree, mode+" "+name+"\x00"...), sum...)
	}
	return o.add("tree", tree)
}

// commit keeps a commit of files on parent, if there is one, and gives its name.
func (o objects) commit(files map[string]string, parent, message string) (string, error) {
	tree, err := o.tree(files)
	if err != nil {
		return "", err
	}
	// One fixed author and time, so that one example is one plan.
	const who = "example <example@invalid> 0 +0000"
	body := fmt.Sprintf("tree %x\n", tree)
	if parent != "" {
		body += "parent " + parent + "\n"
	}
	body += "author " + who + "\ncommitter " + who + "\n\n" + message + "\n"
	sum, err := o.add("commit", []byte(body))
	return hex.EncodeToString(sum), err
}

// repository is the repository of an example: the commit of base, and on it the commit of head at HEAD. It is HEAD,
// one ref and objects: no config, no hooks, no attributes. The second result is the base's full name.
func repository(base, head map[string]string) ([]wire.File, string, error) {
	for _, files := range []map[string]string{base, head} {
		for _, path := range slices.Sorted(maps.Keys(files)) {
			if err := refuseGit("/body/fixtures", path); err != nil {
				return nil, "", err
			}
		}
	}
	o := objects{}
	before, err := o.commit(base, "", "base")
	if err != nil {
		return nil, "", err
	}
	after, err := o.commit(head, before, "head")
	if err != nil {
		return nil, "", err
	}
	o["HEAD"] = []byte("ref: refs/heads/main\n")
	o["refs/heads/main"] = []byte(after + "\n")
	var out []wire.File
	for _, path := range slices.Sorted(maps.Keys(o)) {
		out = append(out, wire.File{Path: ".git/" + path, Data: wire.Bytes{Data: o[path]}})
	}
	return out, before, nil
}

func main() {}
