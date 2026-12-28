package server

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// ratingScore returns the rating as a number of stars from 0.5 to 5, without trailing zeros ("4.5", "5").
func ratingScore(rating int64) string {
	starCount := float64(rating) / 2
	return fmt.Sprintf("%g", starCount)
}

// ratingLabel converts a numeric rating into an accessible textual representation.
func ratingLabel(rating int64) string {
	return ratingScore(rating) + " out of 5"
}

// dateInputValue returns the date as the value of a date input (2006-01-02). It returns an empty string if the date is
// nil, so that the input is empty.
func dateInputValue(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

// layoutTheme returns the theme of the signed-in user in ctx. It returns ThemeSystem if ctx has no user, or if the
// theme of the user is not valid.
func layoutTheme(ctx context.Context) database.Theme {
	user, ok := userFromContext(ctx)
	if !ok || !user.Theme.Valid() {
		return database.ThemeSystem
	}
	return user.Theme
}
