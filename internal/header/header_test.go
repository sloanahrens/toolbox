package header

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		name, doc string
		want      Header
		wantErr   string
	}{
		{name: "complete", doc: "// Command x.\n// Class: operator tool. Owner: overseer. Reads: the daemon log. Writes: nothing.",
			want: Header{Class: "operator tool", Owner: "overseer", Reads: "the daemon log", Writes: "nothing"}},
		{name: "one per line", doc: "// Class: operator tool\n// Owner: operator\n// Reads: beads\n// Writes: nothing\n",
			want: Header{Class: "operator tool", Owner: "operator", Reads: "beads", Writes: "nothing"}},
		{name: "missing owner", doc: "// Class: operator tool. Reads: x. Writes: nothing.", wantErr: "Owner is missing"},
		{name: "wrong class", doc: "// Class: town function. Owner: o. Reads: x. Writes: y.", wantErr: "toolbox holds operator tools only"},
		{name: "empty", doc: "", wantErr: "Class is missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Parse(c.doc)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
