// Command wasmsections reads a wasm file's custom sections, for the plants' clean-wasm case: go run
// gate/wasmsections/main.go <file.wasm> prints the name of each custom section, one a line, and exits 1 when one
// is named "name" (the function names a build writes) or starts with ".debug_" (the DWARF, where a build keeps
// the directory it ran in): the two that -ldflags="-s -w" leaves out. It reads the standard binary format alone.
package main

import (
	"fmt"
	"os"
	"strings"
)

// leb reads an unsigned LEB128 from b at *i, as a u32 of the format.
func leb(b []byte, i *int) (uint64, bool) {
	var v uint64
	for shift := uint(0); shift < 35; shift += 7 {
		if *i >= len(b) {
			return 0, false
		}
		c := b[*i]
		*i++
		v |= uint64(c&0x7f) << shift
		if c&0x80 == 0 {
			return v, true
		}
	}
	return 0, false
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "wasmsections: usage: go run gate/wasmsections/main.go <file.wasm>")
		os.Exit(2)
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "wasmsections:", err)
		os.Exit(2)
	}
	if len(b) < 8 || string(b[:4]) != "\x00asm" {
		fmt.Fprintf(os.Stderr, "wasmsections: %s is not a wasm file\n", os.Args[1])
		os.Exit(2)
	}
	i := 8
	bad := false
	for i < len(b) {
		id := b[i]
		i++
		size, ok := leb(b, &i)
		if !ok || uint64(len(b)-i) < size {
			fmt.Fprintf(os.Stderr, "wasmsections: %s: a section runs past the end of the file\n", os.Args[1])
			os.Exit(2)
		}
		end := i + int(size)
		if id == 0 {
			n, ok := leb(b[:end], &i)
			if !ok || uint64(end-i) < n {
				fmt.Fprintf(os.Stderr, "wasmsections: %s: a custom section has no name\n", os.Args[1])
				os.Exit(2)
			}
			name := string(b[i : i+int(n)])
			fmt.Println(name)
			if name == "name" || strings.HasPrefix(name, ".debug_") {
				bad = true
			}
		}
		i = end
	}
	if bad {
		os.Exit(1)
	}
}
