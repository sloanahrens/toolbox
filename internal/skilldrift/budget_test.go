package skilldrift

import (
	"strings"
	"testing"
)

func TestBudgetParse(t *testing.T) {
	const path = "/home/.claude/docs/handbook-budget"
	cases := []struct {
		name    string
		text    string
		want    int
		wantErr bool
	}{
		{name: "plain number", text: "40960", want: 40960},
		{name: "trailing newline", text: "40960\n", want: 40960},
		{name: "surrounding spaces", text: "  12000 \r\n", want: 12000},
		{name: "empty file", text: "", wantErr: true},
		{name: "whitespace only", text: " \n", wantErr: true},
		{name: "word", text: "forty", wantErr: true},
		{name: "two numbers", text: "40 960", wantErr: true},
		{name: "decimal", text: "40.5", wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseBudget(c.text, path)
			if c.wantErr {
				if err == nil {
					t.Fatalf("ParseBudget(%q) = %d, want an error", c.text, got)
				}
				if !strings.Contains(err.Error(), path) {
					t.Fatalf("error = %q, want it to name %s", err, path)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseBudget(%q) error = %v", c.text, err)
			}
			if got != c.want {
				t.Fatalf("ParseBudget(%q) = %d, want %d", c.text, got, c.want)
			}
		})
	}
}

func TestBudgetSizeNamesSource(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   string
	}{
		{name: "given", source: BudgetGiven, want: "budget 5 (source: given), headroom 0"},
		{name: "file", source: BudgetFile, want: "budget 5 (source: file), headroom 0"},
		{name: "default", source: BudgetDefault, want: "budget 5 (source: default), headroom 0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Size("01234", 5, c.source)
			if !strings.Contains(got, c.want) {
				t.Fatalf("Size = %q, want it to contain %q", got, c.want)
			}
		})
	}
}
