package skilldrift

import (
	"fmt"
	"strings"
)

// Size reports the skill file's byte count against the budget and names the
// budget's source. Findings are reported, never eaten: an over-budget file
// still exits 0 at the command.
func Size(text string, budget int, source string) string {
	size := len(text)
	lines := strings.Split(text, "\n")
	status, edge := "ok", "headroom "
	if size > budget {
		status, edge = "OVER", "over by "
	}
	return fmt.Sprintf("SKILL-DRIFT SIZE %s: %d bytes (%d lines, ~%d tokens), budget %d (source: %s), %s%d",
		status, size, len(lines), size/4, budget, source, edge, abs(budget-size))
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
