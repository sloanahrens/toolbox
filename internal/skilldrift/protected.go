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

// seedPhrases is the phrase list a first run writes to the phrases file. The
// operator edits the file from then on; no phrase in the seed names a person,
// because the town's policy calls the operator "the operator".
var seedPhrases = []string{
	"SIGQUIT",
	"UNPARKED",
	"PARKED by the operator",
	"the operator's explicit approval",
}

var protectedSection = regexp.MustCompile(`(?ms)^## Judgment calls you hold\n(.*?)(^## |\z)`)

// Protected checks the phrases every revision must keep, read from the
// operator-editable phrases file (seeded on first run from seedPhrases), and
// the "Judgment calls you hold" section against the baseline in store. A first
// run writes the baseline from the current file; a changed section is reported
// unless acceptBaseline rewrites it. A phrases file or baseline that cannot be
// read or written is reported as unchecked, never as agreement.
func Protected(text string, phrases Phrases, store Store, acceptBaseline bool) []string {
	var out []string

	list, checked := loadPhrases(phrases, &out)
	missing := 0
	for _, phrase := range list {
		if strings.Contains(text, phrase) {
			continue
		}
		missing++
		out = append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED MISSING: %s is gone from the skill; restore it unless the operator approved removing it",
			pyRepr(phrase)))
	}

	h := sectionHash(text)
	old, exists, err := store.Read()
	sectionOK := false
	switch {
	case err != nil:
		out = append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED unchecked: cannot read the baseline %s: %v", store.Path(), err))
	case !exists:
		if err := store.Write(h); err != nil {
			out = append(out, fmt.Sprintf(
				"SKILL-DRIFT PROTECTED unchecked: cannot write the baseline %s: %v", store.Path(), err))
		} else {
			out = append(out, "SKILL-DRIFT PROTECTED baseline written from the current file for 'Judgment calls you hold'")
		}
	case old != h && acceptBaseline:
		if err := store.Write(h); err != nil {
			out = append(out, fmt.Sprintf(
				"SKILL-DRIFT PROTECTED unchecked: cannot write the baseline %s: %v", store.Path(), err))
		} else {
			out = append(out, "SKILL-DRIFT PROTECTED baseline accepted from the current file for 'Judgment calls you hold'")
		}
	case old != h:
		out = append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED CHANGED: the 'Judgment calls you hold' section differs from the baseline; it changes only with the operator's approval (after approval: run --accept-baseline, or delete %s to re-baseline)",
			store.Path()))
	case old == h:
		sectionOK = true
	}

	if checked && missing == 0 && sectionOK {
		out = append(out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED ok (%s, section hash unchanged)", phraseCount(len(list))))
	}
	return out
}

// phraseCount writes a list length as a report phrase: "1 phrase", "4 phrases".
func phraseCount(n int) string {
	if n == 1 {
		return "1 phrase"
	}
	return fmt.Sprintf("%d phrases", n)
}

// loadPhrases reads the phrases file, seeding it on first run. It appends an
// unchecked line and reports checked=false whenever the list cannot be
// trusted: a file that cannot be read or written, or one that holds no
// phrase, must never let the check pass as agreement.
func loadPhrases(phrases Phrases, out *[]string) ([]string, bool) {
	list, exists, err := phrases.Read()
	switch {
	case err != nil:
		*out = append(*out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED unchecked: cannot read the phrases file %s: %v", phrases.Path(), err))
		return nil, false
	case !exists:
		if err := phrases.Write(seedPhrases); err != nil {
			*out = append(*out, fmt.Sprintf(
				"SKILL-DRIFT PROTECTED unchecked: cannot write the phrases file %s: %v", phrases.Path(), err))
			return seedPhrases, false
		}
		*out = append(*out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED phrases file seeded at %s (%s)", phrases.Path(), phraseCount(len(seedPhrases))))
		return seedPhrases, true
	case len(list) == 0:
		*out = append(*out, fmt.Sprintf(
			"SKILL-DRIFT PROTECTED unchecked: the phrases file %s holds no phrase; put one phrase per line or delete it to re-seed", phrases.Path()))
		return nil, false
	}
	return list, true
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

// Write stores hash, creating the state directory when it is missing.
func (s *FileStore) Write(hash string) error {
	if err := s.files.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	return s.files.WriteFile(s.path, []byte(hash+"\n"), 0o644)
}

// FilePhrases is the protected-phrases file in the state directory, read and
// written through the injected filesystem.
type FilePhrases struct {
	files FS
	path  string
}

// NewFilePhrases returns the protected-phrases file at path on files.
func NewFilePhrases(files FS, path string) *FilePhrases {
	return &FilePhrases{files: files, path: path}
}

// Path is the phrases file's location, for the report and error text.
func (p *FilePhrases) Path() string { return p.path }

// Read returns the phrases in the file, ignoring blank lines. A missing file
// is not an error, it tells the caller to seed one.
func (p *FilePhrases) Read() ([]string, bool, error) {
	raw, err := p.files.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return parsePhrases(string(raw)), true, nil
}

// Write stores the phrases one per line, creating the state directory when it
// is missing.
func (p *FilePhrases) Write(phrases []string) error {
	if err := p.files.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return err
	}
	return p.files.WriteFile(p.path, []byte(strings.Join(phrases, "\n")+"\n"), 0o644)
}

// parsePhrases reads one phrase per line, trimming surrounding space and
// dropping blank lines.
func parsePhrases(text string) []string {
	var phrases []string
	for _, line := range strings.Split(text, "\n") {
		if phrase := strings.TrimSpace(line); phrase != "" {
			phrases = append(phrases, phrase)
		}
	}
	return phrases
}
