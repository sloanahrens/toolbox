package header

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// absent is nil only when os.Stat fails with os.ErrNotExist.
func absent(path string) error {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		return fmt.Errorf("%s still exists", path)
	}
	return fmt.Errorf("%s could not be checked: %w", path, err)
}

// TestPlaceholderCommandIsGone guards the tb-hello removal.
func TestPlaceholderCommandIsGone(t *testing.T) {
	t.Parallel()
	if err := absent("../../cmd/tb-hello"); err != nil {
		t.Fatal(err)
	}
}

// TestAbsent drives each outcome of absent over a temp directory.
func TestAbsent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"missing path passes", filepath.Join(dir, "missing"), false},
		{"existing directory fails", dir, true},
		{"path below a regular file fails", filepath.Join(dir, "file", "child"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := absent(tt.path); (err != nil) != tt.wantErr {
				t.Fatalf("absent(%q) = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
		})
	}
}
