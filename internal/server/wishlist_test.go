package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/igdb"
)

func TestHandleWishlistSortOrder(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTwoWishlistGames(t, server)

	tests := []struct {
		path       string
		wantFirst  string
		wantSecond string
	}{
		{"/wishlist", "1942", "194662"},
		{"/wishlist?order=desc", "194662", "1942"},
		{"/wishlist?sort=title&order=desc", "194662", "1942"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, server, tt.path)
			body := w.Body.String()
			first := strings.Index(body, `href="/games/`+tt.wantFirst+`"`)
			second := strings.Index(body, `href="/games/`+tt.wantSecond+`"`)
			if first == -1 || second == -1 || first > second {
				t.Errorf("index of %s = %d, want before %s at %d", tt.wantFirst, first, tt.wantSecond, second)
			}
		})
	}
}

// addTwoWishlistGames adds The Witcher 3 (1942, released 2015) and The Witcher IV (194662, released 2029) to the
// wishlist.
func addTwoWishlistGames(t *testing.T, server *Server) {
	t.Helper()
	wishlistTestGame(t, server)

	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "games_search.json")[0]}
	if w := postForm(t, server, "/games/194662/wishlist", ""); w.Code != http.StatusSeeOther {
		t.Fatalf("wishlist status = %d, want %d", w.Code, http.StatusSeeOther)
	}
}

func TestHandleWishlistInvalidQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
	}{
		{"invalid sort", "/wishlist?sort=bogus"},
		{"invalid order", "/wishlist?order=bogus"},
		{"invalid genre", "/wishlist?genre=abc"},
		{"unknown genre", "/wishlist?genre=99"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			w := sendRequest(t, server, http.MethodGet, tt.path, "")

			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestHandleWishlistFiltersByGenre(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := wishlistTestGame(t, server)
	fake.game = igdb.Game{ID: 2000, Name: "No Genre Game"}
	if w := postForm(t, server, "/games/2000/wishlist", ""); w.Code != http.StatusSeeOther {
		t.Fatalf("wishlist status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	const (
		witcher = `href="/games/1942"`
		noGenre = `href="/games/2000"`
	)
	tests := []struct {
		path    string
		want    []string
		wantNot []string
	}{
		{"/wishlist", []string{witcher, noGenre, "All genres"}, nil},
		{
			"/wishlist?genre=12",
			[]string{witcher, `<option value="12" selected>`, `href="/wishlist?genre=12&amp;order=desc&amp;sort=released"`},
			[]string{noGenre},
		},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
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

// TestHandleWishlistSelectedOptions checks that the page marks the sort of the URL, and that its order link keeps the
// sort.
func TestHandleWishlistSelectedOptions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path         string
		wantSelected string
		wantToggle   string
	}{
		{"/wishlist", `<option value="released" selected>`, `href="/wishlist?order=desc&amp;sort=released"`},
		{"/wishlist?sort=title", `<option value="title" selected>`, `href="/wishlist?order=desc&amp;sort=title"`},
		{"/wishlist?sort=added", `<option value="added" selected>`, `href="/wishlist?order=asc&amp;sort=added"`},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			server := newTestServer(t)
			w := getPage(t, server, tt.path)

			assertBodyContains(t, w, tt.wantSelected)
			assertBodyContains(t, w, tt.wantToggle)
		})
	}
}

// TestHandleWishlistsGames checks that the wishlist page shows a wishlisted game.
func TestHandleWishlistsGames(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)
	w := getPage(t, server, "/wishlist")

	assertBodyContains(t, w, `href="/games/1942"`)
}

func TestHandleWishlistEmptyStates(t *testing.T) {
	t.Parallel()
	const (
		empty   = `<p>Your wishlist is empty. <a href="/search">Search for a game</a></p>`
		noMatch = "No games match the filter."
	)

	t.Run("empty wishlist", func(t *testing.T) {
		server := newTestServer(t)

		w := getPage(t, server, "/wishlist")
		assertBodyContains(t, w, empty)
		assertBodyNotContains(t, w, noMatch)
	})

	t.Run("filter without matches", func(t *testing.T) {
		server := newTestServer(t)
		fake := addTestGame(t, server)
		fake.game = igdb.Game{ID: 2000, Name: "No Genre Game"}
		if w := postForm(t, server, "/games/2000/wishlist", ""); w.Code != http.StatusSeeOther {
			t.Fatalf("wishlist status = %d, want %d", w.Code, http.StatusSeeOther)
		}

		w := getPage(t, server, "/wishlist?genre=12")
		assertBodyContains(t, w, noMatch)
		assertBodyNotContains(t, w, empty)
	})
}

func TestHandleAddToWishlistValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
	}{
		{"invalid id", "/games/abc/wishlist"},
		{"negative id", "/games/-1/wishlist"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			w := postForm(t, server, tt.path, "")

			if w.Code != http.StatusNotFound {
				t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
			}
		})
	}
}

func TestHandleAddToWishlist(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}
	w := postForm(t, server, "/games/1942/wishlist", "")

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")
}

// TestHandleAddToWishlistNext checks that adding to the wishlist redirects to form value next when it is a local path,
// to the home page when it is not, and to the game page without next.
func TestHandleAddToWishlistNext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		body         string
		wantLocation string
	}{
		{"no next", "", "/games/1942"},
		{"search page", "next=%2Fsearch%3Fq%3Dwitcher%23result-1942", "/search?q=witcher#result-1942"},
		{"other site", "next=https%3A%2F%2Fexample.com", "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}
			w := postForm(t, server, "/games/1942/wishlist", tt.body)

			if w.Code != http.StatusSeeOther {
				t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
			}
			assertLocation(t, w, tt.wantLocation)
		})
	}
}

// TestHandleAddToWishlistDLC checks that a DLC gets a 400 and is not added to the wishlist.
func TestHandleAddToWishlistDLC(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "game_by_id_dlc.json")[0]}
	w := postForm(t, server, "/games/13166/wishlist", "")

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	assertLocation(t, w, "")

	wishlist, err := server.store.ListWishlist(t.Context(), testUserID)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(wishlist) != 0 {
		t.Errorf("number of wishlisted games = %d, want 0", len(wishlist))
	}
}

func TestHandleRemoveFromWishlist(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := postForm(t, server, "/games/1942/wishlist/remove", "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/")

	w = getPage(t, server, "/wishlist")
	assertBodyNotContains(t, w, `href="/games/1942"`)
}

func TestHandleRemoveFromWishlistKeepsLibraryGame(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/wishlist/remove", "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w = getPage(t, server, "/library")
	assertBodyContains(t, w, `href="/games/1942"`)
}

// TestParseWishlistQuery checks the defaults of the wishlist query, and that unknown values are rejected.
func TestParseWishlistQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query  string
		want   wishlistQuery
		wantOK bool
	}{
		{query: "", want: wishlistQuery{Genre: 0, Sort: sortSelection{"released", "asc"}}, wantOK: true},
		{
			query:  "genre=12&sort=title&order=desc",
			want:   wishlistQuery{Genre: 12, Sort: sortSelection{"title", "desc"}},
			wantOK: true,
		},
		{query: "genre=abc"},
		{query: "sort=bogus"},
		{query: "order=bogus"},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
			}

			got, ok := parseWishlistQuery(values)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("parseWishlistQuery(%q) = %+v, %v, want %+v, %v", tt.query, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestWishlistQueryURL(t *testing.T) {
	t.Parallel()
	released := sortSelection{Field: "released", Order: sortOrderAsc}
	tests := []struct {
		name  string
		query wishlistQuery
		want  string
	}{
		{"genre", wishlistQuery{Genre: 12, Sort: released}, "/wishlist?genre=12&order=asc&sort=released"},
		{"no genre", wishlistQuery{Sort: released}, "/wishlist?order=asc&sort=released"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.URL(); got != tt.want {
				t.Errorf("URL() = %q, want %q", got, tt.want)
			}
		})
	}
}
