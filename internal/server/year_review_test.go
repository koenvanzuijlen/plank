package server

import (
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestParseYear checks which path values parseYear accepts as a year.
func TestParseYear(t *testing.T) {
	tests := []struct {
		value  string
		want   int
		wantOK bool
	}{
		{"2026", 2026, true},
		{"1000", 1000, true},
		{"9999", 9999, true},
		{"999", 0, false},
		{"0999", 0, false},
		{"+202", 0, false},
		{"-202", 0, false},
		{"20266", 0, false},
		{"abcd", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseYear(tt.value)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("parseYear(%q) = %d, %v, want %d, %v", tt.value, got, ok, tt.want, tt.wantOK)
		}
	}
}

// TestCountCompleted checks that countCompleted counts only the completed playthroughs with a finish date in the year.
func TestCountCompleted(t *testing.T) {
	finished := func(y int, m time.Month, d int) *time.Time {
		return new(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
	}
	tests := []struct {
		outcome    string
		finishedAt *time.Time
	}{
		{"completed", finished(2026, 3, 1)},
		{"completed", finished(2026, 12, 31)},
		{"completed", finished(2025, 12, 31)},
		{"completed", nil},
		{"retired", finished(2026, 5, 1)},
		{"playing", nil},
	}
	rows := make([]dbgen.ListPlaythroughsInPeriodRow, 0, len(tests))
	for _, tt := range tests {
		rows = append(rows, dbgen.ListPlaythroughsInPeriodRow{
			Playthrough: dbgen.Playthrough{Outcome: tt.outcome, FinishedAt: tt.finishedAt},
		})
	}
	if got := countCompleted(rows, 2026); got != 2 {
		t.Errorf("countCompleted() = %d, want %d", got, 2)
	}
}

// TestCountNoun checks that countNoun uses the singular only for a count of 1.
func TestCountNoun(t *testing.T) {
	tests := []struct {
		count int
		want  string
	}{
		{0, "games"},
		{1, "game"},
		{2, "games"},
	}
	for _, tt := range tests {
		if got := countNoun(tt.count, "game", "games"); got != tt.want {
			t.Errorf("countNoun(%d) = %q, want %q", tt.count, got, tt.want)
		}
	}
}
