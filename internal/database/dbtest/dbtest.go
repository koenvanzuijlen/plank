// Package dbtest gives each test its own copy of a database file.
package dbtest

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Template is a database file that exists once per test run. Create it with NewTemplate.
type Template struct {
	content func() ([]byte, error)
}

// NewTemplate returns the template of the database file that create makes at path. create runs once, at the first call
// of Copy, and closes the database before it returns.
func NewTemplate(create func(path string) error) *Template {
	return &Template{content: sync.OnceValues(func() ([]byte, error) {
		dir, err := os.MkdirTemp("", "plank-test")
		if err != nil {
			return nil, fmt.Errorf("create directory: %w", err)
		}
		defer func() { _ = os.RemoveAll(dir) }()

		path := filepath.Join(dir, "migrated.db")
		if err := create(path); err != nil {
			return nil, fmt.Errorf("create database: %w", err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read database: %w", err)
		}
		return content, nil
	})}
}

// Copy writes a copy of the database file to a temporary directory of the test and returns its path. It fails the test
// if the file cannot be created or written.
func (template *Template) Copy(t testing.TB) string {
	t.Helper()
	content, err := template.content()
	if err != nil {
		t.Fatalf("Template.content() failed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "test.db")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("os.WriteFile() failed: %v", err)
	}
	return path
}
