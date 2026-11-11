package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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

type fakeFS struct {
	files map[string]string
}

func (f fakeFS) ReadFile(path string) ([]byte, error) {
	if body, ok := f.files[path]; ok {
		return []byte(body), nil
	}
	return nil, fs.ErrNotExist
}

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

func TestRunPrintsTheReport(t *testing.T) {
	state := t.TempDir()
	code, out, errOut := runCommand(t,
		[]string{"--file", "/skill.md", "--town", "/town", "--state-dir", state}, nil, goodHome, testFiles())
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, exitOK, errOut)
	}
	for _, want := range []string{
		"SKILL-DRIFT SIZE ",
		"SKILL-DRIFT PROTECTED baseline written for 'Judgment calls you hold'",
		"SKILL-DRIFT FACT seat cap ok (6)",
		"SKILL-DRIFT TRIM biggest sections: ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout = %q, want it to contain %q", out, want)
		}
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
	if _, err := os.Stat(filepath.Join(state, "skill-protected.sha")); err != nil {
		t.Fatalf("baseline not written in the state dir: %v", err)
	}

	code, out, errOut = runCommand(t,
		[]string{"--file", "/skill.md", "--town", "/town", "--state-dir", state}, nil, goodHome, testFiles())
	if code != exitOK || !strings.Contains(out, "SKILL-DRIFT PROTECTED ok (6 phrases, section hash unchanged)") {
		t.Fatalf("second run: exit = %d, stdout = %q, stderr = %q", code, out, errOut)
	}
}

func TestRunRefusesUnreadableSkillFile(t *testing.T) {
	code, out, errOut := runCommand(t,
		[]string{"--file", "/missing.md", "--town", "/town", "--state-dir", t.TempDir()}, nil, goodHome, testFiles())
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
		[]string{"--file", "/skill.md", "--state-dir", t.TempDir()},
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

func TestRunRefusesUnwritableStateDir(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCommand(t,
		[]string{"--file", "/skill.md", "--town", "/town", "--state-dir", blocker}, nil, goodHome, testFiles())
	if code != exitRefused || !strings.Contains(errOut, "cannot create state directory") {
		t.Fatalf("exit = %d, stderr = %q, want a state-directory refusal", code, errOut)
	}
}

func TestRunRefusesUnreadableBaseline(t *testing.T) {
	state := t.TempDir()
	if err := os.Mkdir(filepath.Join(state, "skill-protected.sha"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCommand(t,
		[]string{"--file", "/skill.md", "--town", "/town", "--state-dir", state}, nil, goodHome, testFiles())
	if code != exitRefused {
		t.Fatalf("exit = %d, want %d", code, exitRefused)
	}
	if out != "" || !strings.Contains(errOut, "SKILL-DRIFT ERROR") {
		t.Fatalf("stdout = %q, stderr = %q, want an error and no report", out, errOut)
	}
}

var _ skilldrift.RigLister = fakeRigs{}
