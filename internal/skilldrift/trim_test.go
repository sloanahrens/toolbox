package skilldrift

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func trimNow() time.Time { return time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC) }

func TestTrimDatedNotes(t *testing.T) {
	oldLine := "2026-11-01 " + strings.Repeat("x", 160)
	newerLine := "2026-11-09 " + strings.Repeat("y", 160)
	shortOldLine := "2026-11-01 a short note"
	futureLine := "2026-12-01 " + strings.Repeat("z", 160)
	impossibleLine := "2026-13-45 " + strings.Repeat("w", 160)
	text := strings.Join([]string{"## Log", oldLine, newerLine, shortOldLine, futureLine, impossibleLine}, "\n")

	lines := Trim(text, trimNow(), 7)
	want := fmt.Sprintf("SKILL-DRIFT TRIM dated 2026-11-01 (10d old), line 2, 171 bytes: %s", truncate(oldLine, 70))
	if !contains(lines, want) {
		t.Fatalf("report = %q, want it to contain %q", lines, want)
	}
	var dated []string
	for _, line := range lines {
		if strings.HasPrefix(line, "SKILL-DRIFT TRIM dated ") {
			dated = append(dated, line)
		}
	}
	if len(dated) != 1 {
		t.Fatalf("dated lines = %q, want exactly the one old long note", dated)
	}
}

func TestTrimYearlessDateNamesTheAssumedYear(t *testing.T) {
	line := "11-01 " + strings.Repeat("x", 160)
	want := fmt.Sprintf("SKILL-DRIFT TRIM dated 2026-11-01 (10d old, year 2026 assumed), line 1, %d bytes: %s",
		runeLen(line), truncate(line, 70))
	if lines := Trim(line, trimNow(), 7); !contains(lines, want) {
		t.Fatalf("report = %q, want it to contain %q", lines, want)
	}
}

func TestTrimDatedNoteAtTheLengthBoundary(t *testing.T) {
	line := "2026-11-01 " + strings.Repeat("x", 149) // exactly 160 characters
	if got := runeLen(line); got != 160 {
		t.Fatalf("fixture is %d characters, want 160", got)
	}
	lines := Trim(line, trimNow(), 7)
	if containsPrefix(lines, "SKILL-DRIFT TRIM dated ") {
		t.Fatalf("report = %q, want no dated line for a 160-character note", lines)
	}
}

func TestTrimLargestLines(t *testing.T) {
	text := strings.Join([]string{"aaa", "bbbb", "c", "dd", "eeeee", "f", "gg"}, "\n")
	lines := Trim(text, trimNow(), 7)
	want := []string{
		"SKILL-DRIFT TRIM largest line 5, 5 bytes: eeeee",
		"SKILL-DRIFT TRIM largest line 2, 4 bytes: bbbb",
		"SKILL-DRIFT TRIM largest line 1, 3 bytes: aaa",
		"SKILL-DRIFT TRIM largest line 7, 2 bytes: gg",
		"SKILL-DRIFT TRIM largest line 4, 2 bytes: dd",
	}
	if len(lines) < len(want) {
		t.Fatalf("report = %q, want at least %d lines", lines, len(want))
	}
	for i, w := range want {
		if lines[i] != w {
			t.Fatalf("line %d = %q, want %q", i, lines[i], w)
		}
	}
}

func TestTrimLargestLineIsTruncated(t *testing.T) {
	line := strings.Repeat("z", 80)
	lines := Trim(line, trimNow(), 7)
	want := "SKILL-DRIFT TRIM largest line 1, 80 bytes: " + strings.Repeat("z", 70)
	if !contains(lines, want) {
		t.Fatalf("report = %q, want it to contain %q", lines, want)
	}
}

func TestTrimDuplicateHeadingKeepsCounting(t *testing.T) {
	text := strings.Join([]string{
		"## A", "aaaa",
		"## B", "bb",
		"## A", "aaaa",
	}, "\n")
	lines := Trim(text, trimNow(), 7)
	want := "SKILL-DRIFT TRIM biggest sections: A 20; B 8"
	if got := lines[len(lines)-1]; got != want {
		t.Fatalf("sections line = %q, want %q (a repeated heading must not reset its count)", got, want)
	}
}

func TestTrimBiggestSections(t *testing.T) {
	text := strings.Join([]string{
		"intro",
		"## A", "aaaa",
		"## B", "bb",
		"## C", strings.Repeat("c", 50),
		"## D", "d",
	}, "\n")
	lines := Trim(text, trimNow(), 7)
	want := "SKILL-DRIFT TRIM biggest sections: C 56; A 10; B 8"
	if got := lines[len(lines)-1]; got != want {
		t.Fatalf("sections line = %q, want %q", got, want)
	}
}
