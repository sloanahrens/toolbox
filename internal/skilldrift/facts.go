package skilldrift

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	seatCapClaim = regexp.MustCompile("`(?:max_total|max_overflow)` (\\d+)")
	rigCountWord = regexp.MustCompile(`(?i)\b(five|six|seven|eight|nine|ten) rigs\b`)
	updatedDate  = regexp.MustCompile(`Updated (\d{4}-\d{2}-\d{2})`)
)

var rigNumbers = map[string]int{
	"five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

// Facts checks the claims live state can contradict: the seat cap, the om
// backend model, the rig count and the Updated date. A source that cannot be
// read, or that holds nothing the check can compare, is reported as unchecked,
// never as agreement.
func Facts(text string, o Options, files FS, rigs RigLister, now time.Time) []string {
	out := []string{factsSeatCap(text, o, files), factsOMBackend(text, o, files), factsRigCount(text, o, rigs)}
	if line := factsUpdated(text, now); line != "" {
		out = append(out, line)
	}
	return out
}

// factsSeatCap reads the live cap from the first of polecat_pool.max_total,
// max_seats and max_overflow that is present, and compares it with the seat
// caps the skill claims.
func factsSeatCap(text string, o Options, files FS) string {
	path := filepath.Join(o.Town, "settings", "config.json")
	claims := seatCapClaims(text)
	raw, err := files.ReadFile(path)
	if err != nil {
		if len(claims) == 0 {
			return "SKILL-DRIFT FACTS seat cap ok (no claim)"
		}
		return fmt.Sprintf("SKILL-DRIFT FACTS seat cap unchecked: cannot read %s: %v", path, err)
	}
	var cfg struct {
		PolecatPool struct {
			MaxTotal    *int `json:"max_total"`
			MaxSeats    *int `json:"max_seats"`
			MaxOverflow *int `json:"max_overflow"`
		} `json:"polecat_pool"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		if len(claims) == 0 {
			return "SKILL-DRIFT FACTS seat cap ok (no claim)"
		}
		return fmt.Sprintf("SKILL-DRIFT FACTS seat cap unchecked: %s is not valid JSON: %v", path, err)
	}
	key, cap := "max_total", cfg.PolecatPool.MaxTotal
	if cap == nil {
		key, cap = "max_seats", cfg.PolecatPool.MaxSeats
	}
	if cap == nil {
		key, cap = "max_overflow", cfg.PolecatPool.MaxOverflow
	}
	if cap == nil {
		if len(claims) == 0 {
			return "SKILL-DRIFT FACTS seat cap ok (no claim)"
		}
		return "SKILL-DRIFT FACTS seat cap unchecked: settings/config.json states neither polecat_pool.max_seats nor polecat_pool.max_overflow"
	}

	if len(claims) == 0 || (len(claims) == 1 && claims[0] == strconv.Itoa(*cap)) {
		return fmt.Sprintf("SKILL-DRIFT FACTS seat cap ok (%d)", *cap)
	}
	return fmt.Sprintf("SKILL-DRIFT FACTS seat cap: settings say %s %d, the skill says %s", key, *cap, strings.Join(claims, ","))
}

// seatCapClaims lists, sorted as the shell report sorted them, every seat cap
// the skill claims in backticked `max_overflow` text.
func seatCapClaims(text string) []string {
	seen := map[string]bool{}
	var claims []string
	for _, m := range seatCapClaim.FindAllStringSubmatch(text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			claims = append(claims, m[1])
		}
	}
	slices.Sort(claims)
	return claims
}

func factsOMBackend(text string, o Options, files FS) string {
	raw, err := files.ReadFile(o.OMConfig)
	if err != nil {
		return fmt.Sprintf("SKILL-DRIFT FACTS om backend unchecked: cannot read %s: %v", o.OMConfig, err)
	}
	var cfg struct {
		Backend []string `json:"backend"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Sprintf("SKILL-DRIFT FACTS om backend unchecked: %s is not valid JSON: %v", o.OMConfig, err)
	}
	sonnet := strings.Contains(strings.Join(cfg.Backend, " "), "sonnet")
	says := strings.Contains(text, "om reviews run on Claude Sonnet")
	if sonnet == says {
		model := "default"
		if sonnet {
			model = "Sonnet"
		}
		return fmt.Sprintf("SKILL-DRIFT FACTS om backend ok (%s)", model)
	}
	if sonnet {
		return "SKILL-DRIFT FACTS om backend: config is Sonnet, the skill does not state the Sonnet exception"
	}
	return "SKILL-DRIFT FACTS om backend: config is not Sonnet, the skill states the Sonnet exception"
}

func factsRigCount(text string, o Options, rigs RigLister) string {
	raw, err := rigs.RigList(o.Town)
	if err != nil {
		return fmt.Sprintf("SKILL-DRIFT FACTS rig count unchecked (%v)", err)
	}
	names := parseRigList(raw)
	if len(names) == 0 {
		return "SKILL-DRIFT FACTS rig count unchecked: gt rig list named no rig"
	}
	intro := text
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "The town at") {
			intro = line
			break
		}
	}
	said, word := 0, ""
	if m := rigCountWord.FindStringSubmatch(intro); m != nil {
		word = m[1]
		said = rigNumbers[strings.ToLower(word)]
	}
	if said > 0 && said != len(names) {
		return fmt.Sprintf("SKILL-DRIFT FACTS rig count: gt lists %d (%s), the skill says %s",
			len(names), strings.Join(names, ","), word)
	}
	return fmt.Sprintf("SKILL-DRIFT FACTS rig count ok (%d)", len(names))
}

// parseRigList reads names out of `gt rig list`: a rig line is unindented and
// is followed by its "   Sessions:" line; the name is the line's last word.
func parseRigList(raw string) []string {
	lines := strings.Split(raw, "\n")
	var names []string
	for i := 0; i+1 < len(lines); i++ {
		if lines[i] == "" || strings.HasPrefix(lines[i], " ") {
			continue
		}
		if !strings.HasPrefix(lines[i+1], "   Sessions:") {
			continue
		}
		fields := strings.Fields(lines[i])
		if len(fields) == 0 {
			continue
		}
		names = append(names, fields[len(fields)-1])
	}
	return names
}

func factsUpdated(text string, now time.Time) string {
	m := updatedDate.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	d, err := time.Parse("2006-01-02", m[1])
	if err != nil {
		return fmt.Sprintf("SKILL-DRIFT FACTS 'Updated %s' is not a valid date; fix the claim", m[1])
	}
	today := dateOnly(now)
	if days := int(today.Sub(d).Hours() / 24); days > 2 {
		return fmt.Sprintf("SKILL-DRIFT FACTS 'Updated %s' is %d days old; bump it with any edit", m[1], days)
	}
	return ""
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
