package server

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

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

// completionChartItems returns the chart items of the completions per year. The bar of year is highlighted. Each
// tooltip has the year and the count, and every bar after the first also has the change from the year before it.
func completionChartItems(years []yearCount, year int) []columnChartItem {
	items := make([]columnChartItem, 0, len(years))
	for i, yc := range years {
		tooltip := []string{
			strconv.Itoa(yc.Year),
			countLabel(yc.Count, "playthrough completed", "playthroughs completed"),
		}

		item := columnChartItem{
			Label:     strconv.Itoa(yc.Year),
			Value:     yc.Count,
			Highlight: yc.Year == year,
			Tooltip:   tooltip,
			Change:    completionChange(years, i),
		}

		items = append(items, item)
	}
	return items
}

// monthCounts returns the number of playthroughs per month of their finish date, January first. completed comes from
// completedIn, so every row has a finish date.
func monthCounts(completed []database.YearPlaythrough) [12]int {
	var counts [12]int
	for _, row := range completed {
		counts[row.Playthrough.FinishedAt.Month()-1]++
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
				countLabel(count, "playthrough completed", "playthroughs completed"),
			},
		})
	}
	return items
}

// outcomeCounts returns the number of playthroughs of year per outcome. A playthrough that finished after year counts as
// in progress, because it was open on 31 December. The counts add up to the number of rows.
func outcomeCounts(rows []database.YearPlaythrough, year int) map[database.PlaythroughOutcome]int {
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
				countLabel(count, "playthrough", "playthroughs"),
			},
		})
	}
	return items
}

// categoryCount is the number of playthroughs of one platform or one genre.
type categoryCount struct {
	Name  string
	Count int
}

// platformCounts returns the number of playthroughs per platform, sorted by sortCategoryCounts, and the number of
// playthroughs without a platform.
func platformCounts(rows []database.YearPlaythrough) ([]categoryCount, int) {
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
func genreCounts(rows []database.YearPlaythrough, genres map[int64][]string) ([]categoryCount, int) {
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

// splitChartRows is the largest number of known platforms or genres in their charts. The rest is summed in the row
// "Other".
const splitChartRows = 8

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
				countLabel(c.Count, "playthrough", "playthroughs"),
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
				countLabel(sum, "playthrough", "playthroughs"),
				countLabel(len(rest), moreSingular, morePlural),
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
				countLabel(unknown, "playthrough", "playthroughs"),
			},
		})
	}

	return items
}

// timelineItems returns one timeline item per playthrough with a date, earliest start first, then by label, then in the
// order of rows. A playthrough with a start and a finish date runs from start to finish, and one in progress runs to
// today. A playthrough with only one date, or in progress with a start after today, is a diamond at its date. Each
// tooltip has the label, the dates, the outcome with the number of days when both ends are known, and the platform.
// today is a calendar date at midnight UTC.
func timelineItems(rows []database.YearPlaythrough, today time.Time) []timelineItem {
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
			datesLine = shortDateLabel(item.Start) + " to " + shortDateLabel(item.End)
			outcomeLine = outcomeLabel(pt.Outcome) + " · " + countLabel(days, "day", "days")
		case pt.StartedAt != nil && item.Outcome == database.PlaythroughOutcomePlaying && !pt.StartedAt.After(today):
			item.Start = *pt.StartedAt
			item.End = today
			days := daysInclusive(item.Start, item.End)
			datesLine = "Since " + shortDateLabel(item.Start)
			outcomeLine = outcomeLabel(pt.Outcome) + " · " + countLabel(days, "day", "days") + " so far"
		case pt.StartedAt != nil:
			item.Start = *pt.StartedAt
			item.Marker = true
			datesLine = "Started " + shortDateLabel(item.Start)
			outcomeLine = outcomeLabel(pt.Outcome)
		case pt.FinishedAt != nil:
			item.Start = *pt.FinishedAt
			item.Marker = true
			datesLine = "Finished " + shortDateLabel(item.Start)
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
