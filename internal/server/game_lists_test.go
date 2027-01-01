package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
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

// TestHandleCreateGameList checks which new lists are created, and that a failed create adds no list.
func TestHandleCreateGameList(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		existing        string
		body            string
		wantStatus      int
		wantLocation    string
		wantNames       []string
		wantDescription string
	}{
		{
			name:            "with description",
			body:            "name=RPGs&description=Long+games",
			wantStatus:      http.StatusSeeOther,
			wantLocation:    "/lists/1",
			wantNames:       []string{"RPGs"},
			wantDescription: "Long games",
		},
		{
			name:         "spaces",
			body:         "name=+RPGs+",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1",
			wantNames:    []string{"RPGs"},
		},
		{
			name:         "longest name",
			body:         "name=" + strings.Repeat("é", 100),
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1",
			wantNames:    []string{strings.Repeat("é", 100)},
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
			description := ""
			for _, s := range summaries {
				names = append(names, s.List.Name)
				description = derefOrZero(s.List.Description)
			}
			if !slices.Equal(names, tt.wantNames) {
				t.Errorf("ListGameLists() names = %v, want %v", names, tt.wantNames)
			}
			if description != tt.wantDescription {
				t.Errorf("ListGameLists() description = %q, want %q", description, tt.wantDescription)
			}
		})
	}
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

// TestHandleGameListShowsGames checks that the list page shows the games with their status, the description, and the
// links that reverse the order and open select mode.
func TestHandleGameListShowsGames(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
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
	assertBodyContains(t, w, `aria-label="Backlog"`)
	assertBodyContains(t, w, `Long games`)
	assertBodyContains(t, w, `href="/lists/1?order=desc&amp;sort=title"`)
	assertBodyContains(t, w, `href="/lists/1?order=asc&amp;select=true&amp;sort=title">Select</a>`)
}

// TestHandleGameListFiltersByTitle checks that the title filter hides the other games, and that an empty list and a
// filter without matches each show their own message.
func TestHandleGameListFiltersByTitle(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	listID := createTestGameList(t, server, "RPGs")

	w := getPage(t, server, "/lists/1?q=wild")
	assertBodyContains(t, w, "This list is empty.")

	addToTestGameList(t, server, listID)
	witcher4 := catalogGameFromIGDB(loadIGDBGames(t, "games_search.json")[0])
	if err := server.store.AddToGameList(t.Context(), testUserID, listID, witcher4, time.Now().UTC()); err != nil {
		t.Fatalf("AddToGameList(%d) failed: %v", listID, err)
	}

	w = getPage(t, server, "/lists/1?q=wild")
	assertBodyContains(t, w, `name="q" value="wild"`)
	assertBodyContains(t, w, `href="/games/1942"`)
	assertBodyNotContains(t, w, `href="/games/194662"`)

	w = getPage(t, server, "/lists/1?q=zelda")
	assertBodyContains(t, w, "No games match the filter.")
	assertBodyNotContains(t, w, "This list is empty.")
}

// TestHandleGameListSelectMode checks that select mode shows the checkbox of a game, that the remove form and the
// Cancel link keep the sort, and that the sort form shows the sort and keeps select mode.
func TestHandleGameListSelectMode(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addToTestGameList(t, server, createTestGameList(t, server, "RPGs"))

	w := getPage(t, server, "/lists/1?select=true&sort=added")
	for _, want := range []string{
		`action="/lists/1/remove?order=desc&amp;sort=added"`,
		`name="igdb_id" value="1942"`,
		`<input type="hidden" name="select" value="true">`,
		`<option value="added" selected>`,
		`href="/lists/1?order=desc&amp;sort=added">Cancel</a>`,
	} {
		assertBodyContains(t, w, want)
	}
}

// TestGameListSelectModeEnter checks that the first submit button of the remove form is disabled. Enter on a checkbox
// uses that button, and would otherwise remove the selected games without the confirm.
func TestGameListSelectModeEnter(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addToTestGameList(t, server, createTestGameList(t, server, "RPGs"))

	w := getPage(t, server, "/lists/1?select=true")
	form := formByAction(t, w, "/lists/1/remove?order=asc&amp;sort=title")
	button := regexp.MustCompile(`<button[^>]* type="submit"[^>]*>`).FindString(form)
	if !strings.Contains(button, " disabled") {
		t.Errorf("first submit button = %q, want it disabled", button)
	}
}

// TestHandleGameListRemoveForm checks that the remove form of a card sends the URL of the page with its sort as next.
func TestHandleGameListRemoveForm(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	listID := createTestGameList(t, server, "RPGs")
	addToTestGameList(t, server, listID)

	w := getPage(t, server, "/lists/1?sort=added")
	form := formByAction(t, w, "/games/1942/lists/1/remove")
	for _, want := range []string{`name="next"`, `value="/lists/1?order=desc&amp;sort=added"`} {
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

// TestHandleUpdateGameListNameTaken checks that a name of another list shows the message and the typed name in the edit
// form. The mark of the message opens the dialog of the form (see dialog.ts).
func TestHandleUpdateGameListNameTaken(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	createTestGameList(t, server, "RPGs")
	createTestGameList(t, server, "Co-op")

	w := postForm(t, server, "/lists/1", "name=co-op")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /lists/1 status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	assertBodyContains(t, w, `<dialog class="dialog" id="edit-list"`)
	form := formByAction(t, w, "/lists/1")
	for _, want := range []string{`data-form-error`, `You already have a list with this name`, `value="co-op"`} {
		if !strings.Contains(form, want) {
			t.Errorf("edit form does not contain %q", want)
		}
	}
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
			path:         "/lists/1/remove?sort=added&order=desc",
			body:         "igdb_id=1942&igdb_id=194662",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=desc&sort=added",
			wantIGDBIDs:  []int64{},
		},
		{
			name:         "select mode dropped",
			path:         "/lists/1/remove?select=true",
			body:         "igdb_id=1942",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=asc&sort=title",
			wantIGDBIDs:  []int64{194662},
		},
		{
			name:         "unknown game",
			path:         "/lists/1/remove",
			body:         "igdb_id=999",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=asc&sort=title",
			wantIGDBIDs:  []int64{1942, 194662},
		},
		{
			name:         "other user",
			otherUser:    true,
			path:         "/lists/1/remove",
			body:         "igdb_id=1942",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/lists/1?order=asc&sort=title",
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
// with and without next.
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

// TestHandleRemoveFromGameList checks the redirect after a remove, with and without next.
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
		{query: "", wantOK: true, wantSort: sortSelection{"title", "asc"}, wantSelecting: false},
		{query: "sort=added", wantOK: true, wantSort: sortSelection{"added", "desc"}, wantSelecting: false},
		{query: "sort=released&order=desc", wantOK: true, wantSort: sortSelection{"released", "desc"}, wantSelecting: false},
		{query: "sort=bogus", wantOK: false},
		{query: "order=bogus", wantOK: false},
		{query: "select=true", wantOK: true, wantSort: sortSelection{"title", "asc"}, wantSelecting: true},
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
			want := gameListQuery{ListID: 5, listQuery: listQuery{Sort: tt.wantSort}, Selecting: tt.wantSelecting}
			if got != want {
				t.Errorf("parseGameListQuery(%q) = %+v, want %+v", tt.query, got, want)
			}
		})
	}
}

// TestGameListQueryURL checks the URLs that a list page query builds, in and outside select mode.
func TestGameListQueryURL(t *testing.T) {
	t.Parallel()
	added := listQuery{Sort: sortSelection{Field: "added", Order: sortOrderDesc}}
	title := listQuery{Sort: sortSelection{Field: "title", Order: sortOrderAsc}}
	tests := []struct {
		name   string
		query  gameListQuery
		method func(gameListQuery) string
		want   string
	}{
		{
			name:   "URL",
			query:  gameListQuery{ListID: 5, listQuery: added, Selecting: false},
			method: gameListQuery.URL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "URL in select mode",
			query:  gameListQuery{ListID: 5, listQuery: title, Selecting: true},
			method: gameListQuery.URL,
			want:   "/lists/5?order=asc&select=true&sort=title",
		},
		{
			name:   "order toggle",
			query:  gameListQuery{ListID: 5, listQuery: title, Selecting: false},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&sort=title",
		},
		{
			name:   "order toggle in select mode",
			query:  gameListQuery{ListID: 5, listQuery: title, Selecting: true},
			method: gameListQuery.OrderToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=title",
		},
		{
			name:   "select on",
			query:  gameListQuery{ListID: 5, listQuery: added, Selecting: false},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&select=true&sort=added",
		},
		{
			name:   "select off",
			query:  gameListQuery{ListID: 5, listQuery: added, Selecting: true},
			method: gameListQuery.SelectToggleURL,
			want:   "/lists/5?order=desc&sort=added",
		},
		{
			name:   "remove",
			query:  gameListQuery{ListID: 5, listQuery: title, Selecting: true},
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
