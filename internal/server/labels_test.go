package server

import "testing"

// TestCountLabel checks that countLabel writes the count before the singular or the plural noun.
func TestCountLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		count int
		want  string
	}{
		{0, "0 games"},
		{1, "1 game"},
		{2, "2 games"},
	}
	for _, tt := range tests {
		if got := countLabel(tt.count, "game", "games"); got != tt.want {
			t.Errorf("countLabel(%d) = %q, want %q", tt.count, got, tt.want)
		}
	}
}

func TestDateInputValueNil(t *testing.T) {
	t.Parallel()
	if got := dateInputValue(nil); got != "" {
		t.Errorf("dateInputValue(nil) = %q, want %q", got, "")
	}
}
