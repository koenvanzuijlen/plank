package server

import (
	"fmt"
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

// completionChange returns the change in completed playthroughs from previousYear as text, such as "+5 from 2024". A
// decrease has a minus sign (U+2212), and no change is "Same as 2024".
func completionChange(count, previousCount, previousYear int) string {
	diff := count - previousCount
	if diff > 0 {
		return fmt.Sprintf("+%d from %d", diff, previousYear)
	}
	if diff < 0 {
		return fmt.Sprintf("−%d from %d", -diff, previousYear)
	}
	return fmt.Sprintf("Same as %d", previousYear)
}

// completionChartItems returns the chart items of the completions per year. The bar of year is highlighted. Each
// tooltip has the year and the count, and every bar after the first also compares with the year before it.
func completionChartItems(years []yearCount, year int) []columnChartItem {
	items := make([]columnChartItem, 0, len(years))
	for i, yc := range years {
		tooltip := []string{
			strconv.Itoa(yc.Year),
			fmt.Sprintf("%d %s", yc.Count, countNoun(yc.Count, "playthrough completed", "playthroughs completed")),
		}
		if i > 0 {
			tooltip = append(tooltip, completionChange(yc.Count, years[i-1].Count, years[i-1].Year))
		}
		items = append(items, columnChartItem{
			Label:     strconv.Itoa(yc.Year),
			Value:     yc.Count,
			Highlight: yc.Year == year,
			Tooltip:   tooltip,
		})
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

// yearReviewNumber is one stat tile of the year in review: a number and its label. Detail is an optional third line,
// such as a comparison; empty means none.
type yearReviewNumber struct {
	Value  int64
	Label  string
	Detail string
}

// yearReviewNumbers returns the key numbers of a year in review: the playthroughs completed, the playthroughs played
// and the games added to the library or the wishlist, each with a singular or plural label. The completed tile has
// completedDetail as its detail.
func yearReviewNumbers(completed, played int, added int64, completedDetail string) []yearReviewNumber {
	return []yearReviewNumber{
		{
			Value:  int64(completed),
			Label:  countNoun(completed, "Playthrough completed", "Playthroughs completed"),
			Detail: completedDetail,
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
