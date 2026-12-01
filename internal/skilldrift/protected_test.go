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
PARKED by the operator
the operator's explicit approval

## Notes
`

const (
	baselinePath = "/state/skill-protected.sha"
	phrasesPath  = "/state/skill-drift-protected.txt"
	seededLine   = "SKILL-DRIFT PROTECTED phrases file seeded at " + phrasesPath + " (4 phrases)"
)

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

// newDeps returns a phrases file and a baseline store over one empty in-memory
// filesystem, plus that filesystem, so a test can see both files the report
// writes.
func newDeps() (Phrases, Store, fakeFS) {
	files := fakeFS{files: map[string]string{}}
	return NewFilePhrases(files, phrasesPath), NewFileStore(files, baselinePath), files
}

func seedPhraseFile(files map[string]string) {
	files[phrasesPath] = strings.Join(seedPhrases, "\n") + "\n"
}

func TestProtectedSeedsPhrasesFileOnFirstRun(t *testing.T) {
	phrases, store, files := newDeps()

	first := Protected(fullText, phrases, store, false)
	if !contains(first, seededLine) {
		t.Fatalf("first report = %q, want the seeding line %q", first, seededLine)
	}
	if got, want := files.files[phrasesPath], strings.Join(seedPhrases, "\n")+"\n"; got != want {
		t.Fatalf("phrases file = %q, want the in-code seed %q", got, want)
	}

	second := Protected(fullText, phrases, store, false)
	if contains(second, seededLine) {
		t.Fatalf("second report = %q, want the seeding line reported once", second)
	}
	if !contains(second, "SKILL-DRIFT PROTECTED ok (4 phrases, section hash unchanged)") {
		t.Fatalf("second report = %q, want an ok line from the file now present", second)
	}
}

func TestProtectedReadsPhrasesFileWhenPresent(t *testing.T) {
	phrases, store, files := newDeps()
	text := "## Judgment calls you hold\ncustom phrase\n"
	seedPhraseFile(files.files)
	files.files[phrasesPath] = "custom phrase\n"
	files.files[baselinePath] = sectionHash(text) + "\n"

	lines := Protected(text, phrases, store, false)
	want := "SKILL-DRIFT PROTECTED ok (1 phrase, section hash unchanged)"
	if !contains(lines, want) {
		t.Fatalf("report = %q, want %q (the file's list, not the seed)", lines, want)
	}
}

func TestProtectedMissingPhrase(t *testing.T) {
	cases := []struct {
		phrase string
		repr   string
	}{
		{phrase: "SIGQUIT", repr: "'SIGQUIT'"},
		{phrase: "UNPARKED", repr: "'UNPARKED'"},
		{phrase: "PARKED by the operator", repr: "'PARKED by the operator'"},
		{phrase: "the operator's explicit approval", repr: `"the operator's explicit approval"`},
	}
	for _, c := range cases {
		t.Run(c.phrase, func(t *testing.T) {
			text := strings.ReplaceAll(fullText, c.phrase, "removed")
			phrases, store, files := newDeps()
			seedPhraseFile(files.files)
			lines := Protected(text, phrases, store, false)
			want := "SKILL-DRIFT PROTECTED MISSING: " + c.repr +
				" is gone from the skill; restore it unless the operator approved removing it"
			if !contains(lines, want) {
				t.Fatalf("report = %q, want it to contain %q", lines, want)
			}
			if containsPrefix(lines, "SKILL-DRIFT PROTECTED ok") {
				t.Fatalf("report = %q claims ok while a phrase is missing", lines)
			}
		})
	}
}

func TestProtectedChangedAgainstBaseline(t *testing.T) {
	phrases, store, files := newDeps()
	seedPhraseFile(files.files)
	files.files[baselinePath] = "oldhash\n"

	lines := Protected(fullText, phrases, store, false)
	want := "SKILL-DRIFT PROTECTED CHANGED: the 'Judgment calls you hold' section differs from the baseline; " +
		"it changes only with the operator's approval (after approval: run --accept-baseline, or delete " + baselinePath + " to re-baseline)"
	if !contains(lines, want) {
		t.Fatalf("report = %q, want it to contain %q", lines, want)
	}
	if got := files.files[baselinePath]; got != "oldhash\n" {
		t.Fatalf("a changed section must not rewrite the baseline; file = %q", got)
	}
}

func TestProtectedChangedWhenSectionDisappears(t *testing.T) {
	text := strings.ReplaceAll(fullText, "## Judgment calls you hold", "## Judgement calls you hold")
	phrases, store, files := newDeps()
	seedPhraseFile(files.files)
	files.files[baselinePath] = sectionHash(fullText) + "\n"

	lines := Protected(text, phrases, store, false)
	if !containsPrefix(lines, "SKILL-DRIFT PROTECTED CHANGED:") {
		t.Fatalf("report = %q, want a CHANGED line when the section vanishes", lines)
	}
}

func TestProtectedAcceptBaselineRewritesTheHash(t *testing.T) {
	phrases, store, files := newDeps()
	seedPhraseFile(files.files)
	files.files[baselinePath] = "oldhash\n"

	lines := Protected(fullText, phrases, store, true)
	want := "SKILL-DRIFT PROTECTED baseline accepted from the current file for 'Judgment calls you hold'"
	if !contains(lines, want) {
		t.Fatalf("report = %q, want the accepted line %q", lines, want)
	}
	if got, want := files.files[baselinePath], sectionHash(fullText)+"\n"; got != want {
		t.Fatalf("baseline = %q, want the accepted hash %q", got, want)
	}

	next := Protected(fullText, phrases, store, false)
	if containsPrefix(next, "SKILL-DRIFT PROTECTED CHANGED:") {
		t.Fatalf("report after accepting = %q, want no CHANGED line", next)
	}
	if !contains(next, "SKILL-DRIFT PROTECTED ok (4 phrases, section hash unchanged)") {
		t.Fatalf("report after accepting = %q, want an ok line", next)
	}
}

func TestProtectedUncheckedWhenPhraseListFails(t *testing.T) {
	cases := []struct {
		name  string
		files func() fakeFS
		want  string
	}{
		{
			name: "unreadable phrases file",
			files: func() fakeFS {
				return fakeFS{files: map[string]string{}, errs: map[string]error{phrasesPath: errors.New("permission denied")}}
			},
			want: "SKILL-DRIFT PROTECTED unchecked: cannot read the phrases file " + phrasesPath + ": permission denied",
		},
		{
			name: "unwritable phrases file",
			files: func() fakeFS {
				return fakeFS{files: map[string]string{}, writeErr: errors.New("read-only file system")}
			},
			want: "SKILL-DRIFT PROTECTED unchecked: cannot write the phrases file " + phrasesPath + ": read-only file system",
		},
		{
			name: "empty phrases file",
			files: func() fakeFS {
				return fakeFS{files: map[string]string{phrasesPath: "\n \n"}}
			},
			want: "SKILL-DRIFT PROTECTED unchecked: the phrases file " + phrasesPath + " holds no phrase; put one phrase per line or delete it to re-seed",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := c.files()
			lines := Protected(fullText, NewFilePhrases(files, phrasesPath), NewFileStore(files, baselinePath), false)
			if !contains(lines, c.want) {
				t.Fatalf("report = %q, want it to contain %q", lines, c.want)
			}
			if containsPrefix(lines, "SKILL-DRIFT PROTECTED ok") {
				t.Fatalf("report = %q claims ok while the phrase list is untrusted", lines)
			}
		})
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
			files := fakeFS{files: map[string]string{phrasesPath: strings.Join(seedPhrases, "\n") + "\n"}}
			lines := Protected(fullText, NewFilePhrases(files, phrasesPath), c.store, false)
			if !contains(lines, c.want) {
				t.Fatalf("report = %q, want it to contain %q (never an ok line)", lines, c.want)
			}
			if containsPrefix(lines, "SKILL-DRIFT PROTECTED ok") {
				t.Fatalf("report = %q claims ok while the baseline is unchecked", lines)
			}
		})
	}
}

func TestSeedPhrasesNameNoPerson(t *testing.T) {
	// The town's policy calls the operator "the operator"; a personal name in a
	// seed phrase is the bug this test guards (tb-l1k).
	names := []struct {
		what  string
		match string
	}{
		{what: "the operator's personal name", match: "Slo" + "an"},
	}
	if len(seedPhrases) == 0 {
		t.Fatal("seedPhrases is empty; the phrases file would seed with no protection")
	}
	for _, phrase := range seedPhrases {
		for _, name := range names {
			if strings.Contains(phrase, name.match) {
				t.Errorf("seed phrase %q names %s (%q); say \"the operator\" instead",
					phrase, name.what, name.match)
			}
		}
	}
}

func TestParsePhrases(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{name: "one per line", in: "a\nb\n", want: []string{"a", "b"}},
		{name: "blank lines and padding", in: "\n  a  \r\n\n b\n\n", want: []string{"a", "b"}},
		{name: "empty", in: "", want: nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parsePhrases(c.in); strings.Join(got, "|") != strings.Join(c.want, "|") {
				t.Errorf("parsePhrases(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestPyRepr(t *testing.T) {
	cases := []struct{ in, want string }{
		{"SIGQUIT", "'SIGQUIT'"},
		{"the operator's explicit approval", `"the operator's explicit approval"`},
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
