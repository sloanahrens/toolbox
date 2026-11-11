package header

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// TestEveryCommandCarriesAClassHeader is the ratchet: every package under
// cmd/ has a doc comment that Parse accepts. It reads the repository tree
// (cache-honest: the test opens every file it judges).
func TestEveryCommandCarriesAClassHeader(t *testing.T) {
	root := filepath.Join("..", "..", "cmd")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("cmd/ holds no command; the ratchet has nothing to check")
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		fset := token.NewFileSet()
		pkgs, err := parser.ParseDir(fset, dir, nil, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		var doc string
		for _, p := range pkgs {
			for _, f := range p.Files {
				if f.Doc != nil {
					doc += f.Doc.Text() + "\n"
				}
			}
		}
		if _, err := Parse(doc); err != nil {
			t.Errorf("cmd/%s: %v", e.Name(), err)
		}
	}
}
