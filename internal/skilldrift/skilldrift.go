// Package skilldrift reports drift in the /gastown skill file: its size
// against a budget, the phrases and section it must keep, claims that live
// state can contradict, and lines worth trimming. It is the Go port of the
// operator's skill-drift shell report; its lines carry the prefixes SIZE,
// PROTECTED, FACTS and TRIM (the shell report wrote FACT for the facts lines).
// Every check is a pure function over the skill text; the clock, the
// filesystem and the rig lister are injected.
package skilldrift

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"time"
	"unicode/utf8"
)

// Options are the report's inputs; every field but OMConfig and BudgetSource
// is a command flag.
type Options struct {
	// SkillFile is the skill file to report on.
	SkillFile string
	// Budget is the byte budget SIZE compares against.
	Budget int
	// BudgetSource names where Budget came from: BudgetGiven, BudgetFile or
	// BudgetDefault.
	BudgetSource string
	// BudgetFile is the handbook budget file read when -budget is not given.
	BudgetFile string
	// StaleDays is the age in days after which a dated note is trimming bait.
	StaleDays int
	// StateDir holds the protected-phrases file and the section hash baseline.
	StateDir string
	// PhrasesFile is the file the protected phrases are read from, one phrase
	// per line; it is seeded on first run.
	PhrasesFile string
	// AcceptBaseline rewrites the protected-section hash from the current file
	// after a reviewed change.
	AcceptBaseline bool
	// Town is the town root live facts are read from.
	Town string
	// OMConfig is the om configuration file the backend fact reads.
	OMConfig string
}

// FS is the filesystem the report touches: the live facts and the skill file
// are read through it, and the phrases file, the baseline and their state
// directory are written through it, so a test can see every read and write.
type FS interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte, perm fs.FileMode) error
	MkdirAll(path string, perm fs.FileMode) error
}

// RigLister returns the raw output of `gt rig list` for a town.
type RigLister interface {
	RigList(town string) (string, error)
}

// Store keeps the protected-section hash baseline. Read reports whether a
// baseline exists so a first run can write one.
type Store interface {
	Read() (hash string, exists bool, err error)
	Write(hash string) error
	Path() string
}

// Phrases reads the protected phrases, one per line. Read reports whether the
// file exists so a first run can seed it.
type Phrases interface {
	Read() (phrases []string, exists bool, err error)
	Write(phrases []string) error
	Path() string
}

// Deps are the world the report reads; Now is the injected clock.
type Deps struct {
	FS      FS
	Rigs    RigLister
	Store   Store
	Phrases Phrases
	Now     time.Time
}

// Defaults resolves the flag defaults from the environment the shell script
// read. An empty variable falls back to the default, as ${VAR:-default} does.
func Defaults(env func(string) string, home string) (Options, error) {
	o := Options{
		SkillFile:    filepath.Join(home, ".claude", "commands", "gastown.md"),
		Budget:       40960,
		BudgetSource: BudgetDefault,
		BudgetFile:   filepath.Join(home, ".claude", "docs", "handbook-budget"),
		StaleDays:    7,
		StateDir:     filepath.Join(home, "gt", ".runtime", "gt-watch-state"),
		Town:         filepath.Join(home, "gt"),
		OMConfig:     filepath.Join(home, ".config", "om", "config.json"),
	}
	o.SkillFile = pick(env, "SKILL_FILE", o.SkillFile)
	o.StateDir = pick(env, "GT_WATCH_STATE", o.StateDir)
	o.PhrasesFile = filepath.Join(o.StateDir, "skill-drift-protected.txt")
	o.Town = pick(env, "GT_TOWN", o.Town)
	var err error
	if o.Budget, err = pickInt(env, "SKILL_BUDGET", o.Budget); err != nil {
		return Options{}, err
	}
	if o.StaleDays, err = pickInt(env, "SKILL_STALE_DAYS", o.StaleDays); err != nil {
		return Options{}, err
	}
	return o, nil
}

func pick(env func(string) string, key, fallback string) string {
	if v := env(key); v != "" {
		return v
	}
	return fallback
}

func pickInt(env func(string) string, key string, fallback int) (int, error) {
	v := env(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s=%s is not a whole number", key, strconv.Quote(v))
	}
	return n, nil
}

// runeLen is Python's len() for a string: characters, not bytes.
func runeLen(s string) int { return utf8.RuneCountInString(s) }

// truncate keeps the first n characters of s, as Python's s[:n] does.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
