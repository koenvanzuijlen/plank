package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// TestHandleGameListsRendersCards checks that the overview shows a card per list with its link and its game count.
func TestHandleGameListsRendersCards(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	rpgs := createTestGameList(t, server, "RPGs")
	addToTestGameList(t, server, rpgs)
	createTestGameList(t, server, "Co-op")

	w := getPage(t, server, "/lists")
	assertBodyContains(t, w, `href="/lists/1"`)
	assertBodyContains(t, w, `RPGs`)
	assertBodyContains(t, w, `1 game`)
	assertBodyContains(t, w, `href="/lists/2"`)
	assertBodyContains(t, w, `0 games`)
}

func TestHandleGameListsEmpty(t *testing.T) {
	t.Parallel()
	w := getPage(t, newTestServer(t), "/lists")
	assertBodyContains(t, w, `You have no lists yet.`)
}

// TestHandleCreateGameList checks which new lists are created, and that a failed create adds no list.
func TestHandleCreateGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		existing     string
		body         string
		wantStatus   int
		wantLocation string
		wantNames    []string
	}{
		{
			name:         "name only",
			body:         "name=RPGs",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1",
			wantNames:    []string{"RPGs"},
		},
		{
			name:         "with description",
			body:         "name=RPGs&description=Long+games",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1",
			wantNames:    []string{"RPGs"},
		},
		{
			name:         "spaces",
			body:         "name=+RPGs+",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1",
			wantNames:    []string{"RPGs"},
		},
		{name: "empty name", body: "name=+", wantStatus: http.StatusBadRequest, wantNames: []string{}},
		{
			name:       "name too long",
			body:       "name=" + strings.Repeat("a", 101),
			wantStatus: http.StatusBadRequest,
			wantNames:  []string{},
		},
		{
			name:       "description too long",
			body:       "name=RPGs&description=" + strings.Repeat("a", 1001),
			wantStatus: http.StatusBadRequest,
			wantNames:  []string{},
		},
		{
			name:       "name taken",
			existing:   "RPGs",
			body:       "name=rpgs",
			wantStatus: http.StatusBadRequest,
			wantNames:  []string{"RPGs"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if tt.existing != "" {
				createTestGameList(t, server, tt.existing)
			}

			w := postForm(t, server, "/lists", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("POST /lists status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			summaries, err := server.store.ListGameLists(t.Context(), testUserID)
			if err != nil {
				t.Fatalf("ListGameLists() failed: %v", err)
			}
			names := []string{}
			for _, s := range summaries {
				names = append(names, s.List.Name)
			}
			if !slices.Equal(names, tt.wantNames) {
				t.Errorf("ListGameLists() names = %v, want %v", names, tt.wantNames)
			}
		})
	}
}

func TestHandleCreateGameListDescription(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	w := postForm(t, server, "/lists", "name=RPGs&description=Long+games")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST /lists status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	list, err := server.store.GetGameList(t.Context(), testUserID, 1)
	if err != nil {
		t.Fatalf("GetGameList() failed: %v", err)
	}
	if got := derefOrNil(list.Description); got != "Long games" {
		t.Errorf("GetGameList() Description = %v, want %q", got, "Long games")
	}
}

// TestHandleCreateGameListNameTaken checks that a name of another list shows the message and the typed name.
func TestHandleCreateGameListNameTaken(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	createTestGameList(t, server, "RPGs")

	w := postForm(t, server, "/lists", "name=rpgs")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /lists status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	assertBodyContains(t, w, `You already have a list with this name`)
	assertBodyContains(t, w, `value="rpgs"`)
}

// TestHandleGameList checks the status of the list page for valid and invalid requests.
func TestHandleGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		path       string
		otherUser  bool
		wantStatus int
	}{
		{name: "own list", path: "/lists/1", wantStatus: http.StatusOK},
		{name: "invalid ID", path: "/lists/abc", wantStatus: http.StatusNotFound},
		{name: "unknown list", path: "/lists/99", wantStatus: http.StatusNotFound},
		{name: "other user", path: "/lists/1", otherUser: true, wantStatus: http.StatusNotFound},
		{name: "invalid sort", path: "/lists/1?sort=bogus", wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if id := createTestGameList(t, server, "RPGs"); id != 1 {
				t.Fatalf("createTestGameList() = %d, want %d", id, 1)
			}
			var cookie *http.Cookie
			if tt.otherUser {
				_, cookie = addSignedInUser(t, server, "anna")
			}

			w := sendRequest(t, server, http.MethodGet, tt.path, "", cookie)
			if w.Code != tt.wantStatus {
				t.Errorf("GET %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
		})
	}
}

// TestHandleGameListShowsGames checks that the list page shows the games, the description and the link that
// reverses the order.
func TestHandleGameListShowsGames(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	list, err := server.store.CreateGameList(t.Context(), testUserID, database.GameListDetails{
		Name:        "RPGs",
		Description: new("Long games"),
	})
	if err != nil {
		t.Fatalf("CreateGameList() failed: %v", err)
	}
	addToTestGameList(t, server, list.ID)

	w := getPage(t, server, "/lists/1")
	assertBodyContains(t, w, `href="/games/1942"`)
	assertBodyContains(t, w, `Long games`)
	assertBodyContains(t, w, `href="/lists/1?order=asc&amp;sort=added"`)
}

// TestHandleGameListShowsStatusAndRating checks that the cards of a list show the status and the rating of a library
// game, and that select mode shows only the status.
func TestHandleGameListShowsStatusAndRating(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	if w := postForm(t, server, "/games/1942/details", "status=completed&rating=9"); w.Code != http.StatusSeeOther {
		t.Fatalf("update details status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	addToTestGameList(t, server, createTestGameList(t, server, "RPGs"))

	const (
		badge = `aria-label="Completed"`
		stars = `4.5 out of 5`
	)

	w := getPage(t, server, "/lists/1")
	assertBodyContains(t, w, badge)
	assertBodyContains(t, w, stars)

	w = getPage(t, server, "/lists/1?select=true")
	assertBodyContains(t, w, badge)
	assertBodyNotContains(t, w, stars)
}

// TestHandleGameListSelectMode checks that the list page links to select mode, and that select mode shows the
// checkboxes in the remove form, keeps select mode in the sort form, and returns to the same sort on Cancel.
func TestHandleGameListSelectMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		path    string
		want    []string
		wantNot []string
	}{
		{
			name: "normal mode",
			path: "/lists/1",
			want: []string{
				`<a class="button" href="/lists/1?order=desc&amp;select=true&amp;sort=added">Select</a>`,
				`href="/games/1942"`,
			},
			wantNot: []string{`class="select-form"`, `name="igdb_id"`},
		},
		{
			name: "select mode",
			path: "/lists/1?select=true&sort=title",
			want: []string{
				`action="/lists/1/remove?order=asc&amp;sort=title"`,
				`name="igdb_id" value="1942"`,
				`<input type="hidden" name="select" value="true">`,
				`<a class="text-muted" href="/lists/1?order=asc&amp;sort=title">Cancel</a>`,
				`data-selection-tools hidden`,
			},
			wantNot: []string{`href="/games/1942"`, `>Select</a>`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			listID := createTestGameList(t, server, "RPGs")
			addToTestGameList(t, server, listID)

			w := getPage(t, server, tt.path)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tt.path, w.Code, http.StatusOK)
			}
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// TestHandleGameListSelectModeEmpty checks that an empty list has no "Select" link, and that select mode of an empty
// list shows the empty message without the remove form.
func TestHandleGameListSelectModeEmpty(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	createTestGameList(t, server, "RPGs")

	w := getPage(t, server, "/lists/1")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /lists/1 status = %d, want %d", w.Code, http.StatusOK)
	}
	assertBodyNotContains(t, w, `>Select</a>`)

	w = getPage(t, server, "/lists/1?select=true")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /lists/1?select=true status = %d, want %d", w.Code, http.StatusOK)
	}
	assertBodyContains(t, w, `This list is empty.`)
	assertBodyNotContains(t, w, `class="select-form"`)
}

// TestHandleGameListRemoveForm checks that the remove form of a card sends the URL of the page with its sort as next.
func TestHandleGameListRemoveForm(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	listID := createTestGameList(t, server, "RPGs")
	addToTestGameList(t, server, listID)

	w := getPage(t, server, "/lists/1?sort=title")
	form := formByAction(t, w, "/games/1942/lists/1/remove")
	for _, want := range []string{`name="next"`, `value="/lists/1?order=asc&amp;sort=title"`} {
		if !strings.Contains(form, want) {
			t.Errorf("remove form = %q, want it to contain %q", form, want)
		}
	}
}

// TestHandleUpdateGameList checks which edits of a list succeed, and that a failed edit keeps the stored name.
func TestHandleUpdateGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		path         string
		body         string
		wantStatus   int
		wantLocation string
		wantName     string
	}{
		{
			name:         "rename",
			path:         "/lists/1",
			body:         "name=Role-playing&description=Long",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1",
			wantName:     "Role-playing",
		},
		{
			name:         "spaces",
			path:         "/lists/1",
			body:         "name=+RPGs+",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1",
			wantName:     "RPGs",
		},
		{name: "empty name", path: "/lists/1", body: "name=", wantStatus: http.StatusBadRequest, wantName: "RPGs"},
		{
			name:       "name too long",
			path:       "/lists/1",
			body:       "name=" + strings.Repeat("a", 101),
			wantStatus: http.StatusBadRequest,
			wantName:   "RPGs",
		},
		{
			name:       "description too long",
			path:       "/lists/1",
			body:       "name=RPGs&description=" + strings.Repeat("a", 1001),
			wantStatus: http.StatusBadRequest,
			wantName:   "RPGs",
		},
		{name: "name taken", path: "/lists/1", body: "name=co-op", wantStatus: http.StatusBadRequest, wantName: "RPGs"},
		{name: "unknown list", path: "/lists/99", body: "name=Mine", wantStatus: http.StatusNotFound, wantName: "RPGs"},
		{name: "invalid ID", path: "/lists/abc", body: "name=Mine", wantStatus: http.StatusNotFound, wantName: "RPGs"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			createTestGameList(t, server, "RPGs")
			createTestGameList(t, server, "Co-op")

			w := postForm(t, server, tt.path, tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("POST %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			list, err := server.store.GetGameList(t.Context(), testUserID, 1)
			if err != nil {
				t.Fatalf("GetGameList() failed: %v", err)
			}
			if list.Name != tt.wantName {
				t.Errorf("GetGameList() Name = %q, want %q", list.Name, tt.wantName)
			}
		})
	}
}

// TestHandleUpdateGameListNameTaken checks that a name of another list shows the edit form open, with the message and
// the typed name.
func TestHandleUpdateGameListNameTaken(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	createTestGameList(t, server, "RPGs")
	createTestGameList(t, server, "Co-op")

	w := postForm(t, server, "/lists/1", "name=co-op")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /lists/1 status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	assertBodyContains(t, w, `You already have a list with this name`)
	assertBodyContains(t, w, `<details class="action-row__panel" name="game-list-actions" open>`)
	assertBodyContains(t, w, `value="co-op"`)
}

// TestHandleDeleteGameList checks that a delete removes the list, that a repeated delete counts as success, and that a
// delete never removes a list of another user.
func TestHandleDeleteGameList(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	ctx := t.Context()
	createTestGameList(t, server, "RPGs")
	anna, _ := addSignedInUser(t, server, "anna")
	mine, err := server.store.CreateGameList(ctx, anna.ID, database.GameListDetails{Name: "Mine"})
	if err != nil {
		t.Fatalf("CreateGameList(Mine) failed: %v", err)
	}
	if mine.ID != 2 {
		t.Fatalf("CreateGameList(Mine) ID = %d, want %d", mine.ID, 2)
	}

	for _, step := range []string{"delete", "delete again"} {
		w := postForm(t, server, "/lists/1/delete", "")
		if w.Code != http.StatusSeeOther {
			t.Errorf("%s: status = %d, want %d", step, w.Code, http.StatusSeeOther)
		}
		assertLocation(t, w, "/lists")
	}
	if _, err := server.store.GetGameList(ctx, testUserID, 1); !errors.Is(err, database.ErrGameListNotFound) {
		t.Errorf("GetGameList(1) error = %v, want %v", err, database.ErrGameListNotFound)
	}

	w := postForm(t, server, "/lists/2/delete", "")
	if w.Code != http.StatusSeeOther {
		t.Errorf("delete other user's list: status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/lists")
	if _, err := server.store.GetGameList(ctx, anna.ID, 2); err != nil {
		t.Errorf("GetGameList(2) error = %v, want nil", err)
	}
}

// TestHandleRemoveGamesFromGameList checks the remove of the selected games: the status, the redirect to the list
// page with the same sort outside select mode, and the games that stay in the list.
func TestHandleRemoveGamesFromGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		otherUser    bool
		path         string
		body         string
		wantStatus   int
		wantLocation string
		wantIGDBIDs  []int64
	}{
		{
			name:         "two games",
			path:         "/lists/1/remove?sort=title&order=asc",
			body:         "igdb_id=1942&igdb_id=194662",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=asc&sort=title",
			wantIGDBIDs:  []int64{},
		},
		{
			name:         "one game",
			path:         "/lists/1/remove",
			body:         "igdb_id=1942",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=desc&sort=added",
			wantIGDBIDs:  []int64{194662},
		},
		{
			name:         "select mode dropped",
			path:         "/lists/1/remove?select=true",
			body:         "igdb_id=1942",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=desc&sort=added",
			wantIGDBIDs:  []int64{194662},
		},
		{
			name:         "unknown game",
			path:         "/lists/1/remove",
			body:         "igdb_id=999",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=desc&sort=added",
			wantIGDBIDs:  []int64{1942, 194662},
		},
		{
			name:         "other user",
			otherUser:    true,
			path:         "/lists/1/remove",
			body:         "igdb_id=1942",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=desc&sort=added",
			wantIGDBIDs:  []int64{1942, 194662},
		},
		{
			name:        "no games",
			path:        "/lists/1/remove",
			body:        "",
			wantStatus:  http.StatusBadRequest,
			wantIGDBIDs: []int64{1942, 194662},
		},
		{
			name:        "invalid IGDB ID",
			path:        "/lists/1/remove",
			body:        "igdb_id=abc",
			wantStatus:  http.StatusBadRequest,
			wantIGDBIDs: []int64{1942, 194662},
		},
		{
			name:        "invalid sort",
			path:        "/lists/1/remove?sort=bogus",
			body:        "igdb_id=1942",
			wantStatus:  http.StatusBadRequest,
			wantIGDBIDs: []int64{1942, 194662},
		},
		{
			name:        "invalid list ID",
			path:        "/lists/abc/remove",
			body:        "igdb_id=1942",
			wantStatus:  http.StatusNotFound,
			wantIGDBIDs: []int64{1942, 194662},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			listID := createTestGameList(t, server, "RPGs")
			addToTestGameList(t, server, listID)
			witcherIV := catalogGameFromIGDB(loadIGDBGames(t, "games_search.json")[0])
			if err := server.store.AddToGameList(t.Context(), testUserID, listID, witcherIV, time.Now().UTC()); err != nil {
				t.Fatalf("AddToGameList(%d) failed: %v", listID, err)
			}

			var w *httptest.ResponseRecorder
			if tt.otherUser {
				_, cookie := addSignedInUser(t, server, "anna")
				w = sendRequest(t, server, http.MethodPost, tt.path, tt.body, cookie)
			} else {
				w = postForm(t, server, tt.path, tt.body)
			}
			if w.Code != tt.wantStatus {
				t.Errorf("POST %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			entries, err := server.store.ListGameListEntries(t.Context(), testUserID, listID)
			if err != nil {
				t.Fatalf("ListGameListEntries() failed: %v", err)
			}
			got := []int64{}
			for _, entry := range entries {
				got = append(got, entry.Game.IgdbID)
			}
			if !slices.Equal(got, tt.wantIGDBIDs) {
				t.Errorf("games in list = %v, want %v", got, tt.wantIGDBIDs)
			}
		})
	}
}

// TestHandleAddToGameList checks which adds succeed, that a failed add puts no game in the list, and the redirect
// with and without next, where next never leaves the site.
func TestHandleAddToGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		path         string
		body         string
		gameErr      error
		wantStatus   int
		wantLocation string
		wantEntries  int
	}{
		{
			name:         "add",
			path:         "/games/1942/lists",
			body:         "list_id=1",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/games/1942#lists",
			wantEntries:  1,
		},
		{
			name:         "to next",
			path:         "/games/1942/lists",
			body:         "list_id=1&next=%2Fsearch%3Fq%3Dwitcher%23result-1942",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/search?q=witcher#result-1942",
			wantEntries:  1,
		},
		{
			name:         "next to another site",
			path:         "/games/1942/lists",
			body:         "list_id=1&next=https%3A%2F%2Fexample.com",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/",
			wantEntries:  1,
		},
		{name: "no list", path: "/games/1942/lists", body: "list_id=", wantStatus: http.StatusBadRequest},
		{name: "invalid list", path: "/games/1942/lists", body: "list_id=abc", wantStatus: http.StatusBadRequest},
		{name: "unknown list", path: "/games/1942/lists", body: "list_id=99", wantStatus: http.StatusNotFound},
		{name: "other user", path: "/games/1942/lists", body: "list_id=2", wantStatus: http.StatusNotFound},
		{name: "invalid IGDB ID", path: "/games/abc/lists", body: "list_id=1", wantStatus: http.StatusNotFound},
		{
			name:       "unknown game",
			path:       "/games/1942/lists",
			body:       "list_id=1",
			gameErr:    igdb.ErrGameNotFound,
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json"), gameErr: tt.gameErr}
			if id := createTestGameList(t, server, "RPGs"); id != 1 {
				t.Fatalf("createTestGameList() = %d, want %d", id, 1)
			}
			anna, _ := addSignedInUser(t, server, "anna")
			mine, err := server.store.CreateGameList(t.Context(), anna.ID, database.GameListDetails{Name: "Mine"})
			if err != nil || mine.ID != 2 {
				t.Fatalf("CreateGameList(Mine) = %d, %v, want 2, nil", mine.ID, err)
			}

			w := postForm(t, server, tt.path, tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("POST %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)
			if got := countTestGameListEntries(t, server, 1); got != tt.wantEntries {
				t.Errorf("entries in list 1 = %d, want %d", got, tt.wantEntries)
			}
		})
	}
}

// countTestGameListEntries returns the number of games in the list of the test user with listID. It fails the test if
// the entries cannot be read.
func countTestGameListEntries(t *testing.T, server *Server, listID int64) int {
	t.Helper()
	entries, err := server.store.ListGameListEntries(t.Context(), testUserID, listID)
	if err != nil {
		t.Fatalf("ListGameListEntries() failed: %v", err)
	}
	return len(entries)
}

// TestHandleAddToGameListTwice checks that adding a game that is already in the list counts as success.
func TestHandleAddToGameListTwice(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}
	createTestGameList(t, server, "RPGs")

	for _, step := range []string{"first add", "second add"} {
		w := postForm(t, server, "/games/1942/lists", "list_id=1")
		if w.Code != http.StatusSeeOther {
			t.Errorf("%s: status = %d, want %d", step, w.Code, http.StatusSeeOther)
		}
	}
	if got := countTestGameListEntries(t, server, 1); got != 1 {
		t.Errorf("entries in list 1 = %d, want %d", got, 1)
	}
}

// TestHandleRemoveFromGameList checks the redirect after a remove, with and without next, and that next never leaves
// the site.
func TestHandleRemoveFromGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		inList       bool
		path         string
		body         string
		wantStatus   int
		wantLocation string
		wantEntries  int
	}{
		{
			name:         "from game page",
			inList:       true,
			path:         "/games/1942/lists/1/remove",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/games/1942#lists",
		},
		{
			name:         "from list page",
			inList:       true,
			path:         "/games/1942/lists/1/remove",
			body:         "next=%2Flists%2F1%3Forder%3Ddesc%26sort%3Dadded",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=desc&sort=added",
		},
		{
			name:         "other site",
			inList:       true,
			path:         "/games/1942/lists/1/remove",
			body:         "next=https%3A%2F%2Fexample.com",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/",
		},
		{
			name:         "not in list",
			path:         "/games/1942/lists/1/remove",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/games/1942#lists",
		},
		{
			name:        "invalid list ID",
			inList:      true,
			path:        "/games/1942/lists/abc/remove",
			wantStatus:  http.StatusNotFound,
			wantEntries: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			listID := createTestGameList(t, server, "RPGs")
			if tt.inList {
				addToTestGameList(t, server, listID)
			}

			w := postForm(t, server, tt.path, tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("POST %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)
			if got := countTestGameListEntries(t, server, listID); got != tt.wantEntries {
				t.Errorf("entries in list = %d, want %d", got, tt.wantEntries)
			}
		})
	}
}

// TestParseGameListQuery checks the defaults of the list page query, select mode, and that unknown values are
// rejected.
func TestParseGameListQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query         string
		wantOK        bool
		wantSort      sortSelection
		wantSelecting bool
	}{
		{query: "", wantOK: true, wantSort: sortSelection{"added", "desc"}, wantSelecting: false},
		{query: "sort=title", wantOK: true, wantSort: sortSelection{"title", "asc"}, wantSelecting: false},
		{query: "sort=released&order=desc", wantOK: true, wantSort: sortSelection{"released", "desc"}, wantSelecting: false},
		{query: "sort=bogus", wantOK: false},
		{query: "order=bogus", wantOK: false},
		{query: "select=true", wantOK: true, wantSort: sortSelection{"added", "desc"}, wantSelecting: true},
		{query: "select=yes", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
			}

			got, ok := parseGameListQuery(5, values)
			if ok != tt.wantOK {
				t.Fatalf("parseGameListQuery(%q) ok = %v, want %v", tt.query, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			want := gameListQuery{ListID: 5, Sort: tt.wantSort, Selecting: tt.wantSelecting}
			if got != want {
				t.Errorf("parseGameListQuery(%q) = %+v, want %+v", tt.query, got, want)
			}
		})
	}
}

// TestGameListQueryURL checks the URLs that a list page query builds, in and outside select mode.
func TestGameListQueryURL(t *testing.T) {
	t.Parallel()
	added := sortSelection{Field: "added", Order: sortOrderDesc}
	title := sortSelection{Field: "title", Order: sortOrderAsc}
	tests := []struct {
		name   string
		query  gameListQuery
		method func(gameListQuery) string
		want   string
	}{
		{
			name:   "URL",
			query:  gameListQuery{ListID: 5, Sort: added, Selecting: false},
			method: gameListQuery.URL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "URL in select mode",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: true},
			method: gameListQuery.URL,
			want:   "/lists/5?order=asc&select=true&sort=title",
		},
		{
			name:   "order toggle",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: false},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&sort=title",
		},
		{
			name:   "order toggle in select mode",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: true},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=title",
		},
		{
			name:   "select on",
			query:  gameListQuery{ListID: 5, Sort: added, Selecting: false},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=added",
		},
		{
			name:   "select off",
			query:  gameListQuery{ListID: 5, Sort: added, Selecting: true},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "remove",
			query:  gameListQuery{ListID: 5, Sort: title, Selecting: true},
			method: gameListQuery.RemoveURL,
			want:   "/lists/5/remove?order=asc&sort=title",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.method(tt.query); got != tt.want {
				t.Errorf("method(%+v) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}
