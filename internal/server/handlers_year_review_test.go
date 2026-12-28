package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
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
