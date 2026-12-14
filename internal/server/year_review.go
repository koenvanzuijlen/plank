package server

import (
	"strconv"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// firstReviewYear is the earliest year that has a year in review. A year has four digits, so the pager has no link
// before this year.
const firstReviewYear = 1000

// parseYear returns value as a year. ok is false unless value is four digits that do not start with a zero, so a year
// is from 1000 to 9999 and has one spelling.
func parseYear(value string) (int, bool) {
	if len(value) != 4 {
		return 0, false
	}

	for i := 0; i < len(value); i++ {
		if i == 0 && value[i] == '0' {
			return 0, false
		}
		if value[i] < '0' || value[i] > '9' {
			return 0, false
		}
	}

	year, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}

	return year, true
}

// countCompleted returns the number of playthroughs that were completed in year: the outcome is completed and the
// finish date is in year.
func countCompleted(playthroughs []dbgen.ListPlaythroughsInPeriodRow, year int) int {
	count := 0
	for _, p := range playthroughs {
		if p.Playthrough.Outcome == string(database.PlaythroughOutcomeCompleted) &&
			p.Playthrough.FinishedAt != nil &&
			p.Playthrough.FinishedAt.Year() == year {
			count++
		}
	}
	return count
}

// countNoun returns singular when count is 1, and plural for any other count, such as 0.
func countNoun(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

// yearReviewNumber is one stat tile of the year in review: a number and its label.
type yearReviewNumber struct {
	Value int64
	Label string
}

// yearReviewNumbers returns the key numbers of a year in review: the playthroughs completed, the playthroughs played
// and the games added to the library or the wishlist, each with a singular or plural label.
func yearReviewNumbers(completed, played int, added int64) []yearReviewNumber {
	return []yearReviewNumber{
		{
			Value: int64(completed),
			Label: countNoun(completed, "Playthrough completed", "Playthroughs completed"),
		},
		{
			Value: int64(played),
			Label: countNoun(played, "Total playthrough", "Total playthroughs"),
		},
		{
			Value: added,
			Label: countNoun(int(added), "Game added to your library or wishlist", "Games added to your library or wishlist"),
		},
	}
}
