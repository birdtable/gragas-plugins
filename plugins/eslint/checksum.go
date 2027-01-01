package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// sumLine is the start of the comment build writes in the built file above its code, with the sha256 of every byte of
// the file but that line. gragas reads the built file as a config of its own, and the read has nothing else to tell it
// from a project's changed copy. It is no seal: whoever changes a copy can write its sum again.
const sumLine = "// Checksum of every other line, sha256: "

// summed is the built file with its sum line.
func (c flatConfig) summed() string {
	text := c.assemble()
	return c.head + sumLine + digestOf(text) + "\n" + strings.TrimPrefix(text, c.head)
}

func digestOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// asBuilt says whether the config is a built file as build wrote it: it holds one sum line, and the sum fits the rest.
func asBuilt(f wire.Config) bool {
	if f.Data == nil || strings.Count(string(f.Data.Data), sumLine) != 1 {
		return false
	}
	above, rest, _ := strings.Cut(string(f.Data.Data), sumLine)
	digest, below, ended := strings.Cut(rest, "\n")
	return ended && (above == "" || strings.HasSuffix(above, "\n")) && digest == digestOf(above+below)
}
