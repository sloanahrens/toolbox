package skilldrift

import (
	"regexp"
	"strings"
)

// cleanPrefixes are the report lines that pass or only inform: a size within
// budget, a protected check that agrees, a baseline or phrases file this run
// wrote or accepted, and the trim suggestions.
var cleanPrefixes = []string{
	"SKILL-DRIFT SIZE ok: ",
	"SKILL-DRIFT PROTECTED ok (",
	"SKILL-DRIFT PROTECTED baseline written from the current file ",
	"SKILL-DRIFT PROTECTED baseline accepted from the current file ",
	"SKILL-DRIFT PROTECTED phrases file seeded at ",
	"SKILL-DRIFT TRIM ",
}

// cleanFacts matches the FACTS lines where live state agrees with the skill.
var cleanFacts = regexp.MustCompile(`^SKILL-DRIFT FACTS (seat cap|om backend|rig count) ok \(`)

// HasProblem reports whether any report line names a problem that -strict
// refuses on. Only the clean lines pass; every other line is a problem, so a
// line this table does not know refuses rather than passing, and an unchecked
// line (a baseline, phrases file, or live fact that could not be read) refuses
// with the rest.
func HasProblem(lines []string) bool {
	for _, line := range lines {
		if !isClean(line) {
			return true
		}
	}
	return false
}

func isClean(line string) bool {
	if cleanFacts.MatchString(line) {
		return true
	}
	for _, prefix := range cleanPrefixes {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
