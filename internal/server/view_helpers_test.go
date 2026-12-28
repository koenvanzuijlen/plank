package server

import (
	"testing"
	"time"
)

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

// TestRatingScore checks that the score shows half stars and drops the trailing zeros of whole stars.
func TestRatingScore(t *testing.T) {
	t.Parallel()
	tests := []struct {
		rating int64
		want   string
	}{
		{1, "0.5"},
		{2, "1"},
		{7, "3.5"},
		{10, "5"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := ratingScore(tt.rating); got != tt.want {
				t.Errorf("ratingScore(%d) = %q, want %q", tt.rating, got, tt.want)
			}
		})
	}
}

func TestRatingLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		rating int64
		want   string
	}{
		{name: "half star", rating: 1, want: "0.5 out of 5"},
		{name: "whole star", rating: 2, want: "1 out of 5"},
		{name: "odd rating", rating: 7, want: "3.5 out of 5"},
		{name: "maximum", rating: 10, want: "5 out of 5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ratingLabel(tt.rating); got != tt.want {
				t.Errorf("ratingLabel(%d) = %q, want %q", tt.rating, got, tt.want)
			}
		})
	}
}
