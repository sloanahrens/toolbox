// Package header parses and checks the class header every toolbox command
// carries in its doc comment: Class, Owner, Reads, Writes (the policy of
// wayfinder claude-rnk8: an operator tool is hand-run and read-only against
// the town).
package header

import (
	"fmt"
	"strings"
)

// Header is one command's class header.
type Header struct {
	Class  string
	Owner  string
	Reads  string
	Writes string
}

var keys = []string{"Class", "Owner", "Reads", "Writes"}

// Parse reads the four fields from a doc comment's text. A field's value runs
// from its "Key:" to the next key on the same line or the end of the line, so
// the four may share one line or take one each. Every field is required; a
// missing one is an error naming it, so the ratchet test can say which
// command lacks what.
func Parse(doc string) (Header, error) {
	got := map[string]string{}
	for _, raw := range strings.Split(doc, "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "//"))
		for _, key := range keys {
			i := strings.Index(line, key+":")
			if i < 0 || got[key] != "" {
				continue
			}
			rest := line[i+len(key)+1:]
			end := len(rest)
			for _, other := range keys {
				if j := strings.Index(rest, other+":"); j >= 0 && j < end {
					end = j
				}
			}
			got[key] = strings.TrimSuffix(strings.TrimSpace(rest[:end]), ".")
		}
	}
	for _, key := range keys {
		if got[key] == "" {
			return Header{}, fmt.Errorf("class header: %s is missing", key)
		}
	}
	if got["Class"] != "operator tool" {
		return Header{}, fmt.Errorf("class header: Class is %q; toolbox holds operator tools only (town function goes to the rig that owns the behaviour)", got["Class"])
	}
	return Header{Class: got["Class"], Owner: got["Owner"], Reads: got["Reads"], Writes: got["Writes"]}, nil
}
