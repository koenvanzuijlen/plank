package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// TestHandleLibraryShowsStatusAndRating checks that the cards of the library show the status and the rating of a game,
// and that select mode shows only the status.
func TestHandleLibraryShowsStatusAndRating(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	if w := postForm(t, server, "/games/1942/details", "status=completed&rating=9"); w.Code != http.StatusSeeOther {
		t.Fatalf("update details status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	const (
		badge = `aria-label="Completed"`
		stars = `4.5 out of 5`
	)

	w := getPage(t, server, "/library")
	assertBodyContains(t, w, badge)
	assertBodyContains(t, w, stars)

	w = getPage(t, server, "/library?select=true")
	assertBodyContains(t, w, badge)
	assertBodyNotContains(t, w, stars)
}

func TestHandleLibraryFiltersByStatus(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addBacklogAndCompletedGames(t, server)

	const (
		backlog   = `href="/games/194662"`
		completed = `href="/games/1942"`
	)
	tests := []struct {
		path    string
		want    []string
		wantNot []string
	}{
		{"/library?status=backlog", []string{backlog}, []string{completed}},
		{"/library?status=backlog&status=completed", []string{backlog, completed}, nil},
		{"/library?status=", []string{backlog, completed}, nil},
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

// addBacklogAndCompletedGames adds The Witcher IV (194662) with status backlog and The Witcher 3 (1942) with status
// completed to the library.
func addBacklogAndCompletedGames(t *testing.T, server *Server) {
	t.Helper()
	addTestGame(t, server)
	if w := postForm(t, server, "/games/1942/details", "status=completed"); w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "games_search.json")[0]}
	if w := postForm(t, server, "/games/194662/library", "platform_id=6"); w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}
}

func TestHandleLibrarySortOrder(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addBacklogAndCompletedGames(t, server)

	tests := []struct {
		path       string
		wantFirst  string
		wantSecond string
	}{
		{"/library", "1942", "194662"},
		{"/library?sort=title&order=desc", "194662", "1942"},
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

func TestHandleLibraryInvalidQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
	}{
		{"invalid sort", "/library?sort=bogus"},
		{"invalid status", "/library?status=bogus"},
		{"one invalid status", "/library?status=backlog&status=bogus"},
		{"invalid order", "/library?order=bogus"},
		{"invalid select", "/library?select=yes"},
		{"invalid genre", "/library?genre=abc"},
		{"unknown genre", "/library?genre=99"},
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

func TestHandleLibraryFiltersByGenre(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGame(t, server)
	fake.game = igdb.Game{ID: 2000, Name: "No Genre Game", Platforms: []igdb.NamedItem{{ID: 6, Name: "PC (Microsoft Windows)"}}}
	if w := postForm(t, server, "/games/2000/library", "platform_id=6"); w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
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
		{"/library", []string{witcher, noGenre, "All genres"}, nil},
		{"/library?genre=12", []string{witcher, `<option value="12" selected>`}, []string{noGenre}},
		{"/library?genre=12&status=shelved", nil, []string{witcher, noGenre}},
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

// TestHandleLibraryKeepsGenre checks that the status links of the library keep the genre filter.
func TestHandleLibraryKeepsGenre(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := getPage(t, server, "/library?genre=12")
	assertBodyContains(t, w, `/library?genre=12&amp;order=asc&amp;sort=title&amp;status=backlog`)
}

// TestHandleLibrarySelectedOptions checks that the page marks the sort and the statuses of the URL, and that its links
// and its form keep them.
func TestHandleLibrarySelectedOptions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		path         string
		wantSelected []string
		wantNot      []string
	}{
		{
			"defaults",
			"/library",
			[]string{
				`<option value="title" selected>`,
				`href="/library?order=asc&amp;sort=title&amp;status=backlog" class="badge-toggle"`,
				`href="/library?order=desc&amp;sort=title"`,
			},
			[]string{`aria-current="true"`, `name="status"`, `name="order"`},
		},
		{
			"status and sort",
			"/library?status=backlog&sort=added",
			[]string{
				`<option value="added" selected>`,
				`href="/library?order=desc&amp;sort=added" class="badge-toggle" aria-current="true"`,
				`href="/library?order=desc&amp;sort=added&amp;status=backlog&amp;status=completed" class="badge-toggle badge-toggle--inactive"`,
				`href="/library?order=asc&amp;sort=added&amp;status=backlog"`,
				`<input type="hidden" name="status" value="backlog">`,
			},
			[]string{`<option value="title" selected>`, `name="order"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			w := getPage(t, server, tt.path)

			for _, want := range tt.wantSelected {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

func TestHandleLibrarySelectMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		path    string
		want    []string
		wantNot []string
	}{
		{
			name: "normal mode",
			path: "/library",
			want: []string{
				`<a class="button" href="/library?order=asc&amp;select=true&amp;sort=title">Select</a>`,
				`href="/games/1942"`,
			},
			wantNot: []string{`class="select-form"`, `name="igdb_id"`},
		},
		{
			name: "select mode",
			path: "/library?select=true&status=backlog",
			want: []string{
				`action="/library/edit?order=asc&amp;sort=title&amp;status=backlog"`,
				`name="igdb_id" value="194662"`,
				`<input type="hidden" name="select" value="true">`,
				// The active backlog toggle switches the filter off and stays in select mode.
				`href="/library?order=asc&amp;select=true&amp;sort=title"`,
				// Cancel leaves select mode and keeps the filter.
				`<a class="text-muted" href="/library?order=asc&amp;sort=title&amp;status=backlog">Cancel</a>`,
				// Without JavaScript, the selection tools stay hidden.
				`data-selection-tools hidden`,
			},
			wantNot: []string{`href="/games/194662"`, `>Select</a>`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addBacklogAndCompletedGames(t, server)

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

func TestHandleLibrarySelectModeEmpty(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	w := getPage(t, server, "/library?select=true")

	assertBodyContains(t, w, "Your library is empty.")
	assertBodyNotContains(t, w, `class="select-form"`)
}

func TestHandleLibraryEmptyStates(t *testing.T) {
	t.Parallel()
	const (
		empty   = `<p>Your library is empty. <a href="/search">Search for a game</a></p>`
		noMatch = "No games match the filter."
		witcher = `href="/games/1942"`
	)
	tests := []struct {
		name    string
		addGame bool
		path    string
		want    string
		wantNot []string
	}{
		{"empty library", false, "/library", empty, []string{noMatch}},
		{"empty library with filter", false, "/library?status=shelved", empty, []string{noMatch}},
		{"filter without matches", true, "/library?status=shelved", noMatch, []string{empty}},
		{"games", true, "/library", witcher, []string{empty, noMatch}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if tt.addGame {
				addTestGame(t, server)
			}

			w := getPage(t, server, tt.path)
			assertBodyContains(t, w, tt.want)
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// TestHandleLibrarySelectModeGameLists checks that the list select shows only in select mode, and only for a user with
// lists.
func TestHandleLibrarySelectModeGameLists(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		lists   []string
		path    string
		want    []string
		wantNot []string
	}{
		{
			name:  "select mode with a list",
			lists: []string{"RPGs"},
			path:  "/library?select=true",
			want:  []string{`name="list_id"`, `<option value="">No list</option>`, `<option value="1">RPGs</option>`},
		},
		{
			name:    "select mode without lists",
			path:    "/library?select=true",
			wantNot: []string{`name="list_id"`},
		},
		{
			name:    "normal mode",
			lists:   []string{"RPGs"},
			path:    "/library",
			wantNot: []string{`name="list_id"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addBacklogAndCompletedGames(t, server)
			for _, name := range tt.lists {
				createTestGameList(t, server, name)
			}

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

// TestLibraryPerUser checks that a user does not see the library of another user. The admin has The Witcher 3 in the
// library; anna has an empty library. The admin rows show that the checked texts appear for a library game.
func TestLibraryPerUser(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	_, annaCookie := addSignedInUser(t, server, "anna")

	const libraryLink = `href="/games/1942"`
	tests := []struct {
		name    string
		cookie  *http.Cookie
		path    string
		want    string
		wantNot string
	}{
		{name: "admin library", cookie: nil, path: "/library", want: libraryLink},
		{name: "anna library", cookie: annaCookie, path: "/library", wantNot: libraryLink},
		{name: "admin game page", cookie: nil, path: "/games/1942", want: "Remove from library", wantNot: "Not in your library."},
		{name: "anna game page", cookie: annaCookie, path: "/games/1942", want: "Not in your library.", wantNot: "Remove from library"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sendRequest(t, server, http.MethodGet, tt.path, "", tt.cookie)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tt.path, w.Code, http.StatusOK)
			}
			if tt.want != "" {
				assertBodyContains(t, w, tt.want)
			}
			if tt.wantNot != "" {
				assertBodyNotContains(t, w, tt.wantNot)
			}
		})
	}
}

func TestHandleEditLibrary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		path         string
		body         string
		wantLocation string
		want1942     string
		want194662   string
	}{
		{
			name:         "two games",
			path:         "/library/edit?status=backlog&sort=title&order=asc",
			body:         "igdb_id=1942&igdb_id=194662&status=shelved",
			wantLocation: "/library?order=asc&sort=title&status=backlog",
			want1942:     "shelved",
			want194662:   "shelved",
		},
		{
			name:         "one game",
			path:         "/library/edit?sort=added",
			body:         "igdb_id=194662&status=playing",
			wantLocation: "/library?order=desc&sort=added",
			want1942:     "completed",
			want194662:   "playing",
		},
		{
			name:         "unknown game skipped",
			path:         "/library/edit",
			body:         "igdb_id=999&igdb_id=1942&status=retired",
			wantLocation: "/library?order=asc&sort=title",
			want1942:     "retired",
			want194662:   "backlog",
		},
		{
			name:         "select mode dropped",
			path:         "/library/edit?select=true&sort=title&order=asc",
			body:         "igdb_id=1942&status=shelved",
			wantLocation: "/library?order=asc&sort=title",
			want1942:     "shelved",
			want194662:   "backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addBacklogAndCompletedGames(t, server)

			w := postForm(t, server, tt.path, tt.body)

			if w.Code != http.StatusSeeOther {
				t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
			}
			assertLocation(t, w, tt.wantLocation)
			assertStatus(t, server, 1942, tt.want1942)
			assertStatus(t, server, 194662, tt.want194662)
		})
	}
}

// assertStatus reports an error if the test user's entry for igdbID does not have status want. An empty want means no
// status.
func assertStatus(t *testing.T, server *Server, igdbID int64, want string) {
	t.Helper()
	if got := string(userGameOf(t, server, igdbID).Status); got != want {
		t.Errorf("status of %d = %q, want %q", igdbID, got, want)
	}
}

// userGameOf returns the overview of a game in the test user's library or wishlist. It fails the test if the game is in
// neither.
func userGameOf(t *testing.T, server *Server, igdbID int64) database.GameOverview {
	t.Helper()
	overview, err := server.store.GetGame(t.Context(), testUserID, igdbID)
	if err != nil {
		t.Fatalf("GetGame(%d) failed: %v", igdbID, err)
	}
	if !overview.InLibrary && !overview.Wishlisted {
		t.Fatalf("GetGame(%d) is in neither place, want library or wishlist", igdbID)
	}
	return overview
}

func TestHandleEditLibraryValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		body string
	}{
		{"invalid query", "/library/edit?sort=bogus", "igdb_id=1942&status=shelved"},
		{"no games", "/library/edit", "status=shelved"},
		{"game only in the URL", "/library/edit?igdb_id=1942", "status=shelved"},
		{"invalid id", "/library/edit", "igdb_id=abc&status=shelved"},
		{"zero id", "/library/edit", "igdb_id=0&status=shelved"},
		{"one invalid id", "/library/edit", "igdb_id=1942&igdb_id=-1&status=shelved"},
		{"no status", "/library/edit", "igdb_id=1942"},
		{"empty status", "/library/edit", "igdb_id=1942&status="},
		{"invalid status", "/library/edit", "igdb_id=1942&status=bogus"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addBacklogAndCompletedGames(t, server)

			w := postForm(t, server, tt.path, tt.body)

			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
			}
			assertLocation(t, w, "")
			assertStatus(t, server, 1942, "completed")
		})
	}
}

func TestHandleEditLibraryWishlistedGame(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := postForm(t, server, "/library/edit", "igdb_id=1942&status=shelved")

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/library?order=asc&sort=title")
	assertStatus(t, server, 1942, "")
	if !userGameOf(t, server, 1942).Wishlisted {
		t.Error("Wishlisted = false, want true")
	}
}

func TestHandleEditLibraryOtherUser(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	_, annaCookie := addSignedInUser(t, server, "anna")

	w := sendRequest(t, server, http.MethodPost, "/library/edit", "igdb_id=1942&status=shelved", annaCookie)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertStatus(t, server, 1942, "backlog")
}

// TestHandleEditLibraryGameList checks the status codes, the redirects, the entries of list 1 and the status of 1942
// for a mass edit with a list, a status or both.
func TestHandleEditLibraryGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		body         string
		wantCode     int
		wantLocation string
		wantEntries  int
		want1942     string
	}{
		{"list only", "igdb_id=1942&igdb_id=194662&list_id=1", http.StatusSeeOther, "/library?order=asc&sort=title", 2, "completed"},
		{"status and list", "igdb_id=1942&status=shelved&list_id=1", http.StatusSeeOther, "/library?order=asc&sort=title", 1, "shelved"},
		{"status, no list", "igdb_id=1942&status=shelved&list_id=", http.StatusSeeOther, "/library?order=asc&sort=title", 0, "shelved"},
		{"unknown list", "igdb_id=1942&status=shelved&list_id=99", http.StatusNotFound, "", 0, "completed"},
		{"list of another user", "igdb_id=1942&status=shelved&list_id=2", http.StatusNotFound, "", 0, "completed"},
		{"invalid list", "igdb_id=1942&list_id=abc", http.StatusBadRequest, "", 0, "completed"},
		{"no status, no list", "igdb_id=1942&list_id=", http.StatusBadRequest, "", 0, "completed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addBacklogAndCompletedGames(t, server)
			createTestGameList(t, server, "RPGs")
			anna, _ := addSignedInUser(t, server, "anna")
			_, err := server.store.CreateGameList(t.Context(), anna.ID, database.GameListDetails{Name: "Mine"})
			if err != nil {
				t.Fatalf("CreateGameList(Mine) failed: %v", err)
			}

			w := postForm(t, server, "/library/edit", tt.body)

			if w.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", w.Code, tt.wantCode)
			}
			assertLocation(t, w, tt.wantLocation)
			entries, err := server.store.ListGameListEntries(t.Context(), testUserID, 1)
			if err != nil {
				t.Fatalf("ListGameListEntries() failed: %v", err)
			}
			if len(entries) != tt.wantEntries {
				t.Errorf("len(ListGameListEntries()) = %d, want %d", len(entries), tt.wantEntries)
			}
			assertStatus(t, server, 1942, tt.want1942)
		})
	}
}

func TestHandleEditLibraryDatabaseFailure(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	// Simulate a database failure by closing the database connection.
	_ = server.store.Close()

	w := postForm(t, server, "/library/edit", "igdb_id=1942&status=shelved")

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	assertLocation(t, w, "")
}

func TestHandleAddToLibraryValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
	}{
		{"invalid id", "/games/abc/library", "platform_id=6", http.StatusNotFound},
		{"negative id", "/games/-1/library", "platform_id=6", http.StatusNotFound},
		{"invalid platform", "/games/1942/library", "platform_id=abc", http.StatusBadRequest},
		{"negative platform", "/games/1942/library", "platform_id=-1", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			w := postForm(t, server, tt.path, tt.body)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

func TestHandleAddToLibrary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		path          string
		body          string
		fake          *fakeIGDB
		wantStatus    int
		wantLocation  string
		wantPlatforms []int64
	}{
		{"owned", "/games/1942/library", "platform_id=6", &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}, http.StatusSeeOther, "/games/1942", []int64{6}},
		{"not owned", "/games/1942/library", "platform_id=", &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}, http.StatusSeeOther, "/games/1942", nil},
		{"no platform field", "/games/1942/library", "", &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}, http.StatusSeeOther, "/games/1942", nil},
		{"game not on platform", "/games/1942/library", "platform_id=999", &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}, http.StatusBadRequest, "", nil},
		{"not found", "/games/1942/library", "platform_id=6", &fakeIGDB{gameErr: igdb.ErrGameNotFound}, http.StatusNotFound, "", nil},
		{"igdb error", "/games/1942/library", "platform_id=6", &fakeIGDB{gameErr: errors.New("IGDB failure")}, http.StatusInternalServerError, "", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = tt.fake
			w := postForm(t, server, tt.path, tt.body)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			games, err := server.store.ListLibrary(t.Context(), testUserID)
			if err != nil {
				t.Fatalf("ListLibrary() failed: %v", err)
			}
			if tt.wantStatus != http.StatusSeeOther {
				if len(games) != 0 {
					t.Errorf("number of games = %d, want 0", len(games))
				}
				return
			}

			details := getTestGame(t, server)
			if len(details.OwnedPlatforms) != len(tt.wantPlatforms) {
				t.Fatalf("len(Platforms) = %d, want %d", len(details.OwnedPlatforms), len(tt.wantPlatforms))
			}
			for i, want := range tt.wantPlatforms {
				if got := details.OwnedPlatforms[i].IgdbID; got != want {
					t.Errorf("Platforms[%d].IgdbID = %d, want %d", i, got, want)
				}
			}
		})
	}
}

// TestHandleAddToLibraryNext checks that adding to the library redirects to form value next when it is a local path,
// to the home page when it is not, and to the game page without next.
func TestHandleAddToLibraryNext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		body         string
		wantLocation string
	}{
		{"no next", "platform_id=6", "/games/1942"},
		{"search page", "platform_id=6&next=%2Fsearch%3Fq%3Dwitcher%23result-1942", "/search?q=witcher#result-1942"},
		{"other site", "platform_id=6&next=https%3A%2F%2Fexample.com", "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}
			w := postForm(t, server, "/games/1942/library", tt.body)

			if w.Code != http.StatusSeeOther {
				t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
			}
			assertLocation(t, w, tt.wantLocation)
		})
	}
}

func TestHandleAddToLibraryDLC(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGameWithDLCs(t, server)

	previous := fake.game
	fake.game = testDLCGame(t)
	w := getGamePage(t, server, 12503)
	fake.game = previous
	assertBodyContains(t, w, `action="`+testAddDLCPath+`"`)
	assertBodyNotContains(t, w, "Not in your library.")

	w = postAddTestDLC(t, server, fake)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/12503")

	callsBefore := fake.dlcsCalls
	w = getGamePage(t, server, 12503)
	assertBodyContains(t, w, `DLC of <a href="/games/1942">`)
	assertBodyContains(t, w, "Not owned on any platform.")
	assertBodyContains(t, w, `Ownership of this DLC is managed on the page of <a href="/games/1942">`)
	if fake.dlcsCalls != callsBefore {
		t.Errorf("dlcsCalls = %d, want %d", fake.dlcsCalls, callsBefore)
	}

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, `<a href="/games/12503" class="game-card">`)
	assertBodyContains(t, w, `<span class="badge badge--backlog" role="img"`)
	assertBodyNotContains(t, w, `action="`+testAddDLCPath+`"`)
}

// TestHandleAddToLibraryDLCWithPlatform checks that an add of a DLC with a platform gets a 400.
func TestHandleAddToLibraryDLCWithPlatform(t *testing.T) {
	t.Parallel()
	w := postAddDLCVariant(t, testDLCGame(t), "platform_id=6")
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// postAddDLCVariant adds Hearts of Stone to a library that has The Witcher 3 and its DLCs, with IGDB serving dlc and
// the form body given, and returns the response.
func postAddDLCVariant(t *testing.T, dlc igdb.Game, body string) *httptest.ResponseRecorder {
	t.Helper()
	server := newTestServer(t)
	fake := addTestGameWithDLCs(t, server)
	fake.game = dlc
	return postForm(t, server, "/games/"+strconv.FormatInt(dlc.ID, 10)+"/library", body)
}

// TestHandleAddToLibraryDLCWithoutParent checks that a DLC for which IGDB has no base game gets a 400.
func TestHandleAddToLibraryDLCWithoutParent(t *testing.T) {
	t.Parallel()
	dlc := testDLCGame(t)
	dlc.ParentGameID = 0

	w := postAddDLCVariant(t, dlc, "")
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// TestHandleAddToLibraryDLCNotOfBase checks that a DLC that is not in the stored DLC of its base game gets a 404.
func TestHandleAddToLibraryDLCNotOfBase(t *testing.T) {
	t.Parallel()
	dlc := testDLCGame(t)
	dlc.ID = 999999

	w := postAddDLCVariant(t, dlc, "")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandleAddToLibraryDLCBaseNotInLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: testDLCGame(t)}

	w := postForm(t, server, testAddDLCPath, "")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
	assertBodyContains(t, w, "Base game not in library")
}

func TestHandleAddToLibraryTwice(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}

	for i := range 2 {
		if w := postForm(t, server, "/games/1942/library", "platform_id=6"); w.Code != http.StatusSeeOther {
			t.Errorf("call %d status = %d, want %d", i+1, w.Code, http.StatusSeeOther)
		}
	}

	games, err := server.store.ListLibrary(t.Context(), testUserID)
	if err != nil {
		t.Fatalf("ListLibrary() failed: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("number of games = %d, want %d", len(games), 1)
	}
	if games[0].Game.Title != "The Witcher 3: Wild Hunt" {
		t.Errorf("game title = %q, want %q", games[0].Game.Title, "The Witcher 3: Wild Hunt")
	}
}

func TestHandleAddToLibraryDatabaseFailure(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}

	// Simulate a database failure by closing the database connection.
	_ = server.store.Close()

	w := postForm(t, server, "/games/1942/library", "platform_id=6")

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	assertLocation(t, w, "")
}

// TestHandleAddSavesPlatforms checks that an add to the library, to the wishlist and to a list each save all 7
// platforms of the game, not only the platform of the form.
func TestHandleAddSavesPlatforms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		body func(t *testing.T, server *Server) string
	}{
		{"library", "/games/1942/library", func(*testing.T, *Server) string { return "platform_id=6" }},
		{"wishlist", "/games/1942/wishlist", func(*testing.T, *Server) string { return "" }},
		{"list", "/games/1942/lists", func(t *testing.T, server *Server) string {
			return "list_id=" + strconv.FormatInt(createTestGameList(t, server, "RPGs"), 10)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}

			w := postForm(t, server, tt.path, tt.body(t, server))
			if w.Code != http.StatusSeeOther {
				t.Fatalf("POST %s status = %d, want %d", tt.path, w.Code, http.StatusSeeOther)
			}

			details, err := server.store.GetGame(t.Context(), testUserID, 1942)
			if err != nil {
				t.Fatalf("GetGame() failed: %v", err)
			}
			if len(details.Platforms) != 7 {
				t.Errorf("POST %s platforms = %d, want %d", tt.path, len(details.Platforms), 7)
			}
		})
	}
}

func TestHandleRemoveFromLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/library/remove", "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/")

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, "Add to library")
}

func TestHandleRemoveFromLibraryTwice(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	for i := range 2 {
		w := postForm(t, server, "/games/1942/library/remove", "")
		if w.Code != http.StatusSeeOther {
			t.Errorf("call %d status = %d, want %d", i+1, w.Code, http.StatusSeeOther)
		}
	}
}

func TestHandleRemoveFromLibraryNonNumericID(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	w := postForm(t, server, "/games/abc/library/remove", "")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestParseLibraryQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		query         string
		wantOK        bool
		wantStatuses  []database.GameStatus
		wantGenre     int64
		wantSort      sortSelection
		wantSelecting bool
	}{
		{
			name:         "defaults",
			query:        "",
			wantOK:       true,
			wantStatuses: []database.GameStatus{},
			wantSort:     sortSelection{"title", "asc"},
		},
		{
			name:         "statuses and sort",
			query:        "status=backlog&status=&status=completed&sort=added",
			wantOK:       true,
			wantStatuses: []database.GameStatus{database.GameStatus("backlog"), database.GameStatus("completed")},
			wantSort:     sortSelection{"added", "desc"},
		},
		{
			name:         "sort and order",
			query:        "sort=finished&order=asc",
			wantOK:       true,
			wantStatuses: []database.GameStatus{},
			wantSort:     sortSelection{"finished", "asc"},
		},
		{name: "unknown status", query: "status=bogus"},
		{name: "one unknown status", query: "status=backlog&status=bogus"},
		{name: "unknown sort", query: "sort=bogus"},
		{name: "unknown order", query: "order=bogus"},
		{
			name:          "select mode",
			query:         "select=true",
			wantOK:        true,
			wantStatuses:  []database.GameStatus{},
			wantSort:      sortSelection{"title", "asc"},
			wantSelecting: true,
		},
		{name: "select false", query: "select=false"},
		{name: "select other", query: "select=yes"},
		{
			name:         "genre",
			query:        "genre=12",
			wantOK:       true,
			wantStatuses: []database.GameStatus{},
			wantGenre:    12,
			wantSort:     sortSelection{"title", "asc"},
		},
		{name: "invalid genre", query: "genre=abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
			}

			got, ok := parseLibraryQuery(values)
			if ok != tt.wantOK {
				t.Fatalf("parseLibraryQuery(%q) ok = %v, want %v", tt.query, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if !slices.Equal(got.Statuses, tt.wantStatuses) {
				t.Errorf("parseLibraryQuery(%q).Statuses = %v, want %v", tt.query, got.Statuses, tt.wantStatuses)
			}
			if got.Genre != tt.wantGenre {
				t.Errorf("parseLibraryQuery(%q).Genre = %d, want %d", tt.query, got.Genre, tt.wantGenre)
			}
			if got.Sort != tt.wantSort {
				t.Errorf("parseLibraryQuery(%q).Sort = %v, want %v", tt.query, got.Sort, tt.wantSort)
			}
			if got.Selecting != tt.wantSelecting {
				t.Errorf("parseLibraryQuery(%q).Selecting = %v, want %v", tt.query, got.Selecting, tt.wantSelecting)
			}
		})
	}
}

func TestLibraryQueryURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "normal",
			query: libraryQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}},
			want:  "/library?order=asc&sort=title",
		},
		{
			name:  "select mode",
			query: libraryQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}, Selecting: true},
			want:  "/library?order=asc&select=true&sort=title",
		},
		{
			name: "select mode with statuses",
			query: libraryQuery{
				Statuses:  []database.GameStatus{database.GameStatusCompleted, database.GameStatusBacklog},
				Sort:      sortSelection{Field: "added", Order: sortOrderDesc},
				Selecting: true,
			},
			want: "/library?order=desc&select=true&sort=added&status=backlog&status=completed",
		},
		{
			name: "genre",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusPlaying},
				Genre:    12,
				Sort:     sortSelection{Field: "title", Order: sortOrderAsc},
			},
			want: "/library?genre=12&order=asc&sort=title&status=playing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.URL(); got != tt.want {
				t.Errorf("URL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLibraryQueryOrderToggleURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "ascending becomes descending",
			query: libraryQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}},
			want:  "/library?order=desc&sort=title",
		},
		{
			name: "descending becomes ascending and keeps statuses",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusBacklog},
				Sort:     sortSelection{Field: "started", Order: sortOrderDesc},
			},
			want: "/library?order=asc&sort=started&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.OrderToggleURL(); got != tt.want {
				t.Errorf("OrderToggleURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLibraryQuerySelectToggleURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "switch on",
			query: libraryQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}},
			want:  "/library?order=asc&select=true&sort=title",
		},
		{
			name: "switch off",
			query: libraryQuery{
				Statuses:  []database.GameStatus{database.GameStatusBacklog},
				Sort:      sortSelection{Field: "title", Order: sortOrderAsc},
				Selecting: true,
			},
			want: "/library?order=asc&sort=title&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.query.Selecting
			if got := tt.query.SelectToggleURL(); got != tt.want {
				t.Errorf("SelectToggleURL() = %q, want %q", got, tt.want)
			}
			if tt.query.Selecting != before {
				t.Errorf("Selecting after SelectToggleURL() = %v, want %v", tt.query.Selecting, before)
			}
		})
	}
}

func TestLibraryQueryEditURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "without statuses",
			query: libraryQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}},
			want:  "/library/edit?order=asc&sort=title",
		},
		{
			name: "select mode dropped",
			query: libraryQuery{
				Statuses:  []database.GameStatus{database.GameStatusBacklog},
				Sort:      sortSelection{Field: "added", Order: sortOrderDesc},
				Selecting: true,
			},
			want: "/library/edit?order=desc&sort=added&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.EditURL(); got != tt.want {
				t.Errorf("EditURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLibraryQueryStatusToggles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		query      libraryQuery
		status     database.GameStatus
		wantActive bool
		wantHref   string
	}{
		{
			name:     "no filter adds the status",
			query:    libraryQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}},
			status:   database.GameStatusShelved,
			wantHref: "/library?order=asc&sort=title&status=shelved",
		},
		{
			name: "adds the status in the fixed order",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusShelved},
				Sort:     sortSelection{Field: "added", Order: sortOrderDesc},
			},
			status:   database.GameStatusBacklog,
			wantHref: "/library?order=desc&sort=added&status=backlog&status=shelved",
		},
		{
			name: "removes an active status",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusShelved, database.GameStatusBacklog},
				Sort:     sortSelection{Field: "title", Order: sortOrderAsc},
			},
			status:     database.GameStatusShelved,
			wantActive: true,
			wantHref:   "/library?order=asc&sort=title&status=backlog",
		},
		{
			name: "removing the last status shows all",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusPlaying},
				Sort:     sortSelection{Field: "title", Order: sortOrderAsc},
			},
			status:     database.GameStatusPlaying,
			wantActive: true,
			wantHref:   "/library?order=asc&sort=title",
		},
		{
			name: "duplicate statuses appear once",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusPlaying, database.GameStatusPlaying},
				Sort:     sortSelection{Field: "title", Order: sortOrderAsc},
			},
			status:   database.GameStatusBacklog,
			wantHref: "/library?order=asc&sort=title&status=backlog&status=playing",
		},
		{
			name:     "keeps select mode",
			query:    libraryQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}, Selecting: true},
			status:   database.GameStatusBacklog,
			wantHref: "/library?order=asc&select=true&sort=title&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			toggles := tt.query.StatusToggles()
			i := slices.IndexFunc(toggles, func(toggle libraryStatusToggle) bool { return toggle.Status == tt.status })
			if i == -1 {
				t.Fatalf("StatusToggles() has no toggle for %q", tt.status)
			}
			if toggles[i].Active != tt.wantActive {
				t.Errorf("StatusToggles()[%q].Active = %v, want %v", tt.status, toggles[i].Active, tt.wantActive)
			}
			if toggles[i].Href != tt.wantHref {
				t.Errorf("StatusToggles()[%q].Href = %q, want %q", tt.status, toggles[i].Href, tt.wantHref)
			}
		})
	}
}

// TestLibraryQueryStatusTogglesKeepsQuery checks that StatusToggles does not change the statuses of the query.
func TestLibraryQueryStatusTogglesKeepsQuery(t *testing.T) {
	t.Parallel()
	// The query slice has room for one more status, so an append without a copy writes into backing[1].
	backing := []database.GameStatus{database.GameStatusShelved, database.GameStatusCompleted}
	libraryQuery{Statuses: backing[:1], Sort: librarySorts.Default()}.StatusToggles()

	want := []database.GameStatus{database.GameStatusShelved, database.GameStatusCompleted}
	if !slices.Equal(backing, want) {
		t.Errorf("statuses after StatusToggles() = %v, want %v", backing, want)
	}
}

func TestFilterLibrary(t *testing.T) {
	t.Parallel()
	entries := func() []database.LibraryEntry {
		e := entryBuilder()
		return []database.LibraryEntry{
			e("A", database.GameStatusPlaying, nil, nil),
			e("B", database.GameStatusBacklog, nil, nil),
			e("C", database.GameStatusPlaying, nil, nil),
			e("D", "", nil, nil),
		}
	}

	tests := []struct {
		name     string
		statuses []database.GameStatus
		want     []string
	}{
		{"matching status", []database.GameStatus{database.GameStatusPlaying}, []string{"A", "C"}},
		{"no statuses returns all", nil, []string{"A", "B", "C", "D"}},
		{"status nobody has", []database.GameStatus{database.GameStatusRetired}, []string{}},
		{
			"several statuses",
			[]database.GameStatus{database.GameStatusPlaying, database.GameStatusBacklog},
			[]string{"A", "B", "C"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := titles(filterLibrary(entries(), tt.statuses))
			if !slices.Equal(got, tt.want) {
				t.Errorf("filterLibrary(%v) = %v, want %v", tt.statuses, got, tt.want)
			}
		})
	}
}

func TestLibraryGenreURL(t *testing.T) {
	t.Parallel()
	want := "/library?genre=12&order=asc&sort=title"
	if got := libraryGenreURL(12); got != want {
		t.Errorf("libraryGenreURL(12) = %q, want %q", got, want)
	}
}

func TestGamePageRemoveLabel(t *testing.T) {
	t.Parallel()
	labels := []string{"Remove from library", "Remove from wishlist"}
	tests := []struct {
		name   string
		setup  func(t *testing.T, server *Server)
		igdbID int64
		want   string
	}{
		{"library game", func(t *testing.T, server *Server) { addTestGame(t, server) }, 1942, "Remove from library"},
		{"library dlc", func(t *testing.T, server *Server) {
			fake := addTestGameWithDLCs(t, server)
			if w := postAddTestDLC(t, server, fake); w.Code != http.StatusSeeOther {
				t.Fatalf("add dlc to library status = %d, want %d", w.Code, http.StatusSeeOther)
			}
		}, 12503, "Remove from library"},
		{"wishlisted game", func(t *testing.T, server *Server) { wishlistTestGame(t, server) }, 1942, "Remove from wishlist"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			tt.setup(t, server)

			w := getGamePage(t, server, tt.igdbID)
			for _, label := range labels {
				if label == tt.want {
					assertBodyContains(t, w, label)
				} else {
					assertBodyNotContains(t, w, label)
				}
			}
		})
	}
}
