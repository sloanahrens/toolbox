package skilldrift

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportRunsEveryCheck(t *testing.T) {
	text := fullText + "Updated 2026-11-01\n" + "2026-11-01 " + strings.Repeat("x", 160) + "\n"
	deps := Deps{
		FS:    fakeFS{files: baseFiles()},
		Rigs:  fakeRigs{out: rigOutput("a", "b", "c", "d", "e")},
		Store: NewFileStore(filepath.Join(t.TempDir(), "skill-protected.sha")),
		Now:   trimNow(),
	}

	lines, err := Report(text, testOptions(), deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "SKILL-DRIFT SIZE ") {
		t.Fatalf("first line = %q, want a SIZE line", lines)
	}
	for _, want := range []string{
		"SKILL-DRIFT PROTECTED baseline written for 'Judgment calls you hold'",
		"SKILL-DRIFT FACT seat cap ok (6)",
		"SKILL-DRIFT FACT om backend ok (default)",
		"SKILL-DRIFT FACT rig count ok (5)",
		"SKILL-DRIFT TRIM dated 2026-11-01",
	} {
		if !containsPrefix(lines, want) {
			t.Fatalf("report = %q, want a line starting %q", lines, want)
		}
	}
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "SKILL-DRIFT TRIM biggest sections: ") {
		t.Fatalf("last line = %q, want the biggest-sections line", last)
	}

	again, err := Report(text, testOptions(), deps)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(again, "SKILL-DRIFT PROTECTED ok (6 phrases, section hash unchanged)") {
		t.Fatalf("second report = %q, want the unchanged-baseline line", again)
	}
}

func TestReportPropagatesBaselineError(t *testing.T) {
	deps := Deps{
		FS:    fakeFS{files: baseFiles()},
		Rigs:  fakeRigs{},
		Store: &fakeStore{readErr: errors.New("boom")},
		Now:   trimNow(),
	}
	if _, err := Report(fullText, testOptions(), deps); err == nil {
		t.Fatal("Report swallowed a baseline read error")
	}
}
