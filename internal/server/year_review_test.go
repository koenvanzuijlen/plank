package server

import (
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestParseYear checks which path values parseYear accepts as a year.
func TestParseYear(t *testing.T) {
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
