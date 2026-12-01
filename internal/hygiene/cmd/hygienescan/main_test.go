package main

import (
	"bytes"
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"gt.local/toolbox/internal/hygiene"
)

// fakeLister returns a fixed repository top and tracked paths, or fails.
type fakeLister struct {
	paths []string
	err   error
}

func (f fakeLister) Tracked() (string, []string, error) { return "/repo", f.paths, f.err }

// fixedScan returns the findings it is given, so a row names the finding it
// drives without needing a word in the embedded blocklist.
func fixedScan(findings ...hygiene.Finding) Scanner {
	return func(fs.FS, []string) ([]hygiene.Finding, error) { return findings, nil }
}

// clean holds two files that hold no blocked word.
var clean = fstest.MapFS{
	"a.txt": {Data: []byte("nothing to see\n")},
	"b.txt": {Data: []byte("still nothing\n")},
}

func TestRun(t *testing.T) {
	cases := []struct {
		name     string
		lister   Lister
		scan     Scanner
		files    fs.FS
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{
			name:     "clean tree exits 0",
			lister:   fakeLister{paths: []string{"a.txt", "b.txt"}},
			scan:     hygiene.Scan,
			files:    clean,
			wantCode: 0,
			wantOut:  "hygiene: ok (2 tracked files)\n",
		},
		{
			name:     "line finding exits 1 with path and line",
			lister:   fakeLister{paths: []string{"a.txt", "b.txt"}},
			scan:     fixedScan(hygiene.Finding{Path: "a.txt", Line: 3}),
			files:    clean,
			wantCode: 1,
			wantOut:  "hygiene: a.txt:3 holds a blocked word\n",
		},
		{
			name:     "path name finding is printed by position, not name",
			lister:   fakeLister{paths: []string{"a.txt", "secret-name.txt"}},
			scan:     fixedScan(hygiene.Finding{Path: "secret-name.txt", Line: 0}),
			files:    clean,
			wantCode: 1,
			wantOut:  "hygiene: path #2 holds a blocked word in its name\n",
		},
		{
			name:     "line finding in a path whose name is flagged prints no name",
			lister:   fakeLister{paths: []string{"a.txt", "secret-name.txt"}},
			scan:     fixedScan(hygiene.Finding{Path: "secret-name.txt", Line: 0}, hygiene.Finding{Path: "secret-name.txt", Line: 4}),
			files:    clean,
			wantCode: 1,
			wantOut: "hygiene: path #2 holds a blocked word in its name\n" +
				"hygiene: path #2:4 holds a blocked word\n",
		},
		{
			name:     "failed file list exits 2 with no output",
			lister:   fakeLister{err: errors.New("git ls-files: exit status 128")},
			scan:     hygiene.Scan,
			files:    clean,
			wantCode: 2,
			wantErr:  "hygiene: cannot list the tracked files: git ls-files: exit status 128\n",
		},
		{
			name:     "failed read exits 2 with no output",
			lister:   fakeLister{paths: []string{"a.txt", "gone.txt"}},
			scan:     hygiene.Scan,
			files:    clean,
			wantCode: 2,
			wantErr:  "hygiene: cannot scan the tracked files: hygiene: read path 2: file does not exist\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(c.lister, c.scan, func(string) fs.FS { return c.files }, &out, &errOut)
			if code != c.wantCode {
				t.Fatalf("exit = %d, want %d (stdout %q, stderr %q)", code, c.wantCode, out.String(), errOut.String())
			}
			if out.String() != c.wantOut {
				t.Fatalf("stdout = %q, want %q", out.String(), c.wantOut)
			}
			if errOut.String() != c.wantErr {
				t.Fatalf("stderr = %q, want %q", errOut.String(), c.wantErr)
			}
		})
	}
}
