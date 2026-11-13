package skilldrift

import "testing"

func TestStrictHasProblem(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  bool
	}{
		{name: "no lines", lines: nil, want: false},
		{name: "size ok", lines: []string{"SKILL-DRIFT SIZE ok: 4 bytes (1 lines, ~1 tokens), budget 5 (source: default), headroom 1"}, want: false},
		{name: "size over", lines: []string{"SKILL-DRIFT SIZE OVER: 9 bytes (1 lines, ~2 tokens), budget 5 (source: default), over by 4"}, want: true},
		{name: "protected ok", lines: []string{"SKILL-DRIFT PROTECTED ok (4 phrases, section hash unchanged)"}, want: false},
		{name: "protected missing", lines: []string{"SKILL-DRIFT PROTECTED MISSING: 'SIGQUIT' is gone from the skill; restore it unless the operator approved removing it"}, want: true},
		{name: "protected changed", lines: []string{"SKILL-DRIFT PROTECTED CHANGED: the 'Judgment calls you hold' section differs from the baseline"}, want: true},
		{name: "protected unchecked baseline", lines: []string{"SKILL-DRIFT PROTECTED unchecked: cannot read the baseline /state/skill-protected.sha: permission denied"}, want: true},
		{name: "protected unchecked phrases", lines: []string{"SKILL-DRIFT PROTECTED unchecked: the phrases file /state/skill-drift-protected.txt holds no phrase; put one phrase per line or delete it to re-seed"}, want: true},
		{name: "baseline written passes", lines: []string{"SKILL-DRIFT PROTECTED baseline written from the current file for 'Judgment calls you hold'"}, want: false},
		{name: "baseline accepted passes", lines: []string{"SKILL-DRIFT PROTECTED baseline accepted from the current file for 'Judgment calls you hold'"}, want: false},
		{name: "phrases seeded passes", lines: []string{"SKILL-DRIFT PROTECTED phrases file seeded at /state/skill-drift-protected.txt (4 phrases)"}, want: false},
		{name: "facts seat cap ok", lines: []string{"SKILL-DRIFT FACTS seat cap ok (6)"}, want: false},
		{name: "facts om backend ok", lines: []string{"SKILL-DRIFT FACTS om backend ok (default)"}, want: false},
		{name: "facts rig count ok", lines: []string{"SKILL-DRIFT FACTS rig count ok (6)"}, want: false},
		{name: "facts seat cap disagrees", lines: []string{"SKILL-DRIFT FACTS seat cap: settings say max_overflow 6, the skill says 4"}, want: true},
		{name: "facts om backend disagrees", lines: []string{"SKILL-DRIFT FACTS om backend: config is Sonnet, the skill does not state the Sonnet exception"}, want: true},
		{name: "facts rig count disagrees", lines: []string{"SKILL-DRIFT FACTS rig count: gt lists 5 (a,b,c,d,e), the skill says six"}, want: true},
		{name: "facts seat cap unchecked", lines: []string{"SKILL-DRIFT FACTS seat cap unchecked: cannot read /town/settings/config.json: no such file"}, want: true},
		{name: "facts updated stale", lines: []string{"SKILL-DRIFT FACTS 'Updated 2026-01-01' is 300 days old; bump it with any edit"}, want: true},
		{name: "trim passes", lines: []string{"SKILL-DRIFT TRIM biggest sections: Intro (120 bytes)"}, want: false},
		{name: "unknown line refuses", lines: []string{"SKILL-DRIFT NEW THING: something the table does not know"}, want: true},
		{name: "empty line refuses", lines: []string{""}, want: true},
		{name: "one problem among clean lines", lines: []string{
			"SKILL-DRIFT SIZE ok: 4 bytes (1 lines, ~1 tokens), budget 5 (source: default), headroom 1",
			"SKILL-DRIFT PROTECTED baseline written from the current file for 'Judgment calls you hold'",
			"SKILL-DRIFT PROTECTED MISSING: 'SIGQUIT' is gone from the skill; restore it unless the operator approved removing it",
		}, want: true},
		{name: "clean report of every check passes", lines: []string{
			"SKILL-DRIFT SIZE ok: 4 bytes (1 lines, ~1 tokens), budget 5 (source: default), headroom 1",
			"SKILL-DRIFT PROTECTED ok (4 phrases, section hash unchanged)",
			"SKILL-DRIFT FACTS seat cap ok (6)",
			"SKILL-DRIFT FACTS om backend ok (default)",
			"SKILL-DRIFT FACTS rig count ok (6)",
			"SKILL-DRIFT TRIM largest line 3, 40 bytes: x",
		}, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HasProblem(c.lines); got != c.want {
				t.Fatalf("HasProblem(%q) = %v, want %v", c.lines, got, c.want)
			}
		})
	}
}
