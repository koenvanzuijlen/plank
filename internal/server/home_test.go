package server

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestHandleHomeRendersLibraryAndWishlist(t *testing.T) {
	t.Parallel()
	searchResponse := loadIGDBGames(t, "games_search.json")
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: searchResponse[0]}
	w := postForm(t, server, "/games/194662/wishlist", "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("wishlist status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	server.igdbClient = &fakeIGDB{game: searchResponse[1]}
	w = postForm(t, server, "/games/1942/library", "platform_id=6")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w = getPage(t, server, "/")
	assertBodyContains(t, w, `href="/games/194662"`)
	assertBodyContains(t, w, `href="/games/1942"`)
}

func TestHandleHomeShowsPlayingGames(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	if w := postForm(t, server, "/games/1942/details", "status=playing"); w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "games_search.json")[0]}
	if w := postForm(t, server, "/games/194662/library", "platform_id=6"); w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w := getPage(t, server, "/")
	body := collapseSpace(w.Body.String())
	_, rest, ok := strings.Cut(body, "<h2>Playing</h2>")
	if !ok {
		t.Fatalf("body missing playing section:\n%s", body)
	}
	playing, _, ok := strings.Cut(rest, "<h2>Backlog")
	if !ok {
		t.Fatalf("body missing backlog section:\n%s", body)
	}

	if !strings.Contains(playing, `href="/games/1942"`) {
		t.Errorf("playing section missing playing game 1942:\n%s", playing)
	}
	if strings.Contains(playing, `href="/games/194662"`) {
		t.Errorf("playing section contains backlog game 194662:\n%s", playing)
	}
}

// TestHandleHomeSampleSize tests that the backlog and the wishlist sections each show 14 games and the total count.
func TestHandleHomeSampleSize(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	game := loadIGDBGames(t, "games_search.json")[1]
	fake := &fakeIGDB{}
	server.igdbClient = fake
	for i := int64(1); i <= 15; i++ {
		game.ID = i
		fake.game = game
		w := postForm(t, server, fmt.Sprintf("/games/%d/library", i), "platform_id=")
		if w.Code != http.StatusSeeOther {
			t.Fatalf("add game %d to library status = %d, want %d", i, w.Code, http.StatusSeeOther)
		}

		game.ID = 100 + i
		fake.game = game
		w = postForm(t, server, fmt.Sprintf("/games/%d/wishlist", 100+i), "")
		if w.Code != http.StatusSeeOther {
			t.Fatalf("add game %d to wishlist status = %d, want %d", 100+i, w.Code, http.StatusSeeOther)
		}
	}

	body := collapseSpace(getPage(t, server, "/").Body.String())
	tests := []struct {
		name  string
		start string
		end   string
	}{
		{"backlog", "<h2>Backlog</h2>", "<h2>Wishlist</h2>"},
		{"wishlist", "<h2>Wishlist</h2>", "</main>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, rest, ok := strings.Cut(body, tt.start)
			if !ok {
				t.Fatalf("body missing %q:\n%s", tt.start, body)
			}
			section, _, ok := strings.Cut(rest, tt.end)
			if !ok {
				t.Fatalf("body missing %q after %q:\n%s", tt.end, tt.start, body)
			}

			if got := strings.Count(section, `href="/games/`); got != 14 {
				t.Errorf("links to games = %d, want %d", got, 14)
			}
			if !strings.Contains(section, "(15)") {
				t.Errorf("section does not contain the total %q:\n%s", "(15)", section)
			}
		})
	}
}

func TestHandleHomeLinks(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	w := getPage(t, server, "/")

	assertBodyNotContains(t, w, `href="/library?status=playing&sort=started"`)
	assertBodyContains(t, w, `href="/library?status=backlog"`)
	assertBodyContains(t, w, `wishlist games</span>`)
}

func TestHandleHomeRendersUnownedDLC(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGameWithDLCs(t, server)
	if w := postAddTestDLC(t, server, fake); w.Code != http.StatusSeeOther {
		t.Fatalf("add dlc to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w := getPage(t, server, "/")
	assertBodyContains(t, w, `href="/games/12503"`)
}

func TestRandomSample(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		entries []int
		n       int
		wantLen int
	}{
		{name: "n bigger than input returns all", entries: []int{1, 2, 3}, n: 10, wantLen: 3},
		{name: "n equal to input returns all", entries: []int{1, 2, 3}, n: 3, wantLen: 3},
		{name: "n smaller than input returns n", entries: []int{1, 2, 3, 4, 5}, n: 2, wantLen: 2},
		{name: "empty input", entries: []int{}, n: 10, wantLen: 0},
		{name: "nil input", entries: nil, n: 10, wantLen: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := slices.Clone(tt.entries)
			got := randomSample(input, tt.n)

			if len(got) != tt.wantLen {
				t.Fatalf("len(randomSample(%v, %d)) = %d, want %d", tt.entries, tt.n, len(got), tt.wantLen)
			}
			seen := make(map[int]bool, len(got))
			for _, v := range got {
				if !slices.Contains(tt.entries, v) {
					t.Errorf("randomSample(%v, %d) returned %d, not in input", tt.entries, tt.n, v)
				}
				if seen[v] {
					t.Errorf("randomSample(%v, %d) returned %d more than once", tt.entries, tt.n, v)
				}
				seen[v] = true
			}
		})
	}
}
