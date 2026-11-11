package skilldrift

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var lineDate = regexp.MustCompile(`\b(2026-)?(\d{2})-(\d{2})\b`)

// Trim reports where the bytes are: dated notes older than the stale window
// (and longer than a tweet), the largest single lines, and the largest
// sections. It trims nothing; the overseer decides.
func Trim(text string, now time.Time, staleDays int) []string {
	lines := strings.Split(text, "\n")
	today := dateOnly(now)

	type datedLine struct {
		size, number int
		date         time.Time
		assumed      bool
		prefix       string
	}
	var old []datedLine
	for i, line := range lines {
		dates := lineDates(line, today)
		if len(dates) == 0 {
			continue
		}
		newest := dates[0]
		for _, d := range dates[1:] {
			if d.date.After(newest.date) {
				newest = d
			}
		}
		if days := int(today.Sub(newest.date).Hours() / 24); days > staleDays && runeLen(line) > 160 {
			old = append(old, datedLine{runeLen(line), i + 1, newest.date, newest.assumed, truncate(line, 70)})
		}
	}
	sort.Slice(old, func(a, b int) bool {
		x, y := old[a], old[b]
		if x.size != y.size {
			return x.size > y.size
		}
		if x.number != y.number {
			return x.number > y.number
		}
		if !x.date.Equal(y.date) {
			return x.date.After(y.date)
		}
		return x.prefix > y.prefix
	})
	if len(old) > 10 {
		old = old[:10]
	}

	var out []string
	for _, d := range old {
		year := ""
		if d.assumed {
			year = fmt.Sprintf(", year %d assumed", d.date.Year())
		}
		out = append(out, fmt.Sprintf("SKILL-DRIFT TRIM dated %s (%dd old%s), line %d, %d bytes: %s",
			d.date.Format("2006-01-02"), int(today.Sub(d.date).Hours()/24), year, d.number, d.size, d.prefix))
	}

	type bigLine struct {
		size, number int
		prefix       string
	}
	big := make([]bigLine, len(lines))
	for i, line := range lines {
		big[i] = bigLine{runeLen(line), i + 1, truncate(line, 70)}
	}
	sort.Slice(big, func(a, b int) bool {
		if big[a].size != big[b].size {
			return big[a].size > big[b].size
		}
		return big[a].number > big[b].number
	})
	if len(big) > 5 {
		big = big[:5]
	}
	for _, b := range big {
		out = append(out, fmt.Sprintf("SKILL-DRIFT TRIM largest line %d, %d bytes: %s", b.number, b.size, b.prefix))
	}

	out = append(out, "SKILL-DRIFT TRIM biggest sections: "+strings.Join(topSections(lines, 3), "; "))
	return out
}

// dated is a calendar date a line carries. assumed marks a date written
// without its year, which is read as today's year.
type dated struct {
	date    time.Time
	assumed bool
}

// lineDates returns the calendar dates a line carries, keeping only dates in
// January 1 of today's year through today; an impossible date such as 2026-13-45
// is not a date and is dropped, as the shell report dropped it.
func lineDates(line string, today time.Time) []dated {
	var dates []dated
	jan1 := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	for _, m := range lineDate.FindAllStringSubmatch(line, -1) {
		month, err1 := strconv.Atoi(m[2])
		day, err2 := strconv.Atoi(m[3])
		if err1 != nil || err2 != nil {
			continue
		}
		d := time.Date(today.Year(), time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if int(d.Month()) != month || d.Day() != day {
			continue
		}
		if !d.Before(jan1) && !d.After(today) {
			dates = append(dates, dated{date: d, assumed: m[1] == ""})
		}
	}
	return dates
}

// topSections returns the heading lines whose sections hold the most bytes,
// largest first, keeping the file's order for equal sizes.
func topSections(lines []string, n int) []string {
	var order []string
	size := map[string]int{}
	current := ""
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			current = line
			if _, seen := size[current]; !seen {
				order = append(order, current)
				size[current] = 0
			}
		}
		if current != "" {
			size[current] += runeLen(line) + 1
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return size[order[a]] > size[order[b]] })
	if len(order) > n {
		order = order[:n]
	}
	parts := make([]string, len(order))
	for i, heading := range order {
		parts[i] = fmt.Sprintf("%s %d", strings.TrimPrefix(heading, "## "), size[heading])
	}
	return parts
}
