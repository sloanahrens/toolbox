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
PARKED by Sloan
never print
Sloan's explicit approval
Updated 2026-11-11
`

const (
	stateDir     = "/state"
	baselineFile = "/state/skill-protected.sha"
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
	var stdout, stderr bytes.Buffer
	code := run(args, func(key string) string { return env[key] }, home, files, fakeRigs{}, testNow, &stdout, &stderr)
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

	code, out, errOut = runCommand(t, reportArgs(stateDir), nil, goodHome, files)
	if code != exitOK || !strings.Contains(out, "SKILL-DRIFT PROTECTED ok (6 phrases, section hash unchanged)") {
		t.Fatalf("second run: exit = %d, stdout = %q, stderr = %q", code, out, errOut)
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

var _ skilldrift.RigLister = fakeRigs{}
