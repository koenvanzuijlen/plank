package server

import (
	"cmp"
	"fmt"
	"math"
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

// monthCounts returns the number of playthroughs completed in each month of year, January first.
func monthCounts(rows []dbgen.ListPlaythroughsInPeriodRow, year int) [12]int {
	var counts [12]int
	for _, row := range rows {
		if row.Playthrough.Outcome == string(database.PlaythroughOutcomeCompleted) &&
			row.Playthrough.FinishedAt != nil &&
			row.Playthrough.FinishedAt.Year() == year {
			counts[row.Playthrough.FinishedAt.Month()-1]++
		}
	}
	return counts
}

// monthChartItems returns the chart items of the completions per month of year. The months with the most completions are
// highlighted.
func monthChartItems(counts [12]int, year int) []columnChartItem {
	var items []columnChartItem
	largest := slices.Max(counts[:])
	for i, count := range counts {
		month := time.Month(i + 1)
		items = append(items, columnChartItem{
			Label:     month.String()[:3],
			Value:     count,
			Highlight: count > 0 && count == largest,
			Tooltip: []string{
				month.String() + " " + strconv.Itoa(year),
				fmt.Sprintf("%d %s", count, countNoun(count, "playthrough completed", "playthroughs completed")),
			},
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

// playthroughLabel returns the label of a playthrough: the game title, followed by the playthrough name in brackets when
// it has one.
func playthroughLabel(title string, name *string) string {
	if name == nil {
		return title
	}
	return fmt.Sprintf("%s (%s)", title, *name)
}

// daysInclusive returns the number of calendar days from start to end, both included, so a playthrough that starts and
// ends on one day lasts 1 day. start and end are calendar dates at midnight UTC.
func daysInclusive(start, end time.Time) int {
	return int(end.Sub(start).Hours()/24) + 1
}

// shortDate returns a calendar date with a short month, such as "2 Feb 2026".
func shortDate(t time.Time) string {
	return t.Format("2 Jan 2006")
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

// finishTime is the time to finish of one completed playthrough: the days from start to finish, both included, the
// playthrough label, the IGDB ID of its game for the link, and its finish date for ties.
type finishTime struct {
	Days       int
	Label      string
	IgdbID     int64
	FinishedAt time.Time
}

// finishTimes holds the time to finish of the completed playthroughs of a year: the average in whole days, and the
// longest and the shortest playthrough.
type finishTimes struct {
	AverageDays       int
	Longest, Shortest finishTime
}

// yearFinishTimes returns the time to finish of the playthroughs completed in year that have a start date. ok is false
// when there are none. Among playthroughs with the same number of days, the one that finished first is the longest or
// the shortest, then the one with the first label.
func yearFinishTimes(rows []dbgen.ListPlaythroughsInPeriodRow, year int) (finishTimes, bool) {
	var times []finishTime
	sumDays := 0
	for _, row := range rows {
		if row.Playthrough.Outcome == string(database.PlaythroughOutcomeCompleted) &&
			row.Playthrough.StartedAt != nil &&
			row.Playthrough.FinishedAt != nil &&
			row.Playthrough.FinishedAt.Year() == year {

			days := daysInclusive(*row.Playthrough.StartedAt, *row.Playthrough.FinishedAt)
			sumDays += days
			times = append(times, finishTime{
				Days:       days,
				Label:      playthroughLabel(row.Game.Title, row.Playthrough.Name),
				IgdbID:     row.Game.IgdbID,
				FinishedAt: *row.Playthrough.FinishedAt,
			})
		}
	}

	if len(times) == 0 {
		return finishTimes{}, false
	}

	averageDays := int(math.Round(float64(sumDays) / float64(len(times))))

	longest := slices.MaxFunc(times, func(a, b finishTime) int {
		return cmp.Or(
			cmp.Compare(a.Days, b.Days),
			b.FinishedAt.Compare(a.FinishedAt),
			cmp.Compare(b.Label, a.Label),
		)
	})
	shortest := slices.MinFunc(times, func(a, b finishTime) int {
		return cmp.Or(
			cmp.Compare(a.Days, b.Days),
			a.FinishedAt.Compare(b.FinishedAt),
			cmp.Compare(a.Label, b.Label),
		)
	})

	return finishTimes{
		AverageDays: averageDays,
		Longest:     longest,
		Shortest:    shortest,
	}, true
}

// timelineItems returns one timeline item per playthrough with a date, earliest start first, then by label, then in the
// order of rows. A playthrough with a start and a finish date runs from start to finish, and one in progress runs to
// today. A playthrough with only one date, or in progress with a start after today, is a diamond at its date. Each
// tooltip has the label, the dates, the outcome with the number of days when both ends are known, and the platform.
// today is a calendar date at midnight UTC.
func timelineItems(rows []dbgen.ListPlaythroughsInPeriodRow, today time.Time) []timelineItem {
	var items []timelineItem
	for _, row := range rows {
		pt := row.Playthrough
		label := playthroughLabel(row.Game.Title, pt.Name)
		item := timelineItem{Label: label, Outcome: database.PlaythroughOutcome(pt.Outcome)}
		var datesLine, outcomeLine string

		switch {
		case pt.StartedAt != nil && pt.FinishedAt != nil:
			item.Start = *pt.StartedAt
			item.End = *pt.FinishedAt
			days := daysInclusive(item.Start, item.End)
			datesLine = shortDate(item.Start) + " to " + shortDate(item.End)
			outcomeLine = fmt.Sprintf("%s · %d %s", outcomeLabel(pt.Outcome), days, countNoun(days, "day", "days"))
		case pt.StartedAt != nil && item.Outcome == database.PlaythroughOutcomePlaying && !pt.StartedAt.After(today):
			item.Start = *pt.StartedAt
			item.End = today
			days := daysInclusive(item.Start, item.End)
			datesLine = "Since " + shortDate(item.Start)
			outcomeLine = fmt.Sprintf("%s · %d %s so far", outcomeLabel(pt.Outcome), days, countNoun(days, "day", "days"))
		case pt.StartedAt != nil:
			item.Start = *pt.StartedAt
			item.Marker = true
			datesLine = "Started " + shortDate(item.Start)
			outcomeLine = outcomeLabel(pt.Outcome)
		case pt.FinishedAt != nil:
			item.Start = *pt.FinishedAt
			item.Marker = true
			datesLine = "Finished " + shortDate(item.Start)
			outcomeLine = outcomeLabel(pt.Outcome)
		default:
			continue
		}

		item.Tooltip = []string{label, datesLine, outcomeLine}
		if row.PlatformName != nil {
			item.Tooltip = append(item.Tooltip, *row.PlatformName)
		}

		items = append(items, item)
	}

	slices.SortStableFunc(items, func(a, b timelineItem) int {
		return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.Label, b.Label))
	})

	return items
}

// timelineOutcomes returns the outcomes that occur in items, in display order, for the legend of the timeline.
func timelineOutcomes(items []timelineItem) []database.PlaythroughOutcome {
	seen := map[database.PlaythroughOutcome]bool{}
	for _, item := range items {
		seen[item.Outcome] = true
	}

	var outcomes []database.PlaythroughOutcome
	for _, outcome := range database.PlaythroughOutcomes {
		if seen[outcome] {
			outcomes = append(outcomes, outcome)
		}
	}
	return outcomes
}

// outcomeCounts returns the number of playthroughs of year per outcome. A playthrough that finished after year counts as
// in progress, because it was open on 31 December. The counts add up to the number of rows.
func outcomeCounts(rows []dbgen.ListPlaythroughsInPeriodRow, year int) map[database.PlaythroughOutcome]int {
	counts := make(map[database.PlaythroughOutcome]int)
	for _, row := range rows {
		outcome := database.PlaythroughOutcome(row.Playthrough.Outcome)
		if row.Playthrough.FinishedAt != nil && row.Playthrough.FinishedAt.Year() > year {
			outcome = database.PlaythroughOutcomePlaying
		}
		counts[outcome]++
	}
	return counts
}

// outcomeChartItems returns the rows of the outcome chart, one per outcome in display order, also for an outcome without
// playthroughs.
func outcomeChartItems(counts map[database.PlaythroughOutcome]int) []barChartItem {
	var items []barChartItem
	for _, outcome := range database.PlaythroughOutcomes {
		count := counts[outcome]
		items = append(items, barChartItem{
			Label:   outcomeLabel(string(outcome)),
			Value:   count,
			Outcome: outcome,
			Tooltip: []string{
				outcomeLabel(string(outcome)),
				fmt.Sprintf("%d %s", count, countNoun(count, "playthrough", "playthroughs")),
			},
		})
	}
	return items
}

// splitChartRows is the largest number of known platforms or genres in their charts. The rest is summed in the row
// "Other".
const splitChartRows = 8

// categoryCount is the number of playthroughs of one platform or one genre.
type categoryCount struct {
	Name  string
	Count int
}

// sortCategoryCounts returns counts as a slice, the largest count first and equal counts by name.
func sortCategoryCounts(counts map[string]int) []categoryCount {
	result := make([]categoryCount, 0, len(counts))
	for name, count := range counts {
		result = append(result, categoryCount{Name: name, Count: count})
	}
	slices.SortFunc(result, func(a, b categoryCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	return result
}

// platformCounts returns the number of playthroughs per platform, sorted by sortCategoryCounts, and the number of
// playthroughs without a platform.
func platformCounts(rows []dbgen.ListPlaythroughsInPeriodRow) ([]categoryCount, int) {
	counts := make(map[string]int)
	unknown := 0
	for _, row := range rows {
		if row.PlatformName == nil {
			unknown++
		} else {
			counts[*row.PlatformName]++
		}
	}
	return sortCategoryCounts(counts), unknown
}

// genreCounts returns the number of playthroughs per genre of their game, sorted by sortCategoryCounts, and the number
// of playthroughs of games without a genre. A playthrough counts once for each genre of its game. genres holds the
// genre names by internal game ID.
func genreCounts(rows []dbgen.ListPlaythroughsInPeriodRow, genres map[int64][]string) ([]categoryCount, int) {
	counts := make(map[string]int)
	unknown := 0
	for _, row := range rows {
		names := genres[row.Game.ID]
		if len(names) == 0 {
			unknown++
			continue
		}
		for _, name := range names {
			counts[name]++
		}
	}
	return sortCategoryCounts(counts), unknown
}

// splitChartItems returns the rows of a platform or genre chart: the first splitChartRows counts, then a muted row
// "Other" with the sum of the rest, then a muted row unknownLabel for the playthroughs without a platform or a genre.
// The tooltip of "Other" names how many more there are with moreSingular or morePlural.
func splitChartItems(counts []categoryCount, unknown int, unknownLabel, moreSingular, morePlural string) []barChartItem {
	shown := min(len(counts), splitChartRows)
	items := make([]barChartItem, 0, shown)
	for _, c := range counts[:shown] {
		items = append(items, barChartItem{
			Label: c.Name,
			Value: c.Count,
			Tooltip: []string{
				c.Name,
				fmt.Sprintf("%d %s", c.Count, countNoun(c.Count, "playthrough", "playthroughs")),
			},
		})
	}

	rest := counts[shown:]
	if len(rest) > 0 {
		sum := 0
		for _, c := range rest {
			sum += c.Count
		}
		items = append(items, barChartItem{
			Label: "Other",
			Value: sum,
			Muted: true,
			Tooltip: []string{
				"Other",
				fmt.Sprintf("%d %s", sum, countNoun(sum, "playthrough", "playthroughs")),
				fmt.Sprintf("%d %s", len(rest), countNoun(len(rest), moreSingular, morePlural)),
			},
		})
	}

	if unknown > 0 {
		items = append(items, barChartItem{
			Label: unknownLabel,
			Value: unknown,
			Muted: true,
			Tooltip: []string{
				unknownLabel,
				fmt.Sprintf("%d %s", unknown, countNoun(unknown, "playthrough", "playthroughs")),
			},
		})
	}

	return items
}
