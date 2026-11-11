package skilldrift

import (
	"errors"
	"os"
	"path/filepath"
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

type fakeStore struct {
	hash     string
	exists   bool
	readErr  error
	writeErr error
	writes   []string
}

func (s *fakeStore) Read() (string, bool, error) { return s.hash, s.exists, s.readErr }
func (s *fakeStore) Path() string                { return "/state/skill-protected.sha" }
func (s *fakeStore) Write(h string) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.writes = append(s.writes, h)
	return nil
}

func TestProtectedWritesBaselineThenReportsUnchanged(t *testing.T) {
	store := NewFileStore(filepath.Join(t.TempDir(), "skill-protected.sha"))

	first, err := Protected(fullText, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0] != "SKILL-DRIFT PROTECTED baseline written for 'Judgment calls you hold'" {
		t.Fatalf("first report = %q, want the baseline-written line only", first)
	}
	raw, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatalf("baseline not written: %v", err)
	}
	if got, want := string(raw), sectionHash(fullText)+"\n"; got != want {
		t.Fatalf("baseline = %q, want %q", got, want)
	}

	second, err := Protected(fullText, store)
	if err != nil {
		t.Fatal(err)
	}
	want := "SKILL-DRIFT PROTECTED ok (6 phrases, section hash unchanged)"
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
			store := NewFileStore(filepath.Join(t.TempDir(), "skill-protected.sha"))
			lines, err := Protected(text, store)
			if err != nil {
				t.Fatal(err)
			}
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
	store := NewFileStore(filepath.Join(t.TempDir(), "skill-protected.sha"))
	if err := os.WriteFile(store.Path(), []byte("oldhash\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	lines, err := Protected(fullText, store)
	if err != nil {
		t.Fatal(err)
	}
	want := "SKILL-DRIFT PROTECTED CHANGED: the 'Judgment calls you hold' section differs from the baseline; " +
		"it changes only with Sloan's approval (after approval: delete " + store.Path() + " to re-baseline)"
	if !contains(lines, want) {
		t.Fatalf("report = %q, want it to contain %q", lines, want)
	}
	raw, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "oldhash\n" {
		t.Fatalf("a changed section must not rewrite the baseline; file = %q", raw)
	}
}

func TestProtectedChangedWhenSectionDisappears(t *testing.T) {
	text := strings.ReplaceAll(fullText, "## Judgment calls you hold", "## Judgement calls you hold")
	store := NewFileStore(filepath.Join(t.TempDir(), "skill-protected.sha"))
	if err := os.WriteFile(store.Path(), []byte(sectionHash(fullText)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	lines, err := Protected(text, store)
	if err != nil {
		t.Fatal(err)
	}
	if !containsPrefix(lines, "SKILL-DRIFT PROTECTED CHANGED:") {
		t.Fatalf("report = %q, want a CHANGED line when the section vanishes", lines)
	}
}

func TestProtectedReportsBaselineErrors(t *testing.T) {
	cases := []struct {
		name  string
		store *fakeStore
		want  string
	}{
		{name: "unreadable", store: &fakeStore{readErr: errors.New("permission denied")}, want: "read protected baseline"},
		{name: "unwritable", store: &fakeStore{writeErr: errors.New("read-only file system")}, want: "write protected baseline"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Protected(fullText, c.store)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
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
