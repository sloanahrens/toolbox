package hygiene

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// Made-up words stand in for the blocked list and the excused owner.
const (
	blockedWord = "florb"
	excusedWord = "quimble"
)

// testList builds a blocklist from made-up words. The excused word is blocked
// too, as it is in the embedded list.
func testList(blocked ...string) *blocklist {
	bl := &blocklist{digests: map[string]bool{}, excuse: digest(excusedWord)}
	for _, w := range append(blocked, excusedWord) {
		bl.digests[digest(w)] = true
	}
	return bl
}

// errFS fails every open, as an unreadable disk does.
type errFS struct{}

func (errFS) Open(string) (fs.File, error) {
	return nil, errors.New("disk unreadable")
}

func TestScanFindsBlockedWords(t *testing.T) {
	cases := []struct {
		name  string
		files fstest.MapFS
		paths []string
		want  []Finding
	}{
		{
			name:  "word in a line",
			files: fstest.MapFS{"notes.txt": {Data: []byte("clean\nthe FLORB here\n")}},
			paths: []string{"notes.txt"},
			want:  []Finding{{Path: "notes.txt", Line: 2}},
		},
		{
			name:  "word in a path name",
			files: fstest.MapFS{"florb/readme.txt": {Data: []byte("clean\n")}},
			paths: []string{"florb/readme.txt"},
			want:  []Finding{{Path: "florb/readme.txt", Line: 0}},
		},
		{
			name:  "longer word containing it",
			files: fstest.MapFS{"notes.txt": {Data: []byte("florbs and florbing and florb2\n")}},
			paths: []string{"notes.txt"},
		},
		{
			name:  "excused word in a path name is still a finding",
			files: fstest.MapFS{"github.com/" + excusedWord + "/tool.txt": {Data: []byte("clean\n")}},
			paths: []string{"github.com/" + excusedWord + "/tool.txt"},
			want:  []Finding{{Path: "github.com/" + excusedWord + "/tool.txt", Line: 0}},
		},
	}
	bl := testList(blockedWord)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := scan(c.files, c.paths, bl)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("findings = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestScanExcusesOwnerSegmentOfURL(t *testing.T) {
	cases := []struct {
		name string
		line string
		want []Finding
	}{
		{
			name: "owner segment is allowed",
			line: "see github.com/" + excusedWord + "/tool for details",
		},
		{
			name: "word elsewhere on the line is still found",
			line: "github.com/" + excusedWord + "/tool and " + excusedWord + "/tool",
			want: []Finding{{Path: "a.txt", Line: 1}},
		},
		{
			name: "look-alike host is not excused",
			line: "mygithub.com/" + excusedWord + "/tool",
			want: []Finding{{Path: "a.txt", Line: 1}},
		},
		{
			name: "look-alike host after a dot is not excused",
			line: "x.github.com/" + excusedWord + "/tool",
			want: []Finding{{Path: "a.txt", Line: 1}},
		},
		{
			name: "look-alike host after a dash is not excused",
			line: "x-github.com/" + excusedWord + "/tool",
			want: []Finding{{Path: "a.txt", Line: 1}},
		},
		{
			name: "owner-shaped word without github.com is not excused",
			line: strings.Repeat(" ", 12) + excusedWord + "/tool",
			want: []Finding{{Path: "a.txt", Line: 1}},
		},
	}
	bl := testList()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := fstest.MapFS{"a.txt": {Data: []byte(c.line)}}
			got, err := scan(files, []string{"a.txt"}, bl)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("findings = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestScanErrors(t *testing.T) {
	validList := digest(blockedWord) + "\n" + digest(excusedWord) + "\n"
	cases := []struct {
		name    string
		run     func() error
		wantErr string
	}{
		{
			name: "read failure",
			run: func() error {
				_, err := Scan(errFS{}, []string{"notes.txt"})
				return err
			},
			wantErr: "read path 1",
		},
		{
			name: "empty list",
			run: func() error {
				_, err := parseBlocklist([]byte("\n"))
				return err
			},
			wantErr: "is empty",
		},
		{
			name: "malformed line",
			run: func() error {
				_, err := parseBlocklist([]byte(validList + "not a digest\n"))
				return err
			},
			wantErr: "line 3 is not a SHA-256 digest",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.run()
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, c.wantErr)
			}
		})
	}
}

func TestEmbeddedBlocklistLoads(t *testing.T) {
	bl, err := parseBlocklist(embedded)
	if err != nil {
		t.Fatal(err)
	}
	if len(bl.digests) != 4 || !bl.digests[excuseDigest] {
		t.Fatalf("embedded list has %d digests, excuse listed %v", len(bl.digests), bl.digests[excuseDigest])
	}
}

func TestScanCleanWithEmbeddedList(t *testing.T) {
	files := fstest.MapFS{"a.txt": {Data: []byte("nothing to see here\n")}}
	got, err := Scan(files, []string{"a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}
