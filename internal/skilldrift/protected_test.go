package skilldrift

import (
	"errors"
	"strings"
	"testing"
)

const fullText = `## Judgment calls you hold
I hold them.
SIGQUIT
UNPARKED
PARKED by Sloan
never print
Sloan's explicit approval

## Notes
`

const baselinePath = "/state/skill-protected.sha"

type fakeStore struct {
	hash     string
	exists   bool
	readErr  error
	writeErr error
	writes   []string
}

func (s *fakeStore) Read() (string, bool, error) { return s.hash, s.exists, s.readErr }
func (s *fakeStore) Path() string                { return baselinePath }
func (s *fakeStore) Write(h string) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.writes = append(s.writes, h)
	return nil
}

// newBaseline returns a file store on an empty in-memory filesystem, and that
// filesystem, so a test can see the baseline the store wrote.
func newBaseline() (*FileStore, fakeFS) {
	files := fakeFS{files: map[string]string{}}
	return NewFileStore(files, baselinePath), files
}

func TestProtectedWritesBaselineThenReportsUnchanged(t *testing.T) {
	store, files := newBaseline()

	first := Protected(fullText, store)
	want := "SKILL-DRIFT PROTECTED baseline written from the current file for 'Judgment calls you hold'"
	if len(first) != 1 || first[0] != want {
		t.Fatalf("first report = %q, want the baseline-written line only", first)
	}
	if got, want := files.files[baselinePath], sectionHash(fullText)+"\n"; got != want {
		t.Fatalf("baseline = %q, want %q", got, want)
	}

	second := Protected(fullText, store)
	want = "SKILL-DRIFT PROTECTED ok (6 phrases, section hash unchanged)"
	if len(second) != 1 || second[0] != want {
		t.Fatalf("second report = %q, want %q", second, want)
	}
}

func TestProtectedMissingPhrase(t *testing.T) {
	cases := []struct {
		phrase string
		repr   string
	}{
		{phrase: "SIGQUIT", repr: "'SIGQUIT'"},
		{phrase: "UNPARKED", repr: "'UNPARKED'"},
		{phrase: "PARKED by Sloan", repr: "'PARKED by Sloan'"},
		{phrase: "never print", repr: "'never print'"},
		{phrase: "Sloan's explicit approval", repr: `"Sloan's explicit approval"`},
	}
	for _, c := range cases {
		t.Run(c.phrase, func(t *testing.T) {
			text := strings.ReplaceAll(fullText, c.phrase, "removed")
			store, _ := newBaseline()
			lines := Protected(text, store)
			want := "SKILL-DRIFT PROTECTED MISSING: " + c.repr +
				" is gone from the skill; restore it unless Sloan approved removing it"
			if !contains(lines, want) {
				t.Fatalf("report = %q, want it to contain %q", lines, want)
			}
			if contains(lines, "SKILL-DRIFT PROTECTED ok (6 phrases, section hash unchanged)") {
				t.Fatalf("report = %q claims ok while a phrase is missing", lines)
			}
		})
	}
}

func TestProtectedChangedAgainstBaseline(t *testing.T) {
	store, files := newBaseline()
	files.files[baselinePath] = "oldhash\n"

	lines := Protected(fullText, store)
	want := "SKILL-DRIFT PROTECTED CHANGED: the 'Judgment calls you hold' section differs from the baseline; " +
		"it changes only with Sloan's approval (after approval: delete " + baselinePath + " to re-baseline)"
	if !contains(lines, want) {
		t.Fatalf("report = %q, want it to contain %q", lines, want)
	}
	if got := files.files[baselinePath]; got != "oldhash\n" {
		t.Fatalf("a changed section must not rewrite the baseline; file = %q", got)
	}
}

func TestProtectedChangedWhenSectionDisappears(t *testing.T) {
	text := strings.ReplaceAll(fullText, "## Judgment calls you hold", "## Judgement calls you hold")
	store, files := newBaseline()
	files.files[baselinePath] = sectionHash(fullText) + "\n"

	lines := Protected(text, store)
	if !containsPrefix(lines, "SKILL-DRIFT PROTECTED CHANGED:") {
		t.Fatalf("report = %q, want a CHANGED line when the section vanishes", lines)
	}
}

func TestProtectedUncheckedWhenBaselineFails(t *testing.T) {
	cases := []struct {
		name  string
		store *fakeStore
		want  string
	}{
		{
			name:  "unreadable",
			store: &fakeStore{readErr: errors.New("permission denied")},
			want:  "SKILL-DRIFT PROTECTED unchecked: cannot read the baseline " + baselinePath + ": permission denied",
		},
		{
			name:  "unwritable",
			store: &fakeStore{writeErr: errors.New("read-only file system")},
			want:  "SKILL-DRIFT PROTECTED unchecked: cannot write the baseline " + baselinePath + ": read-only file system",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := Protected(fullText, c.store)
			if len(lines) != 1 || lines[0] != c.want {
				t.Fatalf("report = %q, want exactly %q (never an ok line)", lines, c.want)
			}
		})
	}
}

func TestPyRepr(t *testing.T) {
	cases := []struct{ in, want string }{
		{"SIGQUIT", "'SIGQUIT'"},
		{"Sloan's explicit approval", `"Sloan's explicit approval"`},
		{`a ' and " both`, `'a \' and " both'`},
	}
	for _, c := range cases {
		if got := pyRepr(c.in); got != c.want {
			t.Errorf("pyRepr(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func contains(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}

func containsPrefix(lines []string, prefix string) bool {
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
