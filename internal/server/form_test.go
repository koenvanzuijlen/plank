package server

import (
	"bytes"
	"strings"
	"testing"
)

// TestNewPasswordInput checks the field name, the autocomplete value and the minimum length of the input. A browser
// ignores a wrong value without a message.
func TestNewPasswordInput(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := newPasswordInput("password").Render(t.Context(), &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	body := buf.String()
	for _, want := range []string{
		`name="password"`,
		`autocomplete="new-password"`,
		`minlength="12"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("newPasswordInput() = %q, want it to contain %q", body, want)
		}
	}
}
