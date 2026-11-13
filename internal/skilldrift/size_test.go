package skilldrift

import "testing"

func TestSize(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		budget int
		want   string
	}{
		{
			name:   "over budget",
			text:   "0123456789",
			budget: 5,
			want:   "SKILL-DRIFT SIZE OVER: 10 bytes (1 lines, ~2 tokens), budget 5 (source: default), over by 5",
		},
		{
			name:   "at budget",
			text:   "01234",
			budget: 5,
			want:   "SKILL-DRIFT SIZE ok: 5 bytes (1 lines, ~1 tokens), budget 5 (source: default), headroom 0",
		},
		{
			name:   "under budget",
			text:   "0123",
			budget: 5,
			want:   "SKILL-DRIFT SIZE ok: 4 bytes (1 lines, ~1 tokens), budget 5 (source: default), headroom 1",
		},
		{
			name:   "multiline counts the split",
			text:   "a\nb",
			budget: 10,
			want:   "SKILL-DRIFT SIZE ok: 3 bytes (2 lines, ~0 tokens), budget 10 (source: default), headroom 7",
		},
		{
			name:   "empty file",
			text:   "",
			budget: 10,
			want:   "SKILL-DRIFT SIZE ok: 0 bytes (1 lines, ~0 tokens), budget 10 (source: default), headroom 10",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Size(c.text, c.budget, BudgetDefault); got != c.want {
				t.Fatalf("Size = %q, want %q", got, c.want)
			}
		})
	}
}
