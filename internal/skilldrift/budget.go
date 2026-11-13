package skilldrift

import (
	"fmt"
	"strconv"
	"strings"
)

// The sources a byte budget can come from, named on the SIZE line: the
// -budget flag when it is given, the handbook budget file when it exists, and
// otherwise the flag's default (SKILL_BUDGET or the built-in 40960).
const (
	BudgetGiven   = "given"
	BudgetFile    = "file"
	BudgetDefault = "default"
)

// ParseBudget reads the handbook budget file's text: one whole number, with
// surrounding whitespace ignored. The error names the file, never the text.
func ParseBudget(text, path string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, fmt.Errorf("%s does not hold a whole number", path)
	}
	return n, nil
}
