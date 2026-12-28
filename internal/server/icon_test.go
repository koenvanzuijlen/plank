package server

import (
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

// TestIconListMatchesEmbeddedFiles checks that icons.txt lists each embedded SVG file exactly once, and no other names.
func TestIconListMatchesEmbeddedFiles(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("icons/icons.txt")
	if err != nil {
		t.Fatalf("os.ReadFile(icons.txt) error = %v, want nil", err)
	}
	listed := strings.Fields(string(data))

	files, err := fs.Glob(iconFiles, "icons/*.svg")
	if err != nil {
		t.Fatalf("fs.Glob() error = %v, want nil", err)
	}
	embedded := make([]string, 0, len(files))
	for _, f := range files {
		embedded = append(embedded, strings.TrimSuffix(path.Base(f), ".svg"))
	}

	slices.Sort(listed)
	slices.Sort(embedded)
	if !slices.Equal(listed, embedded) {
		t.Errorf("icons.txt names = %v, want %v", listed, embedded)
	}
}
