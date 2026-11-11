package skilldrift

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

// requiredPhrases must stay in the skill file unless Sloan approves removing
// one. The shell report also listed "never `rm` inside `.dolt/`", which lives
// in the town CLAUDE.md, not in the skill file, so it is not required here.
var requiredPhrases = []string{
	"Judgment calls you hold",
	"SIGQUIT",
	"UNPARKED",
	"PARKED by Sloan",
	"never print",
	"Sloan's explicit approval",
}

var protectedSection = regexp.MustCompile(`(?ms)^## Judgment calls you hold\n(.*?)(^## |\z)`)

// Protected checks the phrases every revision must keep and the
// "Judgment calls you hold" section against the baseline in store. A first
// run writes the baseline from the current file; a changed section is
// reported, not rewritten. A baseline that cannot be read or written is
// reported as unchecked, never as agreement.
func Protected(text string, store Store) []string {
	var out []string
	missing := 0
	for _, phrase := range requiredPhrases {
		if strings.Contains(text, phrase) {
			continue
		}
		missing++
		out = append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED MISSING: %s is gone from the skill; restore it unless Sloan approved removing it",
			pyRepr(phrase)))
	}

	h := sectionHash(text)
	old, exists, err := store.Read()
	switch {
	case err != nil:
		return append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED unchecked: cannot read the baseline %s: %v", store.Path(), err))
	case !exists:
		if err := store.Write(h); err != nil {
			return append(out, fmt.Sprintf(
				"SKILL-DRIFT PROTECTED unchecked: cannot write the baseline %s: %v", store.Path(), err))
		}
		return append(out, "SKILL-DRIFT PROTECTED baseline written from the current file for 'Judgment calls you hold'")
	case old != h:
		out = append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED CHANGED: the 'Judgment calls you hold' section differs from the baseline; it changes only with Sloan's approval (after approval: delete %s to re-baseline)",
			store.Path()))
	}
	if missing == 0 && old == h {
		out = append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED ok (%d phrases, section hash unchanged)", len(requiredPhrases)))
	}
	return out
}

// sectionHash hashes the body of the "Judgment calls you hold" section; a
// missing section hashes as empty text, so its disappearance changes the hash.
func sectionHash(text string) string {
	body := ""
	if m := protectedSection.FindStringSubmatch(text); m != nil {
		body = m[1]
	}
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// pyRepr quotes a phrase the way Python's %r does, so the report reads as the
// shell report did: double quotes only for a phrase carrying an apostrophe.
func pyRepr(s string) string {
	if !strings.Contains(s, "'") {
		return "'" + s + "'"
	}
	if !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `\'`) + "'"
}

// FileStore is the baseline file in the state directory, read and written
// through the injected filesystem.
type FileStore struct {
	files FS
	path  string
}

// NewFileStore returns the baseline store at path on files.
func NewFileStore(files FS, path string) *FileStore { return &FileStore{files: files, path: path} }

// Path is the baseline file's location, for the report and error text.
func (s *FileStore) Path() string { return s.path }

// Read returns the stored hash; a missing baseline is not an error, it tells
// the caller to write one.
func (s *FileStore) Read() (string, bool, error) {
	raw, err := s.files.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(raw)), true, nil
}

// Write stores hash, creating the state directory when it is missing. It is
// the only write the tool makes against any file.
func (s *FileStore) Write(hash string) error {
	if err := s.files.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	return s.files.WriteFile(s.path, []byte(hash+"\n"), 0o644)
}
