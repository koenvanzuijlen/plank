package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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
	tests := []struct {
		path string
		want int
	}{
		{"/stats/2026", http.StatusOK},
		{"/stats/2025", http.StatusOK},
		{"/stats/2027", http.StatusNotFound},
		{"/stats/abcd", http.StatusBadRequest},
		{"/stats/0999", http.StatusBadRequest},
		{"/stats/20266", http.StatusBadRequest},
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

// TestHandleYearReviewNumbers checks the stat tiles after one game is added and one playthrough is completed, and the
// message of a year without data.
func TestHandleYearReviewNumbers(t *testing.T) {
	server := newYearReviewTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")
	path := fmt.Sprintf("/games/1942/playthroughs/%d/outcome", playthroughID)
	if w := postForm(t, server, path, "outcome=completed"); w.Code != http.StatusSeeOther {
		t.Fatalf("POST %s status = %d, want %d", path, w.Code, http.StatusSeeOther)
	}

	w := getPage(t, server, "/stats/2026")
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

// TestHandleYearReviewPager checks the links of the pager to the previous and the next year.
func TestHandleYearReviewPager(t *testing.T) {
	tests := []struct {
		path       string
		contains   []string
		notContain []string
	}{
		{"/stats/2026", []string{`href="/stats/2025"`}, []string{`href="/stats/2027"`}},
		{"/stats/2025", []string{`href="/stats/2024"`, `href="/stats/2026"`}, nil},
		{"/stats/1000", []string{`href="/stats/1001"`}, []string{`href="/stats/999"`}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, newYearReviewTestServer(t), tt.path)
			for _, want := range tt.contains {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.notContain {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// TestCurrentYearFollowsUserTimeZone checks that the current year is the year in the time zone of the user: at
// 23:30 UTC on 31 December 2026, it is already 2027 in Amsterdam.
func TestCurrentYearFollowsUserTimeZone(t *testing.T) {
	server := newTestServer(t)
	server.now = func() time.Time { return time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC) }
	timeZone := "Europe/Amsterdam"
	if err := server.store.SetUserTimeZone(t.Context(), testUserID, &timeZone); err != nil {
		t.Fatalf("SetUserTimeZone() failed: %v", err)
	}

	w := getPage(t, server, "/stats/2027")
	assertBodyContains(t, w, `href="/stats/2027"`)
}
