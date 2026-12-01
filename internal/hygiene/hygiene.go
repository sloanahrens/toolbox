// Package hygiene finds blocked personal words in files. The blocklist holds
// only SHA-256 digests of the lower-cased words, so the words never appear in
// the repository. A word is a maximal run of letters and digits.
package hygiene

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed blocked.sha256
var embedded []byte

// excuseDigest is the digest of the one word allowed as the owner segment of a
// 'github.com/<word>/<repository>' URL. It is still a finding anywhere else on
// the line.
const excuseDigest = "e935640741692c6145bec1cafb0069a99f90baa514bf2e3be6b0ce0c0836550c"

// urlPrefix precedes the owner segment of the excused URL.
const urlPrefix = "github.com/"

// Finding is one place a blocked word was found: a path name (Line 0) or a
// line of a file. The word itself is not a field; for a path finding, Path is
// the name that holds it.
type Finding struct {
	Path string
	Line int
}

// blocklist is the set of blocked digests and the digest that is excused as a
// URL owner segment.
type blocklist struct {
	digests map[string]bool
	excuse  string
}

// span is the byte range of one word in a string.
type span struct {
	start, end int
}

// Scan returns a finding for each path whose name holds a blocked word (on
// line 0) and for each line of each path that holds one, checked against the
// embedded blocklist. A read failure or a blocklist that does not load is an
// error, and no findings are returned with it.
func Scan(fsys fs.FS, paths []string) ([]Finding, error) {
	bl, err := parseBlocklist(embedded)
	if err != nil {
		return nil, err
	}
	return scan(fsys, paths, bl)
}

func scan(fsys fs.FS, paths []string, bl *blocklist) ([]Finding, error) {
	var out []Finding
	for i, p := range paths {
		if findsBlocked(p, bl, false) {
			out = append(out, Finding{Path: p, Line: 0})
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			// The path is left out of the error: it may hold the blocked word.
			var pe *fs.PathError
			if errors.As(err, &pe) {
				err = pe.Err
			}
			return nil, fmt.Errorf("hygiene: read path %d: %w", i+1, err)
		}
		for n, line := range strings.Split(string(data), "\n") {
			if findsBlocked(line, bl, true) {
				out = append(out, Finding{Path: p, Line: n + 1})
			}
		}
	}
	return out, nil
}

// parseBlocklist reads one 64-character lower-case hex digest per line. An
// empty list and a malformed line are errors. The error gives the line number
// and never its text, since a malformed line may be a mistyped word.
func parseBlocklist(data []byte) (*blocklist, error) {
	text := strings.TrimSuffix(string(data), "\n")
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("hygiene: blocklist is empty")
	}
	bl := &blocklist{digests: map[string]bool{}, excuse: excuseDigest}
	for i, line := range strings.Split(text, "\n") {
		if !isDigest(line) {
			return nil, fmt.Errorf("hygiene: blocklist line %d is not a SHA-256 digest", i+1)
		}
		bl.digests[line] = true
	}
	return bl, nil
}

func isDigest(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// findsBlocked reports whether text holds a blocked word. The excuse applies
// only to lines (inLine), never to path names.
func findsBlocked(text string, bl *blocklist, inLine bool) bool {
	for _, sp := range spans(text) {
		d := digest(text[sp.start:sp.end])
		if !bl.digests[d] {
			continue
		}
		if inLine && d == bl.excuse && ownerOf(text, sp) {
			continue
		}
		return true
	}
	return false
}

// ownerOf reports whether the word at sp is the owner segment of a
// 'github.com/<word>/<repository>' URL in line. 'github.com' must start the
// line or follow a rune that is not a letter, digit, '.' or '-', so a look-alike
// host is not excused. The word must be followed by '/' and a repository
// segment that starts with a letter, digit, '.', '-' or '_'.
func ownerOf(line string, sp span) bool {
	host := sp.start - len(urlPrefix)
	if host < 0 || line[host:sp.start] != urlPrefix {
		return false
	}
	if host > 0 {
		r, _ := utf8.DecodeLastRuneInString(line[:host])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' {
			return false
		}
	}
	repo, ok := strings.CutPrefix(line[sp.end:], "/")
	return ok && repo != "" && isRepoByte(repo[0])
}

func isRepoByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_'
}

// spans returns the byte ranges of the maximal runs of letters and digits in s.
func spans(s string) []span {
	var out []span
	start := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			out = append(out, span{start, i})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, span{start, len(s)})
	}
	return out
}

// digest is the SHA-256 of the lower-cased word, in lower-case hex.
func digest(word string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(word)))
	return hex.EncodeToString(sum[:])
}
