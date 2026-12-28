package server

import (
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// TestGameStatusIconFiles checks that every status has an icon file.
func TestGameStatusIconFiles(t *testing.T) {
	t.Parallel()
	for _, status := range database.GameStatuses {
		name := gameStatusIcon(status)
		path := "icons/" + name + ".svg"
		if _, err := iconFiles.ReadFile(path); err != nil {
			t.Errorf("ReadFile(%q) error = %v, want nil (status %q)", path, err, status)
		}
	}
}
