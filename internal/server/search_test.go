package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// searchTestGames returns n games with the IDs 1001 to 1000+n, in that order.
func searchTestGames(n int) []igdb.Game {
	games := make([]igdb.Game, n)
	for i := range games {
		games[i] = igdb.Game{ID: int64(1001 + i), Name: fmt.Sprintf("Game %d", i+1)}
	}
	return games
}

// TestHandleSearchPages checks the results, the list start and the pager links of each page of 50 results.
func TestHandleSearchPages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path    string
		want    []string
		wantNot []string
	}{
		{
			path: "/search?q=game",
			want: []string{
				`<p class="search-count text-muted text-small">50 games</p>`,
				`href="/games/1001"`,
				`href="/games/1024"`,
				`Page 1 of 3`,
				`href="/search?page=2&amp;q=game" rel="next"`,
			},
			wantNot: []string{`href="/games/1025"`, `rel="prev"`},
		},
		{
			path: "/search?q=game&page=2",
			want: []string{
				`href="/games/1025"`,
				`href="/games/1048"`,
				`start="25"`,
				`href="/search?q=game" rel="prev"`,
				`href="/search?page=3&amp;q=game" rel="next"`,
			},
			wantNot: []string{`href="/games/1024"`, `href="/games/1049"`},
		},
		{
			path:    "/search?q=game&page=3",
			want:    []string{`href="/games/1049"`, `href="/games/1050"`, `Page 3 of 3`},
			wantNot: []string{`href="/games/1048"`, `rel="next"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{searchResults: searchTestGames(50)}

			w := getPage(t, server, tt.path)
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// TestHandleSearchSinglePage checks the result count and that one page of results has no pager.
func TestHandleSearchSinglePage(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{searchResults: searchTestGames(3)}
	w := getPage(t, server, "/search?q=game")
	assertBodyContains(t, w, `<p class="search-count text-muted text-small">3 games</p>`)
	assertBodyNotContains(t, w, `aria-label="Pages of results"`)

	server.igdbClient = &fakeIGDB{searchResults: searchTestGames(1)}
	w = getPage(t, server, "/search?q=game")
	assertBodyContains(t, w, `<p class="search-count text-muted text-small">1 game</p>`)
}

// TestHandleSearchStatus checks the status for bad pages, for a page after the last page, and for pages of a search
// without results.
func TestHandleSearchStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		fake *fakeIGDB
		path string
		want int
	}{
		{"page 0", &fakeIGDB{searchResults: searchTestGames(50)}, "/search?q=game&page=0", http.StatusBadRequest},
		{"page not a number", &fakeIGDB{searchResults: searchTestGames(50)}, "/search?q=game&page=abc", http.StatusBadRequest},
		{"page after the last", &fakeIGDB{searchResults: searchTestGames(50)}, "/search?q=game&page=4", http.StatusNotFound},
		{"no results, page 2", &fakeIGDB{}, "/search?q=game&page=2", http.StatusOK},
		{"search fails, page 2", &fakeIGDB{searchErr: errors.New("boom")}, "/search?q=game&page=2", http.StatusOK},
		{"no query, page 2", &fakeIGDB{searchResults: searchTestGames(50)}, "/search?page=2", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = tt.fake

			w := sendRequest(t, server, http.MethodGet, tt.path, "")
			if w.Code != tt.want {
				t.Errorf("GET %s status = %d, want %d", tt.path, w.Code, tt.want)
			}
		})
	}
}

func TestHandleSearchResults(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	first := loadIGDBGame(t, "games_search.json")
	server.igdbClient = &fakeIGDB{searchResults: loadIGDBGames(t, "games_search.json")}

	w := getPage(t, server, "/search?q=witcher")
	assertBodyContains(t, w, fmt.Sprintf(`href="/games/%d"`, first.ID))
	assertBodyContains(t, w, `value="witcher"`)
}

// TestHandleSearchGameLists checks that each result has the form that adds the game to a list, with the lists of the
// user and the search page as next, and that a user without lists sees no such form.
func TestHandleSearchGameLists(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		games   []igdb.Game
		path    string
		lists   []string
		want    []string
		wantNot []string
	}{
		{
			name:  "with a list",
			lists: []string{"RPGs"},
			want: []string{
				`id="result-194662"`,
				`action="/games/194662/lists"`,
				`<option value="1">RPGs</option>`,
				`name="next" value="/search?q=witcher#result-194662"`,
				`popovertarget="list-194662"`,
				`id="list-194662"`,
			},
		},
		{
			name:    "without lists",
			want:    []string{`id="result-194662"`},
			wantNot: []string{`action="/games/194662/lists"`, `popovertarget="list-194662"`},
		},
		{
			name:  "page 2",
			games: searchTestGames(50),
			path:  "/search?q=game&page=2",
			lists: []string{"RPGs"},
			want:  []string{`name="next" value="/search?page=2&amp;q=game#result-1025"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games, path := tt.games, tt.path
			if games == nil {
				games, path = loadIGDBGames(t, "games_search.json"), "/search?q=witcher"
			}
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{searchResults: games}
			for _, name := range tt.lists {
				createTestGameList(t, server, name)
			}

			w := getPage(t, server, path)
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// TestHandleSearchNext checks that every add form of a result sends the search page with the anchor of the result as
// next: the library form, the wishlist form and, when the user has lists, the list form.
func TestHandleSearchNext(t *testing.T) {
	t.Parallel()
	const next = `name="next" value="/search?q=witcher#result-194662"`
	tests := []struct {
		name  string
		lists []string
		want  int
	}{
		{"with a list", []string{"RPGs"}, 3},
		{"without lists", nil, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{searchResults: loadIGDBGames(t, "games_search.json")}
			for _, name := range tt.lists {
				createTestGameList(t, server, name)
			}

			w := getPage(t, server, "/search?q=witcher")
			if got := strings.Count(collapseSpace(w.Body.String()), next); got != tt.want {
				t.Errorf("count of %s = %d, want %d", next, got, tt.want)
			}
		})
	}
}

// searchPanelTag matches the start tag of a popover of a search result, so a test can check its attributes in any
// order.
var searchPanelTag = regexp.MustCompile(`<div [^>]*id="(?:library|list)-\d+"[^>]*>`)

// popoverAttribute matches the attribute popover in a start tag.
var popoverAttribute = regexp.MustCompile(`\spopover[\s>=]`)

// TestHandleSearchActions checks that a result has the button that opens the library popover, the popover with the
// library form, and the wishlist form, that every popover has the attribute popover, and that the old inline forms
// are gone.
func TestHandleSearchActions(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{searchResults: loadIGDBGames(t, "games_search.json")}
	createTestGameList(t, server, "RPGs")

	w := getPage(t, server, "/search?q=witcher")
	for _, want := range []string{
		`popovertarget="library-194662"`,
		`id="library-194662"`,
		`action="/games/194662/library"`,
		`action="/games/194662/wishlist"`,
	} {
		assertBodyContains(t, w, want)
	}
	assertBodyNotContains(t, w, `class="inline-forms`)

	tags := searchPanelTag.FindAllString(w.Body.String(), -1)
	if len(tags) == 0 {
		t.Fatal("no popover of a search result found")
	}
	for _, tag := range tags {
		if !popoverAttribute.MatchString(tag) {
			t.Errorf("popover tag = %s, want the attribute popover", tag)
		}
	}
}

// wishlistBadgeShown reports whether body contains a badge without a status class with an icon and the text
// "Wishlist" directly after the icon.
func wishlistBadgeShown(body string) bool {
	const start = `<span class="badge">`
	rest := body
	for {
		_, after, found := strings.Cut(rest, start)
		if !found {
			return false
		}
		rest = after
		_, afterIcon, found := strings.Cut(rest, "</span>")
		if !found {
			return false
		}
		text, _, _ := strings.Cut(afterIcon, "</span>")
		if strings.TrimSpace(text) == "Wishlist" {
			return true
		}
	}
}

// TestHandleSearchUserGameState checks the status badge of a library game and the badge of a wishlist game, and that
// a result shows only the add buttons and forms that change something.
func TestHandleSearchUserGameState(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		setup        func(t *testing.T, server *Server) *fakeIGDB
		lists        []string
		want         []string
		wantNot      []string
		wantWishlist bool
	}{
		{
			name:    "library game, no lists",
			setup:   addTestGame,
			want:    []string{`badge--backlog`},
			wantNot: []string{`popovertarget="library-1942"`, `action="/games/1942/wishlist"`},
		},
		{
			name:    "library game, a list",
			setup:   addTestGame,
			lists:   []string{"RPGs"},
			want:    []string{`popovertarget="list-1942"`},
			wantNot: []string{`popovertarget="library-1942"`, `action="/games/1942/wishlist"`},
		},
		{
			name:         "wishlist game",
			setup:        wishlistTestGame,
			want:         []string{`popovertarget="library-1942"`},
			wantNot:      []string{`action="/games/1942/wishlist"`},
			wantWishlist: true,
		},
		{
			name:  "other game",
			setup: addTestGame,
			want:  []string{`popovertarget="library-194662"`, `action="/games/194662/wishlist"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			fake := tt.setup(t, server)
			fake.searchResults = loadIGDBGames(t, "games_search.json")
			for _, name := range tt.lists {
				createTestGameList(t, server, name)
			}

			w := getPage(t, server, "/search?q=witcher")
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
			if got := wishlistBadgeShown(w.Body.String()); got != tt.wantWishlist {
				t.Errorf("wishlist badge shown = %v, want %v", got, tt.wantWishlist)
			}
		})
	}
}

// TestParseSearchQuery checks the default page and that a page that isn't a positive integer is rejected.
func TestParseSearchQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query  string
		want   searchQuery
		wantOK bool
	}{
		{query: "", want: searchQuery{Text: "", Page: 1}, wantOK: true},
		{query: "q=mario", want: searchQuery{Text: "mario", Page: 1}, wantOK: true},
		{query: "q=mario&page=1", want: searchQuery{Text: "mario", Page: 1}, wantOK: true},
		{query: "q=mario&page=3", want: searchQuery{Text: "mario", Page: 3}, wantOK: true},
		{query: "q=mario&page=", want: searchQuery{Text: "mario", Page: 1}, wantOK: true},
		{query: "q=mario&page=0", want: searchQuery{}, wantOK: false},
		{query: "q=mario&page=-1", want: searchQuery{}, wantOK: false},
		{query: "q=mario&page=abc", want: searchQuery{}, wantOK: false},
		{query: "q=mario&page=1.5", want: searchQuery{}, wantOK: false},
	}

	for _, tt := range tests {
		values, err := url.ParseQuery(tt.query)
		if err != nil {
			t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
		}
		got, ok := parseSearchQuery(values)
		if ok != tt.wantOK {
			t.Errorf("parseSearchQuery(%q) ok = %v, want %v", tt.query, ok, tt.wantOK)
		}
		if got != tt.want {
			t.Errorf("parseSearchQuery(%q) = %+v, want %+v", tt.query, got, tt.want)
		}
	}
}

// TestSearchURL checks that page 1 has no page value and that the text is escaped.
func TestSearchURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text string
		page int
		want string
	}{
		{text: "mario", page: 1, want: "/search?q=mario"},
		{text: "mario", page: 2, want: "/search?page=2&q=mario"},
		{text: `say "hi"`, page: 1, want: "/search?q=say+%22hi%22"},
	}

	for _, tt := range tests {
		if got := searchURL(tt.text, tt.page); got != tt.want {
			t.Errorf("searchURL(%q, %d) = %q, want %q", tt.text, tt.page, got, tt.want)
		}
	}
}

// TestPageCount checks that a partial page counts as a page and that 0 items give 0 pages.
func TestPageCount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		total, size int
		want        int
	}{
		{total: 0, size: 24, want: 0},
		{total: 1, size: 24, want: 1},
		{total: 24, size: 24, want: 1},
		{total: 25, size: 24, want: 2},
		{total: 500, size: 24, want: 21},
	}

	for _, tt := range tests {
		if got := pageCount(tt.total, tt.size); got != tt.want {
			t.Errorf("pageCount(%d, %d) = %d, want %d", tt.total, tt.size, got, tt.want)
		}
	}
}

// TestPageItems checks the items of full pages, of the last partial page and of a page after the last page.
func TestPageItems(t *testing.T) {
	t.Parallel()
	items := []int{1, 2, 3, 4, 5}
	tests := []struct {
		page int
		want []int
	}{
		{page: 1, want: []int{1, 2}},
		{page: 2, want: []int{3, 4}},
		{page: 3, want: []int{5}},
		{page: 4, want: []int{}},
	}

	for _, tt := range tests {
		if got := pageItems(items, tt.page, 2); !slices.Equal(got, tt.want) {
			t.Errorf("pageItems(%v, %d, 2) = %v, want %v", items, tt.page, got, tt.want)
		}
	}
}

// TestSearchResultCan checks which add forms change something for each state of a game.
func TestSearchResultCan(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		state        database.UserGameState
		wantLibrary  bool
		wantWishlist bool
	}{
		{"neither", database.UserGameState{}, true, true},
		{"wishlist", database.UserGameState{Wishlisted: true}, true, false},
		{"library", database.UserGameState{InLibrary: true, Status: "backlog"}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := searchResult{State: tt.state}
			if got := result.CanAddToLibrary(); got != tt.wantLibrary {
				t.Errorf("CanAddToLibrary() = %v, want %v", got, tt.wantLibrary)
			}
			if got := result.CanAddToWishlist(); got != tt.wantWishlist {
				t.Errorf("CanAddToWishlist() = %v, want %v", got, tt.wantWishlist)
			}
		})
	}
}

// TestSearchResults checks that the results keep the order of the games, and that a game without a state gets the zero
// state.
func TestSearchResults(t *testing.T) {
	t.Parallel()
	games := []igdb.Game{{ID: 1942, Name: "A"}, {ID: 80, Name: "B"}}
	states := map[int64]database.UserGameState{1942: {InLibrary: true}}

	results := searchResults(games, states)
	if len(results) != 2 {
		t.Fatalf("len(searchResults()) = %d, want 2", len(results))
	}
	if results[0].Game.ID != 1942 || results[1].Game.ID != 80 {
		t.Errorf("searchResults() IDs = [%d %d], want [1942 80]", results[0].Game.ID, results[1].Game.ID)
	}
	if !results[0].State.InLibrary {
		t.Errorf("results[0].State.InLibrary = false, want true")
	}
	if results[1].State != (database.UserGameState{}) {
		t.Errorf("results[1].State = %v, want the zero state", results[1].State)
	}
}

func TestSearchResultID(t *testing.T) {
	t.Parallel()
	if got := searchResultID(1942); got != "result-1942" {
		t.Errorf("searchResultID(1942) = %q, want %q", got, "result-1942")
	}
}

func TestSearchPanelID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		panel  string
		igdbID int64
		want   string
	}{
		{"library", 1942, "library-1942"},
		{"list", 80, "list-80"},
	}
	for _, tt := range tests {
		if got := searchPanelID(tt.panel, tt.igdbID); got != tt.want {
			t.Errorf("searchPanelID(%q, %d) = %q, want %q", tt.panel, tt.igdbID, got, tt.want)
		}
	}
}
