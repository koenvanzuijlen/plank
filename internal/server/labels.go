package server

import (
	"fmt"
	"strconv"
	"time"
)

// countLabel returns count with its noun, such as "1 game" or "0 games".
func countLabel(count int, singular, plural string) string {
	return fmt.Sprintf("%d %s", count, countNoun(count, singular, plural))
}

// countNoun returns singular when count is 1, and plural for any other count, such as 0.
func countNoun(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

// dateLabel returns a calendar date as text, such as "20 November 2026".
func dateLabel(date time.Time) string {
	return date.Format("2 January 2006")
}

// shortDateLabel returns a calendar date with a short month, such as "2 Feb 2026".
func shortDateLabel(date time.Time) string {
	return date.Format("2 Jan 2006")
}

// releaseYearLabel returns the year of a release date, such as "2015", or an empty string if the date is nil.
func releaseYearLabel(releasedAt *time.Time) string {
	if releasedAt == nil {
		return ""
	}
	return strconv.Itoa(releasedAt.Year())
}

// dateTimeLabel returns t as a date and a time of day, such as "2 December 2026, 04:00". The caller converts t to the
// time zone of the reader first.
func dateTimeLabel(t time.Time) string {
	return t.Format("2 January 2006, 15:04")
}

// dateInputValue returns the date as the value of a date input (2006-01-02). It returns an empty string if the date is
// nil, so that the input is empty.
func dateInputValue(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}
