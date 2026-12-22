package server

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestParseYear checks which path values parseYear accepts as a year.
func TestParseYear(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value  string
		want   int
		wantOK bool
	}{
		{"2026", 2026, true},
		{"1000", 1000, true},
		{"9999", 9999, true},
		{"999", 0, false},
		{"0999", 0, false},
		{"+202", 0, false},
		{"-202", 0, false},
		{"20266", 0, false},
		{"abcd", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseYear(tt.value)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("parseYear(%q) = %d, %v, want %d, %v", tt.value, got, ok, tt.want, tt.wantOK)
		}
	}
}

// TestCountCompleted checks that countCompleted counts only the completed playthroughs with a finish date in the year.
func TestCountCompleted(t *testing.T) {
	t.Parallel()
	finished := func(y int, m time.Month, d int) *time.Time {
		return new(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
	}
	tests := []struct {
		outcome    string
		finishedAt *time.Time
	}{
		{"completed", finished(2026, 3, 1)},
		{"completed", finished(2026, 12, 31)},
		{"completed", finished(2025, 12, 31)},
		{"completed", nil},
		{"retired", finished(2026, 5, 1)},
		{"playing", nil},
	}
	rows := make([]dbgen.ListPlaythroughsInPeriodRow, 0, len(tests))
	for _, tt := range tests {
		rows = append(rows, dbgen.ListPlaythroughsInPeriodRow{
			Playthrough: dbgen.Playthrough{Outcome: tt.outcome, FinishedAt: tt.finishedAt},
		})
	}
	if got := countCompleted(rows, 2026); got != 2 {
		t.Errorf("countCompleted() = %d, want %d", got, 2)
	}
}

// TestCompletionsPerYear checks that completionsPerYear fills the years without completions with 0, leaves out the
// years after the page year, shows at most completionChartYears years, and returns nil without a completion up to the
// page year.
func TestCompletionsPerYear(t *testing.T) {
	t.Parallel()
	day := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	tests := []struct {
		name  string
		dates []time.Time
		year  int
		want  []yearCount
	}{
		{
			"gaps filled",
			[]time.Time{day(2023, 5, 1), day(2023, 6, 1), day(2025, 1, 1)},
			2026,
			[]yearCount{{2023, 2}, {2024, 0}, {2025, 1}, {2026, 0}},
		},
		{
			"later years left out",
			[]time.Time{day(2024, 1, 1), day(2027, 1, 1)},
			2025,
			[]yearCount{{2024, 1}, {2025, 0}},
		},
		{
			"at most 10 years",
			[]time.Time{day(2010, 1, 1), day(2026, 1, 1)},
			2026,
			[]yearCount{
				{2017, 0}, {2018, 0}, {2019, 0}, {2020, 0}, {2021, 0},
				{2022, 0}, {2023, 0}, {2024, 0}, {2025, 0}, {2026, 1},
			},
		},
		{"no completions", nil, 2026, nil},
		{"first completion after the year", []time.Time{day(2027, 1, 1)}, 2026, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := completionsPerYear(tt.dates, tt.year)
			if !slices.Equal(got, tt.want) || (got == nil) != (tt.want == nil) {
				t.Errorf("completionsPerYear() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestCompletionChange checks the change of an increase, a decrease and no change.
func TestCompletionChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		count         int
		previousCount int
		previousYear  int
		want          statChange
	}{
		{14, 9, 2024, statChange{Diff: 5, Previous: "2024"}},
		{6, 9, 2024, statChange{Diff: -3, Previous: "2024"}},
		{4, 4, 2024, statChange{Diff: 0, Previous: "2024"}},
	}
	for _, tt := range tests {
		got := completionChange(tt.count, tt.previousCount, tt.previousYear)
		if got != tt.want {
			t.Errorf("completionChange(%d, %d, %d) = %+v, want %+v",
				tt.count, tt.previousCount, tt.previousYear, got, tt.want)
		}
	}
}

// TestCompletionChartItems checks the label, value, highlight, tooltip and change of each item. Only the bars after the
// first have a change from the year before.
func TestCompletionChartItems(t *testing.T) {
	t.Parallel()
	got := completionChartItems([]yearCount{{2024, 9}, {2025, 14}}, 2025)
	want := []columnChartItem{
		{Label: "2024", Value: 9, Highlight: false, Tooltip: []string{"2024", "9 playthroughs completed"}},
		{
			Label: "2025", Value: 14, Highlight: true, Tooltip: []string{"2025", "14 playthroughs completed"},
			Change: &statChange{Diff: 5, Previous: "2024"},
		},
	}
	equal := func(a, b columnChartItem) bool {
		sameChange := (a.Change == nil) == (b.Change == nil) && (a.Change == nil || *a.Change == *b.Change)
		return a.Label == b.Label && a.Value == b.Value && a.Highlight == b.Highlight &&
			slices.Equal(a.Tooltip, b.Tooltip) && sameChange
	}
	if !slices.EqualFunc(got, want, equal) {
		t.Errorf("completionChartItems() = %v, want %v", got, want)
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

// topRatedRow returns a row of the year query for the game with igdbID and title, with the rating of the user game and
// the finish date of the playthrough.
func topRatedRow(igdbID int64, title string, rating *int64, finished *time.Time) dbgen.ListPlaythroughsInPeriodRow {
	return dbgen.ListPlaythroughsInPeriodRow{
		Playthrough: dbgen.Playthrough{FinishedAt: finished},
		Game:        dbgen.Game{ID: igdbID, IgdbID: igdbID, Title: title},
		Rating:      rating,
	}
}

// TestTopRatedGames checks the order, the limit, one entry per game, finish dates after the year, the title as
// tie-break, and games without a rating.
func TestTopRatedGames(t *testing.T) {
	t.Parallel()
	date := func(y int, m time.Month, d int) *time.Time {
		return new(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
	}
	type rank struct {
		IgdbID int64
		Rank   int
	}
	tests := []struct {
		name string
		rows []dbgen.ListPlaythroughsInPeriodRow
		want []rank
	}{
		{
			name: "order and limit",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				topRatedRow(1, "A", new(int64(8)), date(2026, 5, 1)),
				topRatedRow(1, "A", new(int64(8)), date(2026, 9, 1)),
				topRatedRow(2, "B", new(int64(10)), date(2026, 2, 1)),
				topRatedRow(3, "C", new(int64(8)), date(2026, 7, 1)),
				topRatedRow(4, "D", new(int64(8)), nil),
				topRatedRow(5, "E", nil, date(2026, 3, 1)),
			},
			want: []rank{{2, 1}, {1, 2}, {3, 3}},
		},
		{
			name: "finish after the year counts as none",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				topRatedRow(6, "Mario", new(int64(6)), date(2027, 1, 5)),
				topRatedRow(7, "Astro", new(int64(6)), nil),
				topRatedRow(8, "Zelda", new(int64(6)), date(2026, 1, 10)),
			},
			want: []rank{{8, 1}, {7, 2}, {6, 3}},
		},
		{
			name: "title breaks a tie",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				topRatedRow(9, "Zelda", new(int64(6)), nil),
				topRatedRow(10, "Astro", new(int64(6)), nil),
			},
			want: []rank{{10, 1}, {9, 2}},
		},
		{
			name: "fewer than 3",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				topRatedRow(11, "Solo", new(int64(4)), date(2026, 1, 1)),
			},
			want: []rank{{11, 1}},
		},
		{
			name: "no rated games",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				topRatedRow(12, "None", nil, date(2026, 1, 1)),
			},
			want: []rank{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games := topRatedGames(tt.rows, 2026)
			got := make([]rank, 0, len(games))
			for _, g := range games {
				got = append(got, rank{g.Game.IgdbID, g.Rank})
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("topRatedGames() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestTopRatedGamesLastFinishedAt checks that a game with several playthroughs keeps its latest finish date in the
// year.
func TestTopRatedGamesLastFinishedAt(t *testing.T) {
	t.Parallel()
	rows := []dbgen.ListPlaythroughsInPeriodRow{
		topRatedRow(1, "A", new(int64(8)), new(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))),
		topRatedRow(1, "A", new(int64(8)), new(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC))),
		topRatedRow(1, "A", new(int64(8)), new(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))),
	}
	games := topRatedGames(rows, 2026)
	if len(games) != 1 {
		t.Fatalf("len(topRatedGames()) = %d, want %d", len(games), 1)
	}
	want := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	if got := games[0].LastFinishedAt; got == nil || !got.Equal(want) {
		t.Errorf("topRatedGames()[0].LastFinishedAt = %v, want %v", got, want)
	}
}

// TestYearFinishTimes checks which playthroughs count for the time to finish, the rounding of the average, the ties
// for the longest and the shortest, and a year without completions.
func TestYearFinishTimes(t *testing.T) {
	t.Parallel()
	type side struct {
		Label string
		Days  int
	}
	witcher := timelineTestRow(t, "Witcher", nil, "completed", "2026-01-01", "2026-04-21", "")
	celeste := timelineTestRow(t, "Celeste", nil, "completed", "2026-03-05", "2026-03-05", "")
	hades := timelineTestRow(t, "Hades", nil, "completed", "2025-12-20", "2026-01-10", "")
	balatro := timelineTestRow(t, "Balatro", nil, "retired", "2026-02-01", "2026-03-01", "")
	ori := timelineTestRow(t, "Ori", nil, "completed", "", "2026-06-01", "")
	late := timelineTestRow(t, "Late", nil, "completed", "2026-12-20", "2027-01-05", "")

	tests := []struct {
		name         string
		rows         []dbgen.ListPlaythroughsInPeriodRow
		wantOK       bool
		wantAverage  int
		wantLongest  side
		wantShortest side
	}{
		{
			name:         "mixed",
			rows:         []dbgen.ListPlaythroughsInPeriodRow{witcher, celeste, hades, balatro, ori, late},
			wantOK:       true,
			wantAverage:  45,
			wantLongest:  side{"Witcher", 111},
			wantShortest: side{"Celeste", 1},
		},
		{
			name: "tie on days",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				timelineTestRow(t, "Astro", nil, "completed", "2026-02-01", "2026-02-10", ""),
				timelineTestRow(t, "Zelda", nil, "completed", "2026-01-01", "2026-01-10", ""),
			},
			wantOK:       true,
			wantAverage:  10,
			wantLongest:  side{"Zelda", 10},
			wantShortest: side{"Zelda", 10},
		},
		{
			name: "tie on days and finish",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				timelineTestRow(t, "Zelda", nil, "completed", "2026-03-01", "2026-03-04", ""),
				timelineTestRow(t, "Astro", nil, "completed", "2026-03-01", "2026-03-04", ""),
			},
			wantOK:       true,
			wantAverage:  4,
			wantLongest:  side{"Astro", 4},
			wantShortest: side{"Astro", 4},
		},
		{
			name: "average rounds half up",
			rows: []dbgen.ListPlaythroughsInPeriodRow{
				timelineTestRow(t, "Two", nil, "completed", "2026-01-01", "2026-01-02", ""),
				timelineTestRow(t, "Three", nil, "completed", "2026-02-01", "2026-02-03", ""),
			},
			wantOK:       true,
			wantAverage:  3,
			wantLongest:  side{"Three", 3},
			wantShortest: side{"Two", 2},
		},
		{
			name:   "none",
			rows:   []dbgen.ListPlaythroughsInPeriodRow{balatro},
			wantOK: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := yearFinishTimes(tt.rows, 2026)
			if ok != tt.wantOK {
				t.Fatalf("yearFinishTimes() ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if got.AverageDays != tt.wantAverage {
				t.Errorf("yearFinishTimes().AverageDays = %d, want %d", got.AverageDays, tt.wantAverage)
			}
			if longest := (side{got.Longest.Label, got.Longest.Days}); longest != tt.wantLongest {
				t.Errorf("yearFinishTimes().Longest = %v, want %v", longest, tt.wantLongest)
			}
			if shortest := (side{got.Shortest.Label, got.Shortest.Days}); shortest != tt.wantShortest {
				t.Errorf("yearFinishTimes().Shortest = %v, want %v", shortest, tt.wantShortest)
			}
		})
	}
}

// TestPlaythroughLabel checks the label of a playthrough with and without a name.
func TestPlaythroughLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		title string
		name  *string
		want  string
	}{
		{"Hades", nil, "Hades"},
		{"The Witcher 3", new("Replay"), "The Witcher 3 (Replay)"},
	}
	for _, tt := range tests {
		if got := playthroughLabel(tt.title, tt.name); got != tt.want {
			t.Errorf("playthroughLabel(%q) = %q, want %q", tt.title, got, tt.want)
		}
	}
}

// TestDaysInclusive checks that the first and the last day both count, also across a leap day.
func TestDaysInclusive(t *testing.T) {
	t.Parallel()
	tests := []struct {
		start, end string
		want       int
	}{
		{"2026-03-01", "2026-03-01", 1},
		{"2026-03-01", "2026-03-02", 2},
		{"2025-11-10", "2026-05-12", 184},
		{"2028-02-28", "2028-03-01", 3},
	}
	for _, tt := range tests {
		got := daysInclusive(timelineDate(t, tt.start), timelineDate(t, tt.end))
		if got != tt.want {
			t.Errorf("daysInclusive(%s, %s) = %d, want %d", tt.start, tt.end, got, tt.want)
		}
	}
}

// timelineTestRow returns a row of ListPlaythroughsInPeriod for the timeline tests. An empty date or platform means
// none.
func timelineTestRow(
	t *testing.T, title string, name *string, outcome, started, finished, platform string,
) dbgen.ListPlaythroughsInPeriodRow {
	t.Helper()
	row := dbgen.ListPlaythroughsInPeriodRow{
		Playthrough: dbgen.Playthrough{Name: name, Outcome: outcome},
		Game:        dbgen.Game{Title: title},
	}
	if started != "" {
		row.Playthrough.StartedAt = new(timelineDate(t, started))
	}
	if finished != "" {
		row.Playthrough.FinishedAt = new(timelineDate(t, finished))
	}
	if platform != "" {
		row.PlatformName = new(platform)
	}
	return row
}

// TestTimelineItems checks the dates, the diamonds and the tooltips of each kind of playthrough, and their order.
func TestTimelineItems(t *testing.T) {
	t.Parallel()
	rows := []dbgen.ListPlaythroughsInPeriodRow{
		timelineTestRow(t, "Hades II", nil, "playing", "2026-10-20", "", ""),
		timelineTestRow(t, "Balatro", nil, "retired", "2026-05-01", "", ""),
		timelineTestRow(t, "Witcher", new("Replay"), "completed", "2025-11-10", "2026-05-12", "PC"),
		timelineTestRow(t, "Celeste", nil, "completed", "", "2026-02-02", ""),
		timelineTestRow(t, "Outer Wilds", nil, "playing", "2026-12-20", "", ""),
	}
	want := []struct {
		label   string
		start   string
		end     string
		marker  bool
		tooltip []string
	}{
		{"Witcher (Replay)", "2025-11-10", "2026-05-12", false,
			[]string{"Witcher (Replay)", "10 Nov 2025 to 12 May 2026", "Completed · 184 days", "PC"}},
		{"Celeste", "2026-02-02", "", true, []string{"Celeste", "Finished 2 Feb 2026", "Completed"}},
		{"Balatro", "2026-05-01", "", true, []string{"Balatro", "Started 1 May 2026", "Retired"}},
		{"Hades II", "2026-10-20", "2026-12-14", false,
			[]string{"Hades II", "Since 20 Oct 2026", "In progress · 56 days so far"}},
		{"Outer Wilds", "2026-12-20", "", true, []string{"Outer Wilds", "Started 20 Dec 2026", "In progress"}},
	}

	items := timelineItems(rows, timelineDate(t, "2026-12-14"))
	if len(items) != len(want) {
		t.Fatalf("timelineItems() has %d items, want %d", len(items), len(want))
	}
	for i, w := range want {
		item := items[i]
		wantEnd := time.Time{}
		if w.end != "" {
			wantEnd = timelineDate(t, w.end)
		}
		if item.Label != w.label || !item.Start.Equal(timelineDate(t, w.start)) || !item.End.Equal(wantEnd) ||
			item.Marker != w.marker {
			t.Errorf("timelineItems() item %d = %q %s %s %v, want %q %s %s %v", i,
				item.Label, item.Start.Format(time.DateOnly), item.End.Format(time.DateOnly), item.Marker,
				w.label, w.start, w.end, w.marker)
		}
		if !slices.Equal(item.Tooltip, w.tooltip) {
			t.Errorf("timelineItems() item %d tooltip = %q, want %q", i, item.Tooltip, w.tooltip)
		}
	}
}

// TestTimelineItemsOrder checks that playthroughs with the same start date are ordered by label.
func TestTimelineItemsOrder(t *testing.T) {
	t.Parallel()
	rows := []dbgen.ListPlaythroughsInPeriodRow{
		timelineTestRow(t, "Zelda", nil, "completed", "2026-03-01", "2026-03-05", ""),
		timelineTestRow(t, "Astro", nil, "completed", "2026-03-01", "2026-03-02", ""),
	}
	items := timelineItems(rows, timelineDate(t, "2026-12-14"))
	got := []string{items[0].Label, items[1].Label}
	if want := []string{"Astro", "Zelda"}; !slices.Equal(got, want) {
		t.Errorf("timelineItems() labels = %q, want %q", got, want)
	}
}

// TestTimelineOutcomes checks that the legend lists each outcome once, in display order.
func TestTimelineOutcomes(t *testing.T) {
	t.Parallel()
	items := []timelineItem{
		{Outcome: database.PlaythroughOutcomeCompleted},
		{Outcome: database.PlaythroughOutcomePlaying},
		{Outcome: database.PlaythroughOutcomeCompleted},
	}
	want := []database.PlaythroughOutcome{database.PlaythroughOutcomePlaying, database.PlaythroughOutcomeCompleted}
	if got := timelineOutcomes(items); !slices.Equal(got, want) {
		t.Errorf("timelineOutcomes() = %v, want %v", got, want)
	}
}

// TestMonthCounts checks that monthCounts counts only the completed playthroughs with a finish date in the year, at the
// month of the finish date.
func TestMonthCounts(t *testing.T) {
	t.Parallel()
	rows := []dbgen.ListPlaythroughsInPeriodRow{
		timelineTestRow(t, "A", nil, "completed", "", "2026-03-05", ""),
		timelineTestRow(t, "B", nil, "completed", "", "2026-03-20", ""),
		timelineTestRow(t, "C", nil, "completed", "", "2026-12-31", ""),
		timelineTestRow(t, "D", nil, "completed", "", "2025-12-31", ""),
		timelineTestRow(t, "E", nil, "retired", "", "2026-03-01", ""),
		timelineTestRow(t, "F", nil, "playing", "2026-03-01", "", ""),
	}
	want := [12]int{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	if got := monthCounts(rows, 2026); got != want {
		t.Errorf("monthCounts() = %v, want %v", got, want)
	}
}

// TestMonthChartItems checks that every month has an item, and that only the months with the most completions are
// highlighted, or none when no month has a completion.
func TestMonthChartItems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		counts          [12]int
		wantHighlighted []string
	}{
		{"one busiest", [12]int{2: 2, 6: 1}, []string{"Mar"}},
		{"tie", [12]int{2: 2, 6: 2}, []string{"Mar", "Jul"}},
		{"all zero", [12]int{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var highlighted []string
			for _, item := range monthChartItems(tt.counts, 2026) {
				if item.Highlight {
					highlighted = append(highlighted, item.Label)
				}
			}
			if !slices.Equal(highlighted, tt.wantHighlighted) {
				t.Errorf("monthChartItems() highlighted = %q, want %q", highlighted, tt.wantHighlighted)
			}
		})
	}

	items := monthChartItems([12]int{2: 2, 6: 1}, 2026)
	if len(items) != 12 {
		t.Fatalf("monthChartItems() has %d items, want 12", len(items))
	}
	march, july := items[2], items[6]
	if march.Label != "Mar" || march.Value != 2 {
		t.Errorf("monthChartItems() item 2 = %q, %d, want \"Mar\", 2", march.Label, march.Value)
	}
	if want := []string{"March 2026", "2 playthroughs completed"}; !slices.Equal(march.Tooltip, want) {
		t.Errorf("monthChartItems() item 2 tooltip = %q, want %q", march.Tooltip, want)
	}
	if want := []string{"July 2026", "1 playthrough completed"}; !slices.Equal(july.Tooltip, want) {
		t.Errorf("monthChartItems() item 6 tooltip = %q, want %q", july.Tooltip, want)
	}
}

// TestOutcomeCounts checks that outcomeCounts counts each playthrough once by its outcome, and counts a playthrough
// that finished after the year as in progress.
func TestOutcomeCounts(t *testing.T) {
	t.Parallel()
	rows := []dbgen.ListPlaythroughsInPeriodRow{
		timelineTestRow(t, "A", nil, "playing", "2026-10-01", "", ""),
		timelineTestRow(t, "B", nil, "completed", "2026-01-01", "2026-02-01", ""),
		timelineTestRow(t, "C", nil, "completed", "2026-12-20", "2027-01-05", ""),
		timelineTestRow(t, "D", nil, "retired", "2026-05-01", "", ""),
		timelineTestRow(t, "E", nil, "abandoned", "2026-06-01", "2026-07-01", ""),
		timelineTestRow(t, "F", nil, "completed", "", "2026-04-01", ""),
	}
	want := map[database.PlaythroughOutcome]int{
		database.PlaythroughOutcomePlaying:   2,
		database.PlaythroughOutcomeCompleted: 2,
		database.PlaythroughOutcomeRetired:   1,
		database.PlaythroughOutcomeAbandoned: 1,
	}
	if got := outcomeCounts(rows, 2026); !maps.Equal(got, want) {
		t.Errorf("outcomeCounts() = %v, want %v", got, want)
	}
}

// TestOutcomeChartItems checks that every outcome has a row in display order, also with the count 0.
func TestOutcomeChartItems(t *testing.T) {
	t.Parallel()
	want := []barChartItem{
		{Label: "In progress", Value: 0, Outcome: "playing", Tooltip: []string{"In progress", "0 playthroughs"}},
		{Label: "Completed", Value: 3, Outcome: "completed", Tooltip: []string{"Completed", "3 playthroughs"}},
		{Label: "Retired", Value: 1, Outcome: "retired", Tooltip: []string{"Retired", "1 playthrough"}},
		{Label: "Abandoned", Value: 0, Outcome: "abandoned", Tooltip: []string{"Abandoned", "0 playthroughs"}},
	}
	got := outcomeChartItems(map[database.PlaythroughOutcome]int{
		database.PlaythroughOutcomeCompleted: 3,
		database.PlaythroughOutcomeRetired:   1,
	})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outcomeChartItems() = %+v, want %+v", got, want)
	}
}

// TestSortCategoryCounts checks that the largest count comes first and that equal counts are sorted by name. It repeats
// the call, because the order of a map differs per loop.
func TestSortCategoryCounts(t *testing.T) {
	t.Parallel()
	counts := map[string]int{"PC": 3, "Switch": 5, "Xbox": 3}
	want := []categoryCount{{"Switch", 5}, {"PC", 3}, {"Xbox", 3}}
	for range 50 {
		if got := sortCategoryCounts(counts); !slices.Equal(got, want) {
			t.Fatalf("sortCategoryCounts() = %v, want %v", got, want)
		}
	}
}

// TestPlatformCounts checks that platformCounts counts the playthroughs per platform, and apart from them the
// playthroughs without a platform.
func TestPlatformCounts(t *testing.T) {
	t.Parallel()
	rows := []dbgen.ListPlaythroughsInPeriodRow{
		{PlatformName: new("PC")},
		{PlatformName: new("PC")},
		{PlatformName: new("Switch")},
		{},
	}
	want := []categoryCount{{"PC", 2}, {"Switch", 1}}
	got, unknown := platformCounts(rows)
	if !slices.Equal(got, want) || unknown != 1 {
		t.Errorf("platformCounts() = %v, %d, want %v, 1", got, unknown, want)
	}
}

// TestGenreCounts checks that a playthrough counts once for each genre of its game, and that a game without a genre
// counts apart from them.
func TestGenreCounts(t *testing.T) {
	t.Parallel()
	genres := map[int64][]string{1: {"Adventure", "RPG"}, 2: {"Adventure"}}
	rows := []dbgen.ListPlaythroughsInPeriodRow{
		{Game: dbgen.Game{ID: 1}},
		{Game: dbgen.Game{ID: 1}},
		{Game: dbgen.Game{ID: 2}},
		{Game: dbgen.Game{ID: 3}},
	}
	want := []categoryCount{{"Adventure", 3}, {"RPG", 2}}
	got, unknown := genreCounts(rows, genres)
	if !slices.Equal(got, want) || unknown != 1 {
		t.Errorf("genreCounts() = %v, %d, want %v, 1", got, unknown, want)
	}
}

// TestSplitChartItems checks the rows of a platform or genre chart: the known names, then "Other" for the names after
// the first 8, then the unknown row.
func TestSplitChartItems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		counts  []categoryCount
		unknown int
		want    []barChartItem
	}{
		{
			name:   "short",
			counts: []categoryCount{{"A", 3}, {"B", 1}},
			want: []barChartItem{
				{Label: "A", Value: 3, Tooltip: []string{"A", "3 playthroughs"}},
				{Label: "B", Value: 1, Tooltip: []string{"B", "1 playthrough"}},
			},
		},
		{
			name:    "with unknown",
			counts:  []categoryCount{{"A", 3}},
			unknown: 2,
			want: []barChartItem{
				{Label: "A", Value: 3, Tooltip: []string{"A", "3 playthroughs"}},
				{Label: "Unknown platform", Value: 2, Muted: true, Tooltip: []string{"Unknown platform", "2 playthroughs"}},
			},
		},
		{
			name: "more than 8",
			counts: []categoryCount{
				{"a", 10}, {"b", 9}, {"c", 8}, {"d", 7}, {"e", 6}, {"f", 5}, {"g", 4}, {"h", 3}, {"i", 2}, {"j", 1},
			},
			unknown: 1,
			want: []barChartItem{
				{Label: "a", Value: 10, Tooltip: []string{"a", "10 playthroughs"}},
				{Label: "b", Value: 9, Tooltip: []string{"b", "9 playthroughs"}},
				{Label: "c", Value: 8, Tooltip: []string{"c", "8 playthroughs"}},
				{Label: "d", Value: 7, Tooltip: []string{"d", "7 playthroughs"}},
				{Label: "e", Value: 6, Tooltip: []string{"e", "6 playthroughs"}},
				{Label: "f", Value: 5, Tooltip: []string{"f", "5 playthroughs"}},
				{Label: "g", Value: 4, Tooltip: []string{"g", "4 playthroughs"}},
				{Label: "h", Value: 3, Tooltip: []string{"h", "3 playthroughs"}},
				{Label: "Other", Value: 3, Muted: true, Tooltip: []string{"Other", "3 playthroughs", "2 more platforms"}},
				{Label: "Unknown platform", Value: 1, Muted: true, Tooltip: []string{"Unknown platform", "1 playthrough"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitChartItems(tt.counts, tt.unknown, "Unknown platform", "more platform", "more platforms")
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("splitChartItems() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
