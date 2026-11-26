package skilldrift

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

// fakeFS is an in-memory filesystem: files holds the contents (writes land
// here too), errs makes a read of that path fail, and writeErr makes every
// write and mkdir fail.
type fakeFS struct {
	files    map[string]string
	errs     map[string]error
	writeErr error
}

func (f fakeFS) ReadFile(path string) ([]byte, error) {
	if err, ok := f.errs[path]; ok {
		return nil, err
	}
	if body, ok := f.files[path]; ok {
		return []byte(body), nil
	}
	return nil, fs.ErrNotExist
}

func (f fakeFS) WriteFile(path string, data []byte, _ fs.FileMode) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.files[path] = string(data)
	return nil
}

func (f fakeFS) MkdirAll(string, fs.FileMode) error { return f.writeErr }

type fakeRigs struct {
	out string
	err error
}

func (f fakeRigs) RigList(string) (string, error) { return f.out, f.err }

func baseFiles() map[string]string {
	return map[string]string{
		"/town/settings/config.json":   `{"polecat_pool":{"max_seats":6}}`,
		"/home/.config/om/config.json": `{"backend":["opus"]}`,
	}
}

func testOptions() Options {
	return Options{Town: "/town", OMConfig: "/home/.config/om/config.json", Budget: 4096, StaleDays: 7}
}

func factsLines(t *testing.T, text string, files map[string]string, errs map[string]error, rigs fakeRigs, now time.Time) []string {
	t.Helper()
	lines := Facts(text, testOptions(), fakeFS{files: files, errs: errs}, rigs, now)
	if len(lines) < 3 {
		t.Fatalf("Facts returned %d lines, want at least 3: %q", len(lines), lines)
	}
	return lines
}

var factsNow = time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)

func TestFactsSeatCap(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		files      map[string]string
		errs       map[string]error
		want       string
		wantPrefix bool
	}{
		{
			name:  "agrees",
			text:  "The pool holds `max_overflow` 6.",
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS seat cap ok (6)",
		},
		{
			name:  "agrees on max_overflow when max_seats is absent",
			text:  "The pool holds `max_overflow` 7.",
			files: map[string]string{"/town/settings/config.json": `{"polecat_pool":{"max_overflow":7}}`},
			want:  "SKILL-DRIFT FACTS seat cap ok (7)",
		},
		{
			name:  "contradicts",
			text:  "The pool holds `max_overflow` 5.",
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS seat cap: settings say max_seats 6, the skill says 5",
		},
		{
			name:  "two claims cannot both match",
			text:  "`max_overflow` 7 or `max_overflow` 6",
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS seat cap: settings say max_seats 6, the skill says 6,7",
		},
		{
			name:  "agrees on max_total",
			text:  "The pool holds `max_total` 6.",
			files: map[string]string{"/town/settings/config.json": `{"polecat_pool":{"max_total":6}}`},
			want:  "SKILL-DRIFT FACTS seat cap ok (6)",
		},
		{
			name:  "max_total wins over max_seats",
			text:  "The pool holds `max_total` 6.",
			files: map[string]string{"/town/settings/config.json": `{"polecat_pool":{"max_total":6,"max_seats":7}}`},
			want:  "SKILL-DRIFT FACTS seat cap ok (6)",
		},
		{
			name:  "contradicts on max_total",
			text:  "The pool holds `max_total` 5.",
			files: map[string]string{"/town/settings/config.json": `{"polecat_pool":{"max_total":6}}`},
			want:  "SKILL-DRIFT FACTS seat cap: settings say max_total 6, the skill says 5",
		},
		{
			name:  "no key and no claim",
			text:  "The pool has a cap.",
			files: map[string]string{"/town/settings/config.json": `{"polecat_pool":{}}`},
			want:  "SKILL-DRIFT FACTS seat cap ok (no claim)",
		},
		{
			name:  "unreadable settings and no claim",
			text:  "The pool has a cap.",
			files: baseFiles(),
			errs:  map[string]error{"/town/settings/config.json": errors.New("permission denied")},
			want:  "SKILL-DRIFT FACTS seat cap ok (no claim)",
		},
		{
			name:       "malformed settings and no claim",
			text:       "The pool has a cap.",
			files:      map[string]string{"/town/settings/config.json": `{nope`},
			want:       "SKILL-DRIFT FACTS seat cap ok (no claim)",
			wantPrefix: true,
		},
		{
			name:  "no claim is not a contradiction",
			text:  "The pool has a cap.",
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS seat cap ok (6)",
		},
		{
			name:  "unreadable settings",
			text:  "`max_overflow` 6",
			files: baseFiles(),
			errs:  map[string]error{"/town/settings/config.json": errors.New("permission denied")},
			want:  "SKILL-DRIFT FACTS seat cap unchecked: cannot read /town/settings/config.json: permission denied",
		},
		{
			name:       "malformed settings",
			text:       "`max_overflow` 6",
			files:      map[string]string{"/town/settings/config.json": `{nope`},
			want:       "SKILL-DRIFT FACTS seat cap unchecked: /town/settings/config.json is not valid JSON",
			wantPrefix: true,
		},
		{
			name:  "settings state no cap",
			text:  "`max_overflow` 6",
			files: map[string]string{"/town/settings/config.json": `{"polecat_pool":{}}`},
			want:  "SKILL-DRIFT FACTS seat cap unchecked: settings/config.json states neither polecat_pool.max_seats nor polecat_pool.max_overflow",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := factsLines(t, c.text, c.files, c.errs, fakeRigs{}, factsNow)
			if c.wantPrefix {
				if !strings.HasPrefix(lines[0], c.want) {
					t.Fatalf("line = %q, want prefix %q", lines[0], c.want)
				}
				return
			}
			if lines[0] != c.want {
				t.Fatalf("line = %q, want %q", lines[0], c.want)
			}
		})
	}
}

func TestFactsOMBackend(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		om         string
		files      map[string]string
		errs       map[string]error
		want       string
		wantPrefix bool
	}{
		{
			name:  "not Sonnet, skill silent",
			text:  "The town runs.",
			om:    `{"backend":["opus"]}`,
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS om backend ok (default)",
		},
		{
			name:  "Sonnet, skill states it",
			text:  "om reviews run on Claude Sonnet when asked.",
			om:    `{"backend":["claude","sonnet"]}`,
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS om backend ok (Sonnet)",
		},
		{
			name:  "Sonnet configured, skill silent",
			text:  "The town runs.",
			om:    `{"backend":["sonnet"]}`,
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS om backend: config is Sonnet, the skill does not state the Sonnet exception",
		},
		{
			name:  "Sonnet not configured, skill states it",
			text:  "om reviews run on Claude Sonnet when asked.",
			om:    `{"backend":["opus"]}`,
			files: baseFiles(),
			want:  "SKILL-DRIFT FACTS om backend: config is not Sonnet, the skill states the Sonnet exception",
		},
		{
			name:  "unreadable om config",
			text:  "The town runs.",
			files: baseFiles(),
			errs:  map[string]error{"/home/.config/om/config.json": errors.New("permission denied")},
			want:  "SKILL-DRIFT FACTS om backend unchecked: cannot read /home/.config/om/config.json: permission denied",
		},
		{
			name:       "malformed om config",
			text:       "The town runs.",
			om:         `{"backend":"sonnet"}`,
			files:      baseFiles(),
			want:       "SKILL-DRIFT FACTS om backend unchecked: /home/.config/om/config.json is not valid JSON",
			wantPrefix: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := c.files
			if c.om != "" {
				files = map[string]string{
					"/town/settings/config.json":   `{"polecat_pool":{"max_seats":6}}`,
					"/home/.config/om/config.json": c.om,
				}
			}
			lines := factsLines(t, c.text, files, c.errs, fakeRigs{}, factsNow)
			if c.wantPrefix {
				if !strings.HasPrefix(lines[1], c.want) {
					t.Fatalf("line = %q, want prefix %q", lines[1], c.want)
				}
				return
			}
			if lines[1] != c.want {
				t.Fatalf("line = %q, want %q", lines[1], c.want)
			}
		})
	}
}

func rigOutput(names ...string) string {
	var b strings.Builder
	b.WriteString("Rigs in /town:\n\n")
	for _, name := range names {
		b.WriteString("🟢 " + name + "\n   Sessions: 0\n   Polecats: 0  Crew: 0\n\n")
	}
	return b.String()
}

func TestFactsRigCount(t *testing.T) {
	five := rigOutput("a", "b", "c", "d", "e")
	cases := []struct {
		name string
		text string
		rigs fakeRigs
		want string
	}{
		{
			name: "agrees",
			text: "The town at /town runs five rigs today.",
			rigs: fakeRigs{out: five},
			want: "SKILL-DRIFT FACTS rig count ok (5)",
		},
		{
			name: "contradicts",
			text: "The town at /town runs six rigs today.",
			rigs: fakeRigs{out: five},
			want: "SKILL-DRIFT FACTS rig count: gt lists 5 (a,b,c,d,e), the skill says six",
		},
		{
			name: "only the intro line is read",
			text: "The town at /town runs tools.\nIt once said six rigs.",
			rigs: fakeRigs{out: five},
			want: "SKILL-DRIFT FACTS rig count ok (5)",
		},
		{
			name: "no claim",
			text: "The town runs tools.",
			rigs: fakeRigs{out: five},
			want: "SKILL-DRIFT FACTS rig count ok (5)",
		},
		{
			name: "empty listing",
			text: "The town at /town runs six rigs today.",
			rigs: fakeRigs{},
			want: "SKILL-DRIFT FACTS rig count unchecked: gt rig list named no rig",
		},
		{
			name: "unparseable listing, no claim",
			text: "The town runs tools.",
			rigs: fakeRigs{out: "unexpected output\nwith no rig lines\n"},
			want: "SKILL-DRIFT FACTS rig count unchecked: gt rig list named no rig",
		},
		{
			name: "lister fails",
			text: "The town at /town runs five rigs today.",
			rigs: fakeRigs{err: errors.New("gt rig list: exit status 1")},
			want: "SKILL-DRIFT FACTS rig count unchecked (gt rig list: exit status 1)",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := factsLines(t, c.text, baseFiles(), nil, c.rigs, factsNow)
			if lines[2] != c.want {
				t.Fatalf("line = %q, want %q", lines[2], c.want)
			}
		})
	}
}

func TestFactsUpdated(t *testing.T) {
	cases := []struct {
		name string
		text string
		now  time.Time
		want string
	}{
		{
			name: "fresh enough",
			text: "Updated 2026-11-09.\n",
			now:  time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC),
			want: "",
		},
		{
			name: "stale",
			text: "Updated 2026-11-01.\n",
			now:  time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC),
			want: "SKILL-DRIFT FACTS 'Updated 2026-11-01' is 10 days old; bump it with any edit",
		},
		{
			name: "impossible date",
			text: "Updated 2026-13-45.\n",
			now:  time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC),
			want: "SKILL-DRIFT FACTS 'Updated 2026-13-45' is not a valid date; fix the claim",
		},
		{
			name: "no claim",
			text: "No date here.\n",
			now:  time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC),
			want: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := factsLines(t, c.text, baseFiles(), nil, fakeRigs{}, c.now)
			if c.want == "" {
				if len(lines) != 3 {
					t.Fatalf("lines = %q, want no Updated line", lines)
				}
				return
			}
			if len(lines) != 4 || lines[3] != c.want {
				t.Fatalf("lines = %q, want Updated line %q", lines, c.want)
			}
		})
	}
}

func TestParseRigList(t *testing.T) {
	raw := "Rigs in /town:\n\n" +
		"🟢 toolbox\n   Sessions: 1\n   Polecats: 1  Crew: 0\n\n" +
		"⚫ om\n   Sessions: 0\n   Polecats: 0  Crew: 0\n\n" +
		"   Sessions: not a rig line\n" +
		"trailing line\n"
	got := parseRigList(raw)
	want := []string{"toolbox", "om"}
	if len(got) != len(want) {
		t.Fatalf("parseRigList = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parseRigList = %q, want %q", got, want)
		}
	}
}
