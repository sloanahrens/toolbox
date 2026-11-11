package skilldrift

import (
	"errors"
	"strings"
	"testing"
)

func TestReportRunsEveryCheck(t *testing.T) {
	text := fullText + "Updated 2026-11-01\n" + "2026-11-01 " + strings.Repeat("x", 160) + "\n"
	files := fakeFS{files: baseFiles()}
	deps := Deps{
		FS:      files,
		Rigs:    fakeRigs{out: rigOutput("a", "b", "c", "d", "e")},
		Store:   NewFileStore(files, baselinePath),
		Phrases: NewFilePhrases(files, phrasesPath),
		Now:     trimNow(),
	}

	lines := Report(text, testOptions(), deps)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "SKILL-DRIFT SIZE ") {
		t.Fatalf("first line = %q, want a SIZE line", lines)
	}
	for _, want := range []string{
		"SKILL-DRIFT PROTECTED phrases file seeded at " + phrasesPath + " (4 phrases)",
		"SKILL-DRIFT PROTECTED baseline written from the current file for 'Judgment calls you hold'",
		"SKILL-DRIFT FACTS seat cap ok (6)",
		"SKILL-DRIFT FACTS om backend ok (default)",
		"SKILL-DRIFT FACTS rig count ok (5)",
		"SKILL-DRIFT TRIM dated 2026-11-01",
	} {
		if !containsPrefix(lines, want) {
			t.Fatalf("report = %q, want a line starting %q", lines, want)
		}
	}
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "SKILL-DRIFT TRIM biggest sections: ") {
		t.Fatalf("last line = %q, want the biggest-sections line", last)
	}

	again := Report(text, testOptions(), deps)
	if !contains(again, "SKILL-DRIFT PROTECTED ok (4 phrases, section hash unchanged)") {
		t.Fatalf("second report = %q, want the unchanged-baseline line", again)
	}
}

func TestReportKeepsCheckingWhenBaselineFails(t *testing.T) {
	files := fakeFS{files: baseFiles()}
	deps := Deps{
		FS:      files,
		Rigs:    fakeRigs{out: rigOutput("a", "b", "c", "d", "e")},
		Store:   &fakeStore{readErr: errors.New("boom")},
		Phrases: NewFilePhrases(files, phrasesPath),
		Now:     trimNow(),
	}
	lines := Report(fullText, testOptions(), deps)
	if !contains(lines, "SKILL-DRIFT PROTECTED unchecked: cannot read the baseline "+baselinePath+": boom") {
		t.Fatalf("report = %q, want the baseline marked unchecked", lines)
	}
	if !containsPrefix(lines, "SKILL-DRIFT FACTS seat cap ok (6)") {
		t.Fatalf("report = %q, want the live facts still checked", lines)
	}
}
