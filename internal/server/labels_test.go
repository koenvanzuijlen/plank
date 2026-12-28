package server

import (
	"testing"
	"time"
)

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

// TestCountNoun checks that countNoun uses the singular only for a count of 1.
func TestCountNoun(t *testing.T) {
	t.Parallel()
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

// TestDateLabel checks the text of a calendar date with a full and with a short month. The day has no leading zero.
func TestDateLabel(t *testing.T) {
	t.Parallel()
	date := time.Date(2026, time.February, 2, 0, 0, 0, 0, time.UTC)
	if got, want := dateLabel(date), "2 February 2026"; got != want {
		t.Errorf("dateLabel() = %q, want %q", got, want)
	}
	if got, want := shortDateLabel(date), "2 Feb 2026"; got != want {
		t.Errorf("shortDateLabel() = %q, want %q", got, want)
	}
}

// TestDateTimeLabel checks that dateTimeLabel shows the time of day in the time zone of its argument.
func TestDateTimeLabel(t *testing.T) {
	t.Parallel()
	amsterdam, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatalf("time.LoadLocation() failed: %v", err)
	}
	tests := []struct {
		name string
		time time.Time
		want string
	}{
		{"UTC", time.Date(2026, time.December, 2, 4, 5, 0, 0, time.UTC), "2 December 2026, 04:05"},
		{"Amsterdam", time.Date(2026, time.January, 9, 18, 30, 0, 0, amsterdam), "9 January 2026, 18:30"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dateTimeLabel(tt.time); got != tt.want {
				t.Errorf("dateTimeLabel() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestDateInputValue checks that a nil date gives an empty string and a date gives the format of a date input.
func TestDateInputValue(t *testing.T) {
	t.Parallel()
	date := time.Date(2026, time.January, 2, 15, 4, 5, 0, time.UTC)
	tests := []struct {
		name string
		date *time.Time
		want string
	}{
		{"nil", nil, ""},
		{"date", &date, "2026-01-02"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dateInputValue(tt.date); got != tt.want {
				t.Errorf("dateInputValue() = %q, want %q", got, tt.want)
			}
		})
	}
}
