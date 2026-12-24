package database

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// YearPlaythrough is a playthrough that was played in a year, with its game. Rating is the rating of the user game,
// or nil without a rating. PlatformName is nil for a playthrough without a platform.
type YearPlaythrough struct {
	Playthrough  dbgen.Playthrough
	Game         dbgen.Game
	Rating       *int64
	PlatformName *string
}

// ListPlaythroughsInYear returns the playthroughs of the user that were played in year, by ID, each with its game, the
// rating of the user game and the name of its platform. A playthrough is played in a year when its period overlaps the
// year: from the start date to the finish date, or to today while it is playing. A playthrough with only a start date
// and another outcome counts in the year of its start date, and one with only a finish date in the year of its finish
// date. A playthrough without dates counts in no year. Playthrough dates are calendar dates, so the year runs from
// 1 January to 31 December in UTC.
func (s *Store) ListPlaythroughsInYear(ctx context.Context, userID int64, year int) ([]YearPlaythrough, error) {
	start := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, 0)

	rows, err := s.queries.ListPlaythroughsInPeriod(ctx, dbgen.ListPlaythroughsInPeriodParams{
		UserID:      userID,
		PeriodStart: &start,
		PeriodEnd:   &end,
	})
	if err != nil {
		return nil, fmt.Errorf("list playthroughs in period: %w", err)
	}
	playthroughs := make([]YearPlaythrough, 0, len(rows))
	for _, row := range rows {
		playthroughs = append(playthroughs, YearPlaythrough(row))
	}
	return playthroughs, nil
}

// ListCompletionDates returns the finish dates of all completed playthroughs of the user, earliest first. A completed
// playthrough without a finish date is left out.
func (s *Store) ListCompletionDates(ctx context.Context, userID int64) ([]time.Time, error) {
	rows, err := s.queries.ListCompletedPlaythroughFinishDates(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list completed playthrough finish dates: %w", err)
	}
	dates := make([]time.Time, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		dates = append(dates, *r)
	}
	return dates, nil
}

// CountGamesAdded returns the number of games that the user added to the library or the wishlist from from up to, but
// not including, to. A game counts at the date it first entered the library or the wishlist. The store converts from
// and to to UTC, because SQLite compares the stored UTC text.
func (s *Store) CountGamesAdded(ctx context.Context, userID int64, from, to time.Time) (int64, error) {
	count, err := s.queries.CountUserGamesAddedInPeriod(ctx, dbgen.CountUserGamesAddedInPeriodParams{
		UserID:      userID,
		PeriodStart: from.UTC(),
		PeriodEnd:   to.UTC(),
	})
	if err != nil {
		return 0, fmt.Errorf("count user games added in period: %w", err)
	}
	return count, nil
}
