// Command tb-skill-drift reports drift in the /gastown skill file: its size
// against a budget, the phrases and section it must keep, claims live state
// can contradict, and lines worth trimming. It is the Go port of the
// operator's skill-drift shell report and prints the prefixes SIZE, PROTECTED,
// FACTS and TRIM (the shell report wrote FACT for the facts lines). Findings
// do not fail the command by default: it exits 0
// whenever the report is printed, including when the baseline or a live fact
// cannot be read or written, because those lines say unchecked. With -strict
// it exits 1 when a report line names a problem (any line but the ok, written,
// accepted, seeded and TRIM lines), so a pre-push hook can refuse on the exit
// status; the report is printed first either way. It exits 2 for
// a usage error (a bad flag or environment value, no home directory) and when
// the skill file or the budget file cannot be read or is not a whole number;
// --help exits 0. The byte budget is -budget when it is given, else the
// handbook budget file when that file exists, else the default; the SIZE line
// names which one it used.
//
// Class: operator tool. Owner: overseer. Reads: the skill file, the handbook budget file (~/.claude/docs/handbook-budget unless -budget-file names another), the protected-phrases file, the town's settings/config.json, the om backend config and `gt rig list`. Writes: the protected-phrases file at <state-dir>/skill-drift-protected.txt when it is missing, and the protected-section hash baseline at <state-dir>/skill-protected.sha (default ~/gt/.runtime/gt-watch-state), creating the state directory when it is missing; --accept-baseline rewrites the baseline from the current file.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gt.local/toolbox/internal/skilldrift"
)

const (
	exitOK       = 0
	exitProblem  = 1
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
	budget := flags.Int("budget", opts.Budget, "byte budget (env SKILL_BUDGET); when given, the budget file is not read")
	budgetFile := flags.String("budget-file", opts.BudgetFile, "handbook budget file: one whole number, read when -budget is not given")
	staleDays := flags.Int("stale-days", opts.StaleDays, "days before a dated note is stale (env SKILL_STALE_DAYS)")
	stateDir := flags.String("state-dir", opts.StateDir, "directory holding the protected phrases and section baseline (env GT_WATCH_STATE)")
	phrasesFile := flags.String("phrases-file", opts.PhrasesFile, "file of protected phrases, one per line; seeded on first run (default <state-dir>/skill-drift-protected.txt)")
	acceptBaseline := flags.Bool("accept-baseline", false, "rewrite the 'Judgment calls you hold' section hash after a reviewed change")
	strict := flags.Bool("strict", false, "exit 1 when the report has a problem (any line but an ok, written, accepted, seeded or TRIM line)")
	town := flags.String("town", opts.Town, "town root the live facts are read from (env GT_TOWN)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitRefused
	}
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })

	opts.SkillFile = *file
	opts.Budget = *budget
	opts.BudgetSource = skilldrift.BudgetGiven
	if !set["budget"] {
		opts.BudgetSource = skilldrift.BudgetDefault
		n, found, err := budgetFromFile(files, *budgetFile)
		if err != nil {
			return fail(stderr, "%v", err)
		}
		if found {
			opts.Budget, opts.BudgetSource = n, skilldrift.BudgetFile
		}
	}
	opts.BudgetFile = *budgetFile
	opts.StaleDays = *staleDays
	opts.StateDir = *stateDir
	opts.AcceptBaseline = *acceptBaseline
	opts.PhrasesFile = *phrasesFile
	if !set["phrases-file"] {
		opts.PhrasesFile = filepath.Join(opts.StateDir, "skill-drift-protected.txt")
	}
	opts.Town = *town

	text, err := files.ReadFile(opts.SkillFile)
	if err != nil {
		return fail(stderr, "cannot read %s", opts.SkillFile)
	}

	deps := skilldrift.Deps{
		FS:      files,
		Rigs:    rigs,
		Store:   skilldrift.NewFileStore(files, filepath.Join(opts.StateDir, "skill-protected.sha")),
		Phrases: skilldrift.NewFilePhrases(files, opts.PhrasesFile),
		Now:     now,
	}
	lines := skilldrift.Report(string(text), opts, deps)
	fmt.Fprintln(stdout, strings.Join(lines, "\n"))
	if *strict && skilldrift.HasProblem(lines) {
		return exitProblem
	}
	return exitOK
}

// budgetFromFile reads the handbook budget file. A missing file is not an
// error: the caller keeps the default. Any other read failure, and text that
// is not a whole number, refuse, so the report never runs on a budget the
// operator did not set.
func budgetFromFile(files skilldrift.FS, path string) (int, bool, error) {
	text, err := files.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("cannot read %s", path)
	}
	n, err := skilldrift.ParseBudget(string(text), path)
	if err != nil {
		return 0, false, err
	}
	return n, true, nil
}

func fail(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "SKILL-DRIFT ERROR "+format+"\n", args...)
	return exitRefused
}

// osFS is the real filesystem the report reads and, for the baseline only,
// writes.
type osFS struct{}

func (osFS) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (osFS) WriteFile(path string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(path, data, perm)
}

func (osFS) MkdirAll(path string, perm fs.FileMode) error { return os.MkdirAll(path, perm) }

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
