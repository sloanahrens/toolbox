// Command hygienescan fails the lint gate when a tracked file holds a blocked
// word. It lists the repository's tracked files with git ls-files -z at the
// repository top and scans them with internal/hygiene. It prints each finding
// as path and line, never the word: a path whose name holds the word is printed
// by its position in the list, and so is every line finding in that path.
// Exit 0 when no tracked file holds a blocked word, 1 when one does, and 2 when
// the list or a file cannot be read or the blocklist does not load; a refusal
// names the step that failed and never a file's text or git's output.
//
// Class: operator tool. Owner: overseer. Reads: the repository's tracked files (git ls-files). Writes: nothing.
package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"

	"gt.local/toolbox/internal/hygiene"
)

const (
	exitClean    = 0
	exitFindings = 1
	exitRefused  = 2
)

// Lister returns the repository top and its tracked paths, relative to the top.
type Lister interface {
	Tracked() (top string, paths []string, err error)
}

// Scanner reports the findings in paths read from fsys. hygiene.Scan is the
// production one.
type Scanner func(fsys fs.FS, paths []string) ([]hygiene.Finding, error)

func main() {
	os.Exit(run(gitLister{}, hygiene.Scan, os.DirFS, os.Stdout, os.Stderr))
}

// run is the command's body with the repository, the scanner and the filesystem
// injected, so its refusal branches are testable without a process.
func run(lister Lister, scan Scanner, open func(top string) fs.FS, stdout, stderr io.Writer) int {
	top, paths, err := lister.Tracked()
	if err != nil {
		return fail(stderr, "cannot list the tracked files: %v", err)
	}
	findings, err := scan(open(top), paths)
	if err != nil {
		return fail(stderr, "cannot scan the tracked files: %v", err)
	}
	if len(findings) == 0 {
		fmt.Fprintf(stdout, "hygiene: ok (%d tracked files)\n", len(paths))
		return exitClean
	}
	named := map[string]bool{}
	for _, f := range findings {
		if f.Line == 0 {
			named[f.Path] = true
		}
	}
	for _, f := range findings {
		fmt.Fprintln(stdout, describe(f, paths, named))
	}
	return exitFindings
}

// describe names one finding. A path whose name holds the word is printed by its
// position in paths, so the word never reaches the output.
func describe(f hygiene.Finding, paths []string, named map[string]bool) string {
	where := f.Path
	if named[f.Path] {
		where = fmt.Sprintf("path #%d", slices.Index(paths, f.Path)+1)
	}
	if f.Line == 0 {
		return fmt.Sprintf("hygiene: %s holds a blocked word in its name", where)
	}
	return fmt.Sprintf("hygiene: %s:%d holds a blocked word", where, f.Line)
}

func fail(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "hygiene: "+format+"\n", args...)
	return exitRefused
}

// gitLister lists the tracked files of the repository the command runs in.
type gitLister struct{}

func (gitLister) Tracked() (string, []string, error) {
	top, err := gitOutput("", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil, err
	}
	top = strings.TrimSuffix(top, "\n")
	out, err := gitOutput(top, "ls-files", "-z")
	if err != nil {
		return "", nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return top, paths, nil
}

// gitOutput runs git in dir. Git's own error text is left out of the error: a
// failed command's output may name a path that holds the word.
func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(out), nil
}
