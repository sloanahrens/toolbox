package main

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"gt.local/toolbox/internal/skilldrift"
)

const skillText = `## Judgment calls you hold
I hold them.
SIGQUIT
UNPARKED
PARKED by the operator
the operator's explicit approval
Updated 2026-11-11
`

const (
	stateDir     = "/state"
	baselineFile = "/state/skill-protected.sha"
	phrasesFile  = "/state/skill-drift-protected.txt"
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

type fakeRigs struct{ out string }

func (f fakeRigs) RigList(string) (string, error) { return f.out, nil }

var testNow = time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)

func testFiles() fakeFS {
	return fakeFS{files: map[string]string{
		"/skill.md":                    skillText,
		"/town/settings/config.json":   `{"polecat_pool":{"max_seats":6}}`,
		"/home/.config/om/config.json": `{"backend":["opus"]}`,
	}}
}

func runCommand(t *testing.T, args []string, env map[string]string, home func() (string, error), files fakeFS) (int, string, string) {
	t.Helper()
	return runWithRigs(t, args, env, home, files, fakeRigs{})
}

func runWithRigs(t *testing.T, args []string, env map[string]string, home func() (string, error), files fakeFS, rigs skilldrift.RigLister) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, func(key string) string { return env[key] }, home, files, rigs, testNow, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func goodHome() (string, error) { return "/home", nil }

func reportArgs(state string) []string {
	return []string{"--file", "/skill.md", "--town", "/town", "--state-dir", state}
}

func TestRunPrintsTheReport(t *testing.T) {
	files := testFiles()
	code, out, errOut := runCommand(t, reportArgs(stateDir), nil, goodHome, files)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, exitOK, errOut)
	}
	for _, want := range []string{
		"SKILL-DRIFT SIZE ",
		"SKILL-DRIFT PROTECTED phrases file seeded at " + phrasesFile + " (4 phrases)",
		"SKILL-DRIFT PROTECTED baseline written from the current file for 'Judgment calls you hold'",
		"SKILL-DRIFT FACTS seat cap ok (6)",
		"SKILL-DRIFT TRIM biggest sections: ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout = %q, want it to contain %q", out, want)
		}
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
	if _, ok := files.files[baselineFile]; !ok {
		t.Fatalf("baseline not written through the filesystem at %s", baselineFile)
	}
	if _, ok := files.files[phrasesFile]; !ok {
		t.Fatalf("phrases file not seeded through the filesystem at %s", phrasesFile)
	}

	code, out, errOut = runCommand(t, reportArgs(stateDir), nil, goodHome, files)
	if code != exitOK || !strings.Contains(out, "SKILL-DRIFT PROTECTED ok (4 phrases, section hash unchanged)") {
		t.Fatalf("second run: exit = %d, stdout = %q, stderr = %q", code, out, errOut)
	}
	if strings.Contains(out, "phrases file seeded at") {
		t.Fatalf("second run = %q, want the seeding reported once", out)
	}
}

func TestRunRefusesUnreadableSkillFile(t *testing.T) {
	missing := []string{"--file", "/missing.md", "--town", "/town", "--state-dir", stateDir}
	code, out, errOut := runCommand(t, missing, nil, goodHome, testFiles())
	if code != exitRefused {
		t.Fatalf("exit = %d, want %d", code, exitRefused)
	}
	if out != "" {
		t.Fatalf("stdout = %q, want no report", out)
	}
	if !strings.Contains(errOut, "SKILL-DRIFT ERROR cannot read /missing.md") {
		t.Fatalf("stderr = %q, want the cannot-read error", errOut)
	}
}

func TestRunRefusesBadEnvironment(t *testing.T) {
	code, _, errOut := runCommand(t,
		[]string{"--file", "/skill.md", "--state-dir", stateDir},
		map[string]string{"SKILL_BUDGET": "forty"}, goodHome, testFiles())
	if code != exitRefused || !strings.Contains(errOut, "SKILL_BUDGET") {
		t.Fatalf("exit = %d, stderr = %q, want a refusal naming SKILL_BUDGET", code, errOut)
	}
}

func TestRunRefusesUnresolvableHome(t *testing.T) {
	code, _, errOut := runCommand(t, nil, nil, func() (string, error) { return "", errors.New("HOME is unset") }, testFiles())
	if code != exitRefused || !strings.Contains(errOut, "home directory") {
		t.Fatalf("exit = %d, stderr = %q, want a home-directory refusal", code, errOut)
	}
}

func TestRunRefusesUnknownFlag(t *testing.T) {
	code, out, errOut := runCommand(t, []string{"--nope"}, nil, goodHome, testFiles())
	if code != exitRefused {
		t.Fatalf("exit = %d, want %d (stdout %q, stderr %q)", code, exitRefused, out, errOut)
	}
}

// A baseline that cannot be read or written is a finding, not a refusal: the
// report prints it as unchecked and the command exits 0.
func TestRunReportsBaselineFailuresAsUnchecked(t *testing.T) {
	cases := []struct {
		name  string
		files func() fakeFS
		want  string
	}{
		{
			name: "unreadable baseline",
			files: func() fakeFS {
				f := testFiles()
				f.errs = map[string]error{baselineFile: errors.New("permission denied")}
				return f
			},
			want: "SKILL-DRIFT PROTECTED unchecked: cannot read the baseline " + baselineFile + ": permission denied",
		},
		{
			name: "state directory cannot be made",
			files: func() fakeFS {
				f := testFiles()
				f.writeErr = errors.New("read-only file system")
				return f
			},
			want: "SKILL-DRIFT PROTECTED unchecked: cannot write the baseline " + baselineFile + ": read-only file system",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runCommand(t, reportArgs(stateDir), nil, goodHome, c.files())
			if code != exitOK {
				t.Fatalf("exit = %d, want %d (stderr %q)", code, exitOK, errOut)
			}
			if !strings.Contains(out, c.want) {
				t.Fatalf("stdout = %q, want it to contain %q", out, c.want)
			}
		})
	}
}

func TestRunAcceptBaselineRewritesTheSectionHash(t *testing.T) {
	files := testFiles()
	if code, out, errOut := runCommand(t, reportArgs(stateDir), nil, goodHome, files); code != exitOK {
		t.Fatalf("seed run: exit = %d, stdout = %q, stderr = %q", code, out, errOut)
	}
	before := files.files[baselineFile]
	files.files["/skill.md"] = strings.Replace(skillText, "I hold them.", "I hold them, and one more.", 1)

	code, out, errOut := runCommand(t, reportArgs(stateDir), nil, goodHome, files)
	if code != exitOK || !strings.Contains(out, "SKILL-DRIFT PROTECTED CHANGED:") {
		t.Fatalf("changed run: exit = %d, stdout = %q, stderr = %q, want a CHANGED line", code, out, errOut)
	}

	acceptArgs := append(reportArgs(stateDir), "--accept-baseline")
	code, out, errOut = runCommand(t, acceptArgs, nil, goodHome, files)
	want := "SKILL-DRIFT PROTECTED baseline accepted from the current file for 'Judgment calls you hold'"
	if code != exitOK || !strings.Contains(out, want) {
		t.Fatalf("accept run: exit = %d, stdout = %q, stderr = %q, want %q", code, out, errOut, want)
	}
	if after := files.files[baselineFile]; after == before {
		t.Fatalf("baseline unchanged after --accept-baseline (%q)", after)
	}

	code, out, errOut = runCommand(t, reportArgs(stateDir), nil, goodHome, files)
	if code != exitOK || strings.Contains(out, "SKILL-DRIFT PROTECTED CHANGED:") {
		t.Fatalf("run after accepting: exit = %d, stdout = %q, stderr = %q, want no CHANGED line", code, out, errOut)
	}
}

func TestRunPhrasesFileFlag(t *testing.T) {
	files := testFiles()
	args := append(reportArgs(stateDir), "--phrases-file", "/custom/phrases.txt")
	code, out, errOut := runCommand(t, args, nil, goodHome, files)
	if code != exitOK {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, out, errOut)
	}
	if !strings.Contains(out, "phrases file seeded at /custom/phrases.txt (4 phrases)") {
		t.Fatalf("stdout = %q, want the seed at the flag's path", out)
	}
	if _, ok := files.files["/custom/phrases.txt"]; !ok {
		t.Fatalf("phrases not seeded at the flag's path")
	}
	if _, ok := files.files[phrasesFile]; ok {
		t.Fatalf("seeded %s though --phrases-file named another path", phrasesFile)
	}
}

func TestRunPhrasesFileFollowsStateDir(t *testing.T) {
	files := testFiles()
	code, out, errOut := runCommand(t, reportArgs("/other-state"), nil, goodHome, files)
	if code != exitOK {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, out, errOut)
	}
	if !strings.Contains(out, "phrases file seeded at /other-state/skill-drift-protected.txt (4 phrases)") {
		t.Fatalf("stdout = %q, want the phrases file beside --state-dir", out)
	}
}

func TestRunHelpDocumentsTheFlags(t *testing.T) {
	code, out, errOut := runCommand(t, []string{"--help"}, nil, goodHome, testFiles())
	if code != exitOK {
		t.Fatalf("--help exit = %d, want %d (stdout %q, stderr %q)", code, exitOK, out, errOut)
	}
	for _, want := range []string{"-phrases-file", "skill-drift-protected.txt", "-accept-baseline"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("--help output = %q, want it to mention %q", errOut, want)
		}
	}
}

// defaultBudgetFile is the handbook budget file under goodHome.
const defaultBudgetFile = "/home/.claude/docs/handbook-budget"

func TestBudgetSourceOnTheSizeLine(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		env   map[string]string
		files map[string]string
		want  string
	}{
		{
			name:  "file present at the default path",
			files: map[string]string{defaultBudgetFile: "77\n"},
			want:  "budget 77 (source: file)",
		},
		{
			name:  "budget-file flag names another path",
			args:  []string{"--budget-file", "/custom/budget"},
			files: map[string]string{"/custom/budget": "77"},
			want:  "budget 77 (source: file)",
		},
		{
			name: "file absent keeps the old default",
			want: "budget 40960 (source: default)",
		},
		{
			name: "SKILL_BUDGET still sets the default when the file is absent",
			env:  map[string]string{"SKILL_BUDGET": "5000"},
			want: "budget 5000 (source: default)",
		},
		{
			name:  "flag given wins, and the file is not read",
			args:  []string{"--budget", "100"},
			files: map[string]string{defaultBudgetFile: "forty"},
			want:  "budget 100 (source: given)",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := testFiles()
			for path, body := range c.files {
				files.files[path] = body
			}
			args := append(reportArgs(stateDir), c.args...)
			code, out, errOut := runCommand(t, args, c.env, goodHome, files)
			if code != exitOK || !strings.Contains(out, c.want) {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q, want %q on the size line", code, out, errOut, c.want)
			}
		})
	}
}

func TestBudgetFileRefusals(t *testing.T) {
	cases := []struct {
		name    string
		files   func() fakeFS
		wantErr string
	}{
		{
			name: "file is not a whole number",
			files: func() fakeFS {
				f := testFiles()
				f.files[defaultBudgetFile] = "forty"
				return f
			},
			wantErr: "SKILL-DRIFT ERROR " + defaultBudgetFile + " does not hold a whole number",
		},
		{
			name: "file cannot be read",
			files: func() fakeFS {
				f := testFiles()
				f.errs = map[string]error{defaultBudgetFile: errors.New("permission denied")}
				return f
			},
			wantErr: "SKILL-DRIFT ERROR cannot read " + defaultBudgetFile,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runCommand(t, reportArgs(stateDir), nil, goodHome, c.files())
			if code != exitRefused {
				t.Fatalf("exit = %d, want %d (stdout %q)", code, exitRefused, out)
			}
			if out != "" {
				t.Fatalf("stdout = %q, want no report", out)
			}
			if !strings.Contains(errOut, c.wantErr) {
				t.Fatalf("stderr = %q, want it to contain %q", errOut, c.wantErr)
			}
		})
	}
}

var _ skilldrift.RigLister = fakeRigs{}

// cleanRigList is a `gt rig list` with one rig, so the rig count fact agrees
// with the skill text, which states no count.
const cleanRigList = "Rigs in /town:\n\n🟢 toolbox\n   Sessions: 1\n   Polecats: 1  Crew: 0\n"

// runReport runs the report with extra flags appended to the state-dir flags.
func runReport(t *testing.T, extra []string, files fakeFS, rigs string) (int, string, string) {
	t.Helper()
	return runWithRigs(t, append(reportArgs(stateDir), extra...), nil, goodHome, files, fakeRigs{out: rigs})
}

// seededFiles runs the report once, so the baseline and the phrases file exist
// and the next run reads them back as agreement.
func seededFiles(t *testing.T) fakeFS {
	t.Helper()
	files := testFiles()
	if code, _, errOut := runReport(t, nil, files, cleanRigList); code != exitOK {
		t.Fatalf("seeding run: exit = %d, want %d (stderr %q)", code, exitOK, errOut)
	}
	return files
}

func TestRunStrictExitCodes(t *testing.T) {
	cases := []struct {
		name    string
		extra   []string
		files   func(t *testing.T) fakeFS
		rigs    string
		want    int
		wantOut string
	}{
		{
			name:    "clean report exits 0",
			extra:   []string{"-strict"},
			files:   seededFiles,
			rigs:    cleanRigList,
			want:    exitOK,
			wantOut: "SKILL-DRIFT PROTECTED ok (4 phrases, section hash unchanged)",
		},
		{
			name:    "first run writes the baseline and seeds the phrases without failing",
			extra:   []string{"-strict"},
			files:   func(*testing.T) fakeFS { return testFiles() },
			rigs:    cleanRigList,
			want:    exitOK,
			wantOut: "SKILL-DRIFT PROTECTED baseline written from the current file",
		},
		{
			name:    "over budget exits 1",
			extra:   []string{"-strict", "-budget", "10"},
			files:   seededFiles,
			rigs:    cleanRigList,
			want:    exitProblem,
			wantOut: "SKILL-DRIFT SIZE OVER",
		},
		{
			name:    "over budget without -strict still exits 0",
			extra:   []string{"-budget", "10"},
			files:   seededFiles,
			rigs:    cleanRigList,
			want:    exitOK,
			wantOut: "SKILL-DRIFT SIZE OVER",
		},
		{
			name:  "protected phrase missing exits 1",
			extra: []string{"-strict"},
			files: func(*testing.T) fakeFS {
				f := testFiles()
				f.files[phrasesFile] = "SIGQUIT\nGONE PHRASE\n"
				return f
			},
			rigs:    cleanRigList,
			want:    exitProblem,
			wantOut: "SKILL-DRIFT PROTECTED MISSING: 'GONE PHRASE' is gone",
		},
		{
			name:  "judgment-call section changed exits 1",
			extra: []string{"-strict"},
			files: func(t *testing.T) fakeFS {
				f := seededFiles(t)
				f.files["/skill.md"] = strings.Replace(skillText, "I hold them.", "I hold other things.", 1)
				return f
			},
			rigs:    cleanRigList,
			want:    exitProblem,
			wantOut: "SKILL-DRIFT PROTECTED CHANGED",
		},
		{
			name:  "unreadable baseline is unchecked and exits 1",
			extra: []string{"-strict"},
			files: func(*testing.T) fakeFS {
				f := testFiles()
				f.errs = map[string]error{baselineFile: errors.New("permission denied")}
				return f
			},
			rigs:    cleanRigList,
			want:    exitProblem,
			wantOut: "SKILL-DRIFT PROTECTED unchecked: cannot read the baseline " + baselineFile,
		},
		{
			name:    "rig list naming no rig is unchecked and exits 1",
			extra:   []string{"-strict"},
			files:   seededFiles,
			rigs:    "",
			want:    exitProblem,
			wantOut: "SKILL-DRIFT FACTS rig count unchecked: gt rig list named no rig",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runReport(t, c.extra, c.files(t), c.rigs)
			if code != c.want {
				t.Fatalf("exit = %d, want %d (stdout %q, stderr %q)", code, c.want, out, errOut)
			}
			if !strings.Contains(out, c.wantOut) {
				t.Fatalf("stdout = %q, want the report to contain %q", out, c.wantOut)
			}
		})
	}
}

// A refusal stays a refusal under -strict: the report never printed, so the
// strict check never ran, and the command exits 2, not 1.
func TestRunStrictKeepsRefusalAtTwo(t *testing.T) {
	code, out, errOut := runWithRigs(t,
		[]string{"-strict", "--file", "/missing.md", "--town", "/town", "--state-dir", stateDir},
		nil, goodHome, testFiles(), fakeRigs{out: cleanRigList})
	if code != exitRefused {
		t.Fatalf("exit = %d, want %d (stdout %q)", code, exitRefused, out)
	}
	if out != "" || !strings.Contains(errOut, "SKILL-DRIFT ERROR cannot read /missing.md") {
		t.Fatalf("stdout = %q, stderr = %q, want no report and the cannot-read error", out, errOut)
	}
}
