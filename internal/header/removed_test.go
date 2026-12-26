package header

import (
	"errors"
	"os"
	"testing"
)

// TestPlaceholderCommandIsGone guards the removal of the tb-hello placeholder
// command: cmd/tb-hello must not exist. Any stat error other than "does not
// exist" fails too, so an unreadable path is never read as gone.
func TestPlaceholderCommandIsGone(t *testing.T) {
	t.Parallel()
	_, err := os.Stat("../../cmd/tb-hello")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cmd/tb-hello still exists or could not be checked: %v", err)
	}
}
