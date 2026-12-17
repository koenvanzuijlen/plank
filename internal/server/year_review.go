package server

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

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

// completionChartYears is the largest number of years in the chart of completions per year.
const completionChartYears = 10

// yearCount is the number of playthroughs completed in one year.
type yearCount struct {
	Year, Count int
}

// completionsPerYear returns the number of completed playthroughs per year, from the first year with a completion up to
// and including year, at most the last completionChartYears years. A year without completions in that range has the
// count 0. It returns nil when no completion is in or before year.
func completionsPerYear(dates []time.Time, year int) []yearCount {
	counts := make(map[int]int)
	first := year
	for _, date := range dates {
		y := date.Year()
		if y <= year {
			counts[y]++
		}
		if y < first {
			first = y
		}
	}
	if len(counts) == 0 {
		return nil
	}
	start := max(first, year-completionChartYears+1)

	result := make([]yearCount, 0, completionChartYears)
	for y := start; y <= year; y++ {
		result = append(result, yearCount{
			Year:  y,
			Count: counts[y],
		})
	}
	return result
}

// completionChange returns the change in completed playthroughs from previousYear.
func completionChange(count, previousCount, previousYear int) statChange {
	return statChange{Diff: count - previousCount, Previous: strconv.Itoa(previousYear)}
}

// completionChartItems returns the chart items of the completions per year. The bar of year is highlighted. Each
// tooltip has the year and the count, and every bar after the first also has the change from the year before it.
func completionChartItems(years []yearCount, year int) []columnChartItem {
	items := make([]columnChartItem, 0, len(years))
	for i, yc := range years {
		tooltip := []string{
			strconv.Itoa(yc.Year),
			fmt.Sprintf("%d %s", yc.Count, countNoun(yc.Count, "playthrough completed", "playthroughs completed")),
		}

		item := columnChartItem{
			Label:     strconv.Itoa(yc.Year),
			Value:     yc.Count,
			Highlight: yc.Year == year,
			Tooltip:   tooltip,
		}
		if i > 0 {
			item.Change = new(completionChange(yc.Count, years[i-1].Count, years[i-1].Year))
		}

		items = append(items, item)
	}
	return items
}

// countNoun returns singular when count is 1, and plural for any other count, such as 0.
func countNoun(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

// yearReviewNumber is one stat tile of the year in review: a number and its label. Change is an optional third line
// with the change from an earlier period; nil means none.
type yearReviewNumber struct {
	Value  int64
	Label  string
	Change *statChange
}

// yearReviewNumbers returns the key numbers of a year in review: the playthroughs completed, the playthroughs played
// and the games added to the library or the wishlist, each with a singular or plural label. The completed tile has
// completedChange as its change.
func yearReviewNumbers(completed, played int, added int64, completedChange *statChange) []yearReviewNumber {
	return []yearReviewNumber{
		{
			Value:  int64(completed),
			Label:  countNoun(completed, "Playthrough completed", "Playthroughs completed"),
			Change: completedChange,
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

// topRatedLimit is the number of games in the section "Highest rated".
const topRatedLimit = 3

// topRatedGame is one game of the section "Highest rated": its rank from 1, the game, its rating, and the latest finish
// date of its playthroughs in the year, or nil if none finished in the year.
type topRatedGame struct {
	Rank           int
	Game           dbgen.Game
	Rating         int64
	LastFinishedAt *time.Time
}

// topRatedGames returns up to topRatedLimit rated games with a playthrough in rows, highest rating first. A game with
// several playthroughs counts once. Games with the same rating are ordered by their latest finish date in year, latest
// first, with games without one after them, then by title and IGDB ID. A game without a rating is left out.
func topRatedGames(rows []dbgen.ListPlaythroughsInPeriodRow, year int) []topRatedGame {
	mapped := make(map[int64]*topRatedGame)

	for _, row := range rows {
		if row.Rating == nil {
			continue
		}

		entry, exists := mapped[row.Game.ID]
		if !exists {
			entry = &topRatedGame{
				Game:   row.Game,
				Rating: *row.Rating,
			}
			mapped[row.Game.ID] = entry
		}

		if row.Playthrough.FinishedAt != nil && row.Playthrough.FinishedAt.Year() == year {
			if entry.LastFinishedAt == nil || entry.LastFinishedAt.Before(*row.Playthrough.FinishedAt) {
				entry.LastFinishedAt = row.Playthrough.FinishedAt
			}
		}
	}

	var games []topRatedGame
	for _, g := range mapped {
		games = append(games, *g)
	}

	slices.SortFunc(games, func(a, b topRatedGame) int {
		return cmp.Or(
			cmp.Compare(b.Rating, a.Rating),
			compareDatesNilLast(a.LastFinishedAt, b.LastFinishedAt, sortOrderDesc),
			cmp.Compare(a.Game.Title, b.Game.Title),
			cmp.Compare(a.Game.IgdbID, b.Game.IgdbID),
		)
	})

	top := games[:min(len(games), topRatedLimit)]
	for i := range top {
		top[i].Rank = i + 1
	}
	return top
}
