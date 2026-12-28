package server

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// newYearReviewTestServer returns a signed-in test server whose clock is fixed at 14 December 2026, 12:00 UTC. The
// date is in 2026 in every time zone.
func newYearReviewTestServer(t *testing.T) *Server {
	t.Helper()
	server := newTestServer(t)
	server.now = func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }
	return server
}

// TestHandleYearReviewStatus checks the status of the year in review for valid, future and invalid years.
func TestHandleYearReviewStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path string
		want int
	}{
		{"/stats/2026", http.StatusOK},
		{"/stats/2025", http.StatusOK},
		{"/stats/2027", http.StatusNotFound},
		{"/stats/abcd", http.StatusNotFound},
		{"/stats/0999", http.StatusNotFound},
		{"/stats/20266", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			server := newYearReviewTestServer(t)
			w := httptest.NewRecorder()
			server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if w.Code != tt.want {
				t.Errorf("GET %s status = %d, want %d", tt.path, w.Code, tt.want)
			}
		})
	}
}

// TestHandleYearReviewNumbers checks the stat tiles after one game is added and one playthrough is completed, that a
// playthrough in progress does not count as completed, and the message of a year without data.
func TestHandleYearReviewNumbers(t *testing.T) {
	t.Parallel()
	server := newYearReviewTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	w := getPage(t, server, "/stats/2026")
	assertBodyContains(t, w,
		`<span class="stat__value">0</span> <span class="stat__label text-muted">Playthroughs completed</span>`)

	path := fmt.Sprintf("/games/1942/playthroughs/%d/outcome", playthroughID)
	if w := postForm(t, server, path, "outcome=completed"); w.Code != http.StatusSeeOther {
		t.Fatalf("POST %s status = %d, want %d", path, w.Code, http.StatusSeeOther)
	}

	w = getPage(t, server, "/stats/2026")
	for _, label := range []string{
		"Playthrough completed",
		"Total playthrough",
		"Game added to your library or wishlist",
	} {
		assertBodyContains(t, w,
			`<span class="stat__value">1</span> <span class="stat__label text-muted">`+label+`</span>`)
	}

	w = getPage(t, server, "/stats/2025")
	assertBodyContains(t, w, "No data for 2025.")
	assertBodyNotContains(t, w, `class="stat-list"`)
}

// TestHandleYearReviewCompletionsChart checks the chart and the tile comparison after one completion in each of 2024,
// 2025 and 2026. The tile of 2026 compares with 2025, not with the first year. The first bar, 2024, has no comparison,
// and 2023 has no data and no chart.
func TestHandleYearReviewCompletionsChart(t *testing.T) {
	t.Parallel()
	server := newYearReviewTestServer(t)
	for i, year := range []int{2024, 2025, 2026} {
		server.now = func() time.Time { return time.Date(year, 6, 1, 12, 0, 0, 0, time.UTC) }
		if i == 0 {
			startTestPlaythrough(t, server, "", "")
		} else if w := postForm(t, server, "/games/1942/playthroughs", "name=&platform="); w.Code != http.StatusSeeOther {
			t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
		}
		completeTestPlaythrough(t, server, playingTestPlaythrough(t, server))
	}
	server.now = func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }

	tests := []struct {
		path       string
		contains   []string
		notContain []string
	}{
		{"/stats/2026", []string{`aria-label="2026, 1 playthrough completed, Same as 2025"`}, nil},
		{"/stats/2024", []string{`aria-label="2024, 1 playthrough completed"`}, []string{"from 2023", "Same as 2023"}},
		{"/stats/2023", []string{"No data for 2023."}, []string{`class="chart"`}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, server, tt.path)
			for _, want := range tt.contains {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.notContain {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}

	tile := `<span class="stat__label text-muted">Same as 2025</span>`
	if got := strings.Count(getPage(t, server, "/stats/2026").Body.String(), tile); got != 1 {
		t.Errorf("GET /stats/2026 has %d tiles with %s, want 1", got, tile)
	}
}

// TestHandleYearReviewTopRated checks that the section "Highest rated" shows a rated game with a playthrough in the
// year, and does not show without a rating.
func TestHandleYearReviewTopRated(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		rating     string
		contains   []string
		notContain []string
	}{
		{"rated", "8", []string{`class="top-rated"`, `href="/games/1942"`, `aria-label="4 out of 5"`}, nil},
		{"not rated", "", nil, []string{`class="top-rated"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newYearReviewTestServer(t)
			startTestPlaythrough(t, server, "", "")
			if w := postForm(t, server, "/games/1942/details", "status=playing&rating="+tt.rating); w.Code != http.StatusSeeOther {
				t.Fatalf("POST /games/1942/details status = %d, want %d", w.Code, http.StatusSeeOther)
			}

			w := getPage(t, server, "/stats/2026")
			for _, want := range tt.contains {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.notContain {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// playingTestPlaythrough returns the ID of the playthrough of The Witcher 3 (1942) with the outcome playing. It fails
// the test if there is none.
func playingTestPlaythrough(t *testing.T, server *Server) int64 {
	t.Helper()
	for _, row := range getTestGame(t, server).Playthroughs {
		if row.Playthrough.Outcome == "playing" {
			return row.Playthrough.ID
		}
	}
	t.Fatal("no playthrough with the outcome playing")
	return 0
}

// completeTestPlaythrough sets the outcome of the playthrough with playthroughID of The Witcher 3 (1942) to completed.
// It fails the test if the response is not a redirect.
func completeTestPlaythrough(t *testing.T, server *Server, playthroughID int64) {
	t.Helper()
	path := fmt.Sprintf("/games/1942/playthroughs/%d/outcome", playthroughID)
	if w := postForm(t, server, path, "outcome=completed"); w.Code != http.StatusSeeOther {
		t.Fatalf("POST %s status = %d, want %d", path, w.Code, http.StatusSeeOther)
	}
}

// TestNewYearReviewPage checks which links and sections the page has on 14 December 2026: for a year without data, for
// the first year, for a playthrough in progress, for a completed playthrough, and for an added game.
func TestNewYearReviewPage(t *testing.T) {
	t.Parallel()
	inProgress := yearReviewData{
		Playthroughs: []database.YearPlaythrough{timelineTestRow(t, "Hades II", nil, "playing", "2026-12-01", "", "")},
	}
	completed := yearReviewData{
		Playthroughs: []database.YearPlaythrough{
			timelineTestRow(t, "Celeste", nil, "completed", "2026-03-01", "2026-03-05", ""),
		},
		CompletionDates: []time.Time{timelineDate(t, "2026-03-05")},
	}
	type summary struct {
		PreviousURL, NextURL                                string
		Empty, HasPlaythroughs, HasMonthsChart, HasFinishes bool
	}
	tests := []struct {
		name string
		data yearReviewData
		year int
		want summary
	}{
		{
			"past year without data", yearReviewData{}, 2025,
			summary{PreviousURL: "/stats/2024", NextURL: "/stats/2026", Empty: true},
		},
		{"current year without data", yearReviewData{}, 2026, summary{PreviousURL: "/stats/2025", Empty: true}},
		{"first year", yearReviewData{}, 1000, summary{NextURL: "/stats/1001", Empty: true}},
		{"in progress", inProgress, 2026, summary{PreviousURL: "/stats/2025", HasPlaythroughs: true}},
		{
			"completed", completed, 2026,
			summary{PreviousURL: "/stats/2025", HasPlaythroughs: true, HasMonthsChart: true, HasFinishes: true},
		},
		{"only an added game", yearReviewData{GamesAdded: 1}, 2026, summary{PreviousURL: "/stats/2025"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := newYearReviewPage(tt.data, tt.year, timelineDate(t, "2026-12-14"))
			got := summary{
				PreviousURL:     page.PreviousURL,
				NextURL:         page.NextURL,
				Empty:           page.Empty,
				HasPlaythroughs: page.HasPlaythroughs,
				HasMonthsChart:  page.MonthsChart != nil,
				HasFinishes:     page.FinishTimes != nil,
			}
			if got != tt.want {
				t.Errorf("newYearReviewPage() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestHandleYearReviewPager checks that the pager links to the previous and the next year. The attribute rel separates
// the links of the pager from the link "Stats" in the menu.
func TestHandleYearReviewPager(t *testing.T) {
	t.Parallel()
	w := getPage(t, newYearReviewTestServer(t), "/stats/2025")
	assertBodyContains(t, w, `href="/stats/2024" rel="prev"`)
	assertBodyContains(t, w, `href="/stats/2026" rel="next"`)
}

// TestCurrentYearFollowsUserTimeZone checks that the current year is the year in the time zone of the user: at
// 23:30 UTC on 31 December 2026, it is already 2027 in Amsterdam. A game added and a playthrough started at that time
// count in 2027, and today is 1 January 2027.
func TestCurrentYearFollowsUserTimeZone(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.now = func() time.Time { return time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC) }
	timeZone := "Europe/Amsterdam"
	if err := server.store.SetUserTimeZone(t.Context(), testUserID, &timeZone); err != nil {
		t.Fatalf("SetUserTimeZone() failed: %v", err)
	}
	startTestPlaythrough(t, server, "", "")

	w := getPage(t, server, "/stats/2027")
	assertBodyContains(t, w, `href="/stats/2027"`)
	assertBodyContains(t, w, `Since 1 Jan 2027`)
	assertBodyContains(t, w,
		`<span class="stat__value">1</span> <span class="stat__label text-muted">Game added to your library or wishlist</span>`)
}

// TestHandleYearReviewTimeline checks that the year in review shows a playthrough in progress in the timeline, with its
// legend and the line for today, and that a year without data has no timeline.
func TestHandleYearReviewTimeline(t *testing.T) {
	t.Parallel()
	server := newYearReviewTestServer(t)
	startTestPlaythrough(t, server, "", "")

	w := getPage(t, server, "/stats/2026")
	for _, want := range []string{
		`Since 14 Dec 2026`,
		`In progress · 1 day so far`,
		`outcome-color--playing`,
		`class="chart__today"`,
		`aria-hidden="true"></span> In progress</li>`,
	} {
		assertBodyContains(t, w, want)
	}

	w = getPage(t, server, "/stats/2025")
	assertBodyNotContains(t, w, `class="chart-legend`)
}

// TestHandleYearReviewFinishTimes checks that the year in review shows the section "Time to finish in days" with links
// to the game after a completed playthrough, and does not show the section for a playthrough in progress.
func TestHandleYearReviewFinishTimes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		complete   bool
		contains   []string
		notContain []string
	}{
		{
			name:     "completed",
			complete: true,
			contains: []string{
				`<h2>Time to finish in days</h2>`,
				`Longest: <a href="/games/1942">`,
				`Shortest: <a href="/games/1942">`,
			},
		},
		{name: "in progress", complete: false, notContain: []string{`Time to finish`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newYearReviewTestServer(t)
			startTestPlaythrough(t, server, "", "")
			if tt.complete {
				completeTestPlaythrough(t, server, playingTestPlaythrough(t, server))
			}

			w := getPage(t, server, "/stats/2026")
			for _, want := range tt.contains {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.notContain {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// TestHandleYearReviewMonthsAndOutcomes checks that the year in review shows the completions per month and the outcomes
// after a completed playthrough, only the outcomes for a playthrough in progress, and neither in a year without data.
func TestHandleYearReviewMonthsAndOutcomes(t *testing.T) {
	t.Parallel()
	server := newYearReviewTestServer(t)
	startTestPlaythrough(t, server, "", "")

	w := getPage(t, server, "/stats/2026")
	assertBodyContains(t, w, `<h2>Outcomes</h2>`)
	assertBodyContains(t, w, `aria-label="In progress, 1 playthrough"`)
	assertBodyNotContains(t, w, `Completions per month`)

	completeTestPlaythrough(t, server, playingTestPlaythrough(t, server))
	w = getPage(t, server, "/stats/2026")
	for _, want := range []string{
		`<h2>Completions per month</h2>`,
		`aria-label="December 2026, 1 playthrough completed"`,
		`<h2>Outcomes</h2>`,
		`aria-label="Completed, 1 playthrough"`,
		`aria-label="Abandoned, 0 playthroughs"`,
	} {
		assertBodyContains(t, w, want)
	}

	w = getPage(t, server, "/stats/2025")
	assertBodyNotContains(t, w, `class="column-pair"`)
}

// TestHandleYearReviewPlatformsAndGenres checks that the year in review shows the platform of a playthrough and each
// genre of its game.
func TestHandleYearReviewPlatformsAndGenres(t *testing.T) {
	t.Parallel()
	server := newYearReviewTestServer(t)
	startTestPlaythrough(t, server, "", "6")

	w := getPage(t, server, "/stats/2026")
	for _, want := range []string{
		`<h2>Platforms</h2>`,
		`aria-label="PC (Microsoft Windows), 1 playthrough"`,
		`<h2>Genres</h2>`,
		`aria-label="Adventure, 1 playthrough"`,
		`aria-label="Role-playing (RPG), 1 playthrough"`,
	} {
		assertBodyContains(t, w, want)
	}
}

// TestHandleYearReviewUnknownPlatformAndGenre checks the rows for a playthrough without a platform and a game without a
// genre.
func TestHandleYearReviewUnknownPlatformAndGenre(t *testing.T) {
	t.Parallel()
	server := newYearReviewTestServer(t)
	game := loadIGDBGames(t, "game_by_id.json")[0]
	game.Genres = nil
	server.igdbClient = &fakeIGDB{game: game}
	for _, path := range []string{"/games/1942/library", "/games/1942/playthroughs"} {
		if w := postForm(t, server, path, ""); w.Code != http.StatusSeeOther {
			t.Fatalf("POST %s status = %d, want %d", path, w.Code, http.StatusSeeOther)
		}
	}

	w := getPage(t, server, "/stats/2026")
	assertBodyContains(t, w, `aria-label="Unknown platform, 1 playthrough"`)
	assertBodyContains(t, w, `aria-label="No genre, 1 playthrough"`)
}

// TestHandleYearReviewSections checks the order of the sections and the number of chart cards in 2026: with a completion
// in the year, without any completion, and with a completion only in the year before.
func TestHandleYearReviewSections(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		completedIn  int // 0 means no completed playthrough
		startNew     bool
		wantHeadings []string
		wantCards    int
	}{
		{
			name:        "completed in the year",
			completedIn: 2026,
			wantHeadings: []string{
				"Playthroughs completed per year", "Completions per month", "Timeline", "Time to finish in days", "Outcomes",
				"Platforms", "Genres",
			},
			wantCards: 6,
		},
		{
			name:         "in progress",
			wantHeadings: []string{"Timeline", "Outcomes", "Platforms", "Genres"},
			wantCards:    4,
		},
		{
			name:         "completed in the year before, a new one in progress",
			completedIn:  2025,
			startNew:     true,
			wantHeadings: []string{"Playthroughs completed per year", "Timeline", "Outcomes", "Platforms", "Genres"},
			wantCards:    5,
		},
	}
	heading := regexp.MustCompile(`<h2>([^<]*)</h2>`)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newYearReviewTestServer(t)
			now := server.now
			if tt.completedIn != 0 {
				server.now = func() time.Time { return time.Date(tt.completedIn, 6, 1, 12, 0, 0, 0, time.UTC) }
			}
			startTestPlaythrough(t, server, "", "")
			if tt.completedIn != 0 {
				completeTestPlaythrough(t, server, playingTestPlaythrough(t, server))
			}
			server.now = now
			if tt.startNew {
				if w := postForm(t, server, "/games/1942/playthroughs", "name=&platform="); w.Code != http.StatusSeeOther {
					t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
				}
			}

			body := getPage(t, server, "/stats/2026").Body.String()
			var headings []string
			for _, match := range heading.FindAllStringSubmatch(body, -1) {
				headings = append(headings, match[1])
			}
			if !slices.Equal(headings, tt.wantHeadings) {
				t.Errorf("GET /stats/2026 headings = %q, want %q", headings, tt.wantHeadings)
			}
			if got := strings.Count(body, `class="card chart-card page-section"`); got != tt.wantCards {
				t.Errorf("GET /stats/2026 has %d chart cards, want %d", got, tt.wantCards)
			}
		})
	}
}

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

// TestCompletedIn checks that completedIn returns only the completed playthroughs with a finish date in the year, in the
// order of the rows.
func TestCompletedIn(t *testing.T) {
	t.Parallel()
	finished := func(y int, m time.Month, d int) *time.Time {
		return new(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
	}
	playthroughs := []dbgen.Playthrough{
		{ID: 1, Outcome: "completed", FinishedAt: finished(2026, 3, 1)},
		{ID: 2, Outcome: "completed", FinishedAt: finished(2026, 12, 31)},
		{ID: 3, Outcome: "completed", FinishedAt: finished(2025, 12, 31)},
		{ID: 4, Outcome: "completed", FinishedAt: nil},
		{ID: 5, Outcome: "retired", FinishedAt: finished(2026, 5, 1)},
		{ID: 6, Outcome: "playing", FinishedAt: nil},
		{ID: 7, Outcome: "completed", FinishedAt: finished(2027, 1, 5)},
	}
	rows := make([]database.YearPlaythrough, 0, len(playthroughs))
	for _, p := range playthroughs {
		rows = append(rows, database.YearPlaythrough{Playthrough: p})
	}

	var got []int64
	for _, row := range completedIn(rows, 2026) {
		got = append(got, row.Playthrough.ID)
	}
	if want := []int64{1, 2}; !slices.Equal(got, want) {
		t.Errorf("completedIn() IDs = %v, want %v", got, want)
	}
}

// TestStatChange checks the direction, the amount and the label of an increase, a decrease and no change.
func TestStatChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		diff          int
		wantDirection string
		wantAmount    int
		wantLabel     string
	}{
		{5, "up", 5, "Up 5 from 2024"},
		{-3, "down", 3, "Down 3 from 2024"},
		{0, "", 0, "Same as 2024"},
	}
	for _, tt := range tests {
		change := statChange{Diff: tt.diff, Previous: "2024"}
		if got := change.Direction(); got != tt.wantDirection {
			t.Errorf("statChange{%d}.Direction() = %q, want %q", tt.diff, got, tt.wantDirection)
		}
		if got := change.Amount(); got != tt.wantAmount {
			t.Errorf("statChange{%d}.Amount() = %d, want %d", tt.diff, got, tt.wantAmount)
		}
		if got := change.Label(); got != tt.wantLabel {
			t.Errorf("statChange{%d}.Label() = %q, want %q", tt.diff, got, tt.wantLabel)
		}
	}
}

// TestStatChangeTextRenders checks that an increase and a decrease render a colored trend arrow, the amount without a
// sign and the label for screen readers, and that no change renders as plain text.
func TestStatChangeTextRenders(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		diff       int
		contains   []string
		notContain []string
	}{
		{
			"increase", 5,
			[]string{
				`class="stat-change stat-change--up"`,
				`lucide-trending-up`,
				`<span class="visually-hidden">Up 5 from 2024</span>`,
				` from 2024`,
			},
			nil,
		},
		{
			"decrease", -3,
			[]string{`class="stat-change stat-change--down"`, `lucide-trending-down`, `Down 3 from 2024`},
			[]string{"−", "-3"},
		},
		{"no change", 0, []string{"Same as 2024"}, []string{"stat-change", "lucide"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := statChangeText(statChange{Diff: tt.diff, Previous: "2024"}).Render(t.Context(), &buf); err != nil {
				t.Fatalf("statChangeText() Render failed: %v", err)
			}
			html := buf.String()
			for _, want := range tt.contains {
				if !strings.Contains(html, want) {
					t.Errorf("statChangeText() output does not contain %s", want)
				}
			}
			for _, unwanted := range tt.notContain {
				if strings.Contains(html, unwanted) {
					t.Errorf("statChangeText() output contains %s", unwanted)
				}
			}
		})
	}
}

// TestCompletionChange checks the change of an increase, a decrease and no change, and that the first year and an empty
// list have no change.
func TestCompletionChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		years []yearCount
		index int
		want  *statChange
	}{
		{"increase", []yearCount{{2025, 3}, {2026, 5}}, 1, &statChange{Diff: 2, Previous: "2025"}},
		{"decrease", []yearCount{{2024, 9}, {2025, 6}}, 1, &statChange{Diff: -3, Previous: "2024"}},
		{"no change", []yearCount{{2024, 4}, {2025, 4}}, 1, &statChange{Diff: 0, Previous: "2024"}},
		{"first year", []yearCount{{2025, 3}, {2026, 5}}, 0, nil},
		{"empty list", nil, -1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := completionChange(tt.years, tt.index)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("completionChange(%v, %d) = %+v, want %+v", tt.years, tt.index, got, tt.want)
			}
		})
	}
}

// topRatedRow returns a playthrough of the year for the game with igdbID and title, with the rating of the user game
// and the finish date of the playthrough.
func topRatedRow(igdbID int64, title string, rating *int64, finished *time.Time) database.YearPlaythrough {
	return database.YearPlaythrough{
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
		rows []database.YearPlaythrough
		want []rank
	}{
		{
			name: "order and limit",
			rows: []database.YearPlaythrough{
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
			rows: []database.YearPlaythrough{
				topRatedRow(6, "Mario", new(int64(6)), date(2027, 1, 5)),
				topRatedRow(7, "Astro", new(int64(6)), nil),
				topRatedRow(8, "Zelda", new(int64(6)), date(2026, 1, 10)),
			},
			want: []rank{{8, 1}, {7, 2}, {6, 3}},
		},
		{
			name: "title breaks a tie",
			rows: []database.YearPlaythrough{
				topRatedRow(9, "Zelda", new(int64(6)), nil),
				topRatedRow(10, "Astro", new(int64(6)), nil),
			},
			want: []rank{{10, 1}, {9, 2}},
		},
		{
			name: "fewer than 3",
			rows: []database.YearPlaythrough{
				topRatedRow(11, "Solo", new(int64(4)), date(2026, 1, 1)),
			},
			want: []rank{{11, 1}},
		},
		{
			name: "no rated games",
			rows: []database.YearPlaythrough{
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
	rows := []database.YearPlaythrough{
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

// TestYearFinishTimes checks that a playthrough without a start date is left out, the rounding of the average, the ties
// for the longest and the shortest, and the nil result when no playthrough has a start date.
func TestYearFinishTimes(t *testing.T) {
	t.Parallel()
	type side struct {
		Label string
		Days  int
	}
	witcher := timelineTestRow(t, "Witcher", nil, "completed", "2026-01-01", "2026-04-21", "")
	celeste := timelineTestRow(t, "Celeste", nil, "completed", "2026-03-05", "2026-03-05", "")
	hades := timelineTestRow(t, "Hades", nil, "completed", "2025-12-20", "2026-01-10", "")
	ori := timelineTestRow(t, "Ori", nil, "completed", "", "2026-06-01", "")

	tests := []struct {
		name         string
		completed    []database.YearPlaythrough
		wantNil      bool
		wantAverage  int
		wantLongest  side
		wantShortest side
	}{
		{
			name:         "mixed",
			completed:    []database.YearPlaythrough{witcher, celeste, hades, ori},
			wantAverage:  45,
			wantLongest:  side{"Witcher", 111},
			wantShortest: side{"Celeste", 1},
		},
		{
			name: "tie on days",
			completed: []database.YearPlaythrough{
				timelineTestRow(t, "Astro", nil, "completed", "2026-02-01", "2026-02-10", ""),
				timelineTestRow(t, "Zelda", nil, "completed", "2026-01-01", "2026-01-10", ""),
			},
			wantAverage:  10,
			wantLongest:  side{"Zelda", 10},
			wantShortest: side{"Zelda", 10},
		},
		{
			name: "tie on days and finish",
			completed: []database.YearPlaythrough{
				timelineTestRow(t, "Zelda", nil, "completed", "2026-03-01", "2026-03-04", ""),
				timelineTestRow(t, "Astro", nil, "completed", "2026-03-01", "2026-03-04", ""),
			},
			wantAverage:  4,
			wantLongest:  side{"Astro", 4},
			wantShortest: side{"Astro", 4},
		},
		{
			name: "average rounds half up",
			completed: []database.YearPlaythrough{
				timelineTestRow(t, "Two", nil, "completed", "2026-01-01", "2026-01-02", ""),
				timelineTestRow(t, "Three", nil, "completed", "2026-02-01", "2026-02-03", ""),
			},
			wantAverage:  3,
			wantLongest:  side{"Three", 3},
			wantShortest: side{"Two", 2},
		},
		{
			name:      "no start date",
			completed: []database.YearPlaythrough{ori},
			wantNil:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := yearFinishTimes(tt.completed)
			if (got == nil) != tt.wantNil {
				t.Fatalf("yearFinishTimes() = %v, want nil: %v", got, tt.wantNil)
			}
			if got == nil {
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
