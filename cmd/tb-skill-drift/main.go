// Command tb-skill-drift reports drift in the /gastown skill file: its size
// against a budget, the phrases and section it must keep, claims live state
// can contradict, and lines worth trimming. It is the Go port of the
// operator's skill-drift shell report and keeps that report's four prefixes
// (SIZE, PROTECTED, FACTS, TRIM). Findings do not fail the command: it exits 0
// whenever the report is printed, and non-zero when the skill file cannot be
// read, the state directory cannot be made, or the baseline cannot be read or
// written.
//
// Class: operator tool. Owner: overseer. Reads: the skill file, the town's settings/config.json, the om backend config and `gt rig list`. Writes: the protected-section hash baseline in the state directory.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gt.local/toolbox/internal/skilldrift"
)

const (
	exitOK       = 0
	exitRefused  = 2
	rigListLimit = 30 * time.Second
)

func main() {
	code := run(os.Args[1:], os.Getenv, os.UserHomeDir, osFS{}, execRigs{}, time.Now(), os.Stdout, os.Stderr)
	os.Exit(code)
}

// run is the command's body with the world injected, so the refusal branches
// are testable without a subprocess or the live town.
func run(args []string, getenv func(string) string, home func() (string, error),
	files skilldrift.FS, rigs skilldrift.RigLister, now time.Time, stdout, stderr io.Writer) int {

	homeDir, err := home()
	if err != nil {
		return fail(stderr, "cannot resolve the home directory: %v", err)
	}
	opts, err := skilldrift.Defaults(getenv, homeDir)
	if err != nil {
		return fail(stderr, "%v", err)
	}

	flags := flag.NewFlagSet("tb-skill-drift", flag.ContinueOnError)
	flags.SetOutput(stderr)
	file := flags.String("file", opts.SkillFile, "skill file to report on (env SKILL_FILE)")
	budget := flags.Int("budget", opts.Budget, "byte budget (env SKILL_BUDGET)")
	staleDays := flags.Int("stale-days", opts.StaleDays, "days before a dated note is stale (env SKILL_STALE_DAYS)")
	stateDir := flags.String("state-dir", opts.StateDir, "directory holding the protected-section baseline (env GT_WATCH_STATE)")
	town := flags.String("town", opts.Town, "town root the live facts are read from (env GT_TOWN)")
	if err := flags.Parse(args); err != nil {
		return exitRefused
	}

	opts.SkillFile = *file
	opts.Budget = *budget
	opts.StaleDays = *staleDays
	opts.StateDir = *stateDir
	opts.Town = *town

	text, err := files.ReadFile(opts.SkillFile)
	if err != nil {
		return fail(stderr, "cannot read %s", opts.SkillFile)
	}
	if err := os.MkdirAll(opts.StateDir, 0o755); err != nil {
		return fail(stderr, "cannot create state directory %s: %v", opts.StateDir, err)
	}

	deps := skilldrift.Deps{
		FS:    files,
		Rigs:  rigs,
		Store: skilldrift.NewFileStore(filepath.Join(opts.StateDir, "skill-protected.sha")),
		Now:   now,
	}
	lines, err := skilldrift.Report(string(text), opts, deps)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	fmt.Fprintln(stdout, strings.Join(lines, "\n"))
	return exitOK
}

func fail(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "SKILL-DRIFT ERROR "+format+"\n", args...)
	return exitRefused
}

// osFS reads the files the report judges.
type osFS struct{}

func (osFS) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// execRigs runs `gt rig list` in the town; it is the only process the tool
// starts, and its output is parsed, never echoed into an error.
type execRigs struct{}

func (execRigs) RigList(town string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), rigListLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gt", "rig", "list")
	cmd.Dir = town
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("gt rig list: %w", err)
	}
	return string(out), nil
}
