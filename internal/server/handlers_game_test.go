package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// TestHandleGameListsSection checks what the section "Your lists" of the game page shows without lists, with a list
// that does not hold the game, and with a list that holds it.
func TestHandleGameListsSection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		createList bool
		addGame    bool
		want       []string
		notWant    []string
	}{
		{
			name:    "no lists",
			want:    []string{`You have no lists yet.`},
			notWant: []string{`action="/games/1942/lists"`},
		},
		{
			name:       "not in a list",
			createList: true,
			want:       []string{`Not in any of your lists.`, `action="/games/1942/lists"`},
			notWant:    []string{`action="/games/1942/lists/1/remove"`},
		},
		{
			name:       "in the list",
			createList: true,
			addGame:    true,
			want:       []string{`href="/lists/1"`, `action="/games/1942/lists/1/remove"`},
			notWant:    []string{`action="/games/1942/lists"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)
			if tt.createList {
				listID := createTestGameList(t, server, "RPGs")
				if tt.addGame {
					addToTestGameList(t, server, listID)
				}
			}

			w := getTestGamePage(t, server)
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
			for _, notWant := range tt.notWant {
				assertBodyNotContains(t, w, notWant)
			}
		})
	}
}

func TestHandleGameValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
	}{
		{"zero id", "/games/0"},
		{"negative id", "/games/-1"},
		{"string id", "/games/abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			w := httptest.NewRecorder()
			server.ServeHTTP(w, req)

			if w.Code != http.StatusNotFound {
				t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
			}
		})
	}
}

func TestHandleGameFromIGDB(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "The Witcher 3: Wild Hunt")
	assertBodyContains(t, w, "Add to library")
	assertBodyNotContains(t, w, `name="status"`)
	assertBodyContains(t, w, `<time datetime="2015-05-19">2015</time>`)
}

func TestHandleGameWithoutReleaseDate(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	game := loadIGDBGame(t, "game_by_id.json")
	game.FirstReleaseDate = 0
	server.igdbClient = &fakeIGDB{game: game}

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "The Witcher 3: Wild Hunt")
	// The update line always has a time element, so the test checks the release year element.
	assertBodyNotContains(t, w, "game-info__year")
}

func TestHandleGameCached(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}
	server.igdbClient = fake
	getTestGamePage(t, server)
	if fake.gameCalls != 1 {
		t.Fatalf("first view: GameByID() calls = %d, want %d", fake.gameCalls, 1)
	}

	fake.gameErr = errors.New("down")
	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "The Witcher 3: Wild Hunt")
	if fake.gameCalls != 1 {
		t.Errorf("second view: GameByID() calls = %d, want %d", fake.gameCalls, 1)
	}
}

func TestHandleGameUncachedIGDBError(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{gameErr: errors.New("down")}

	w := httptest.NewRecorder()
	server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/games/1942", nil))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHandleRefreshGame(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		path         string
		change       func(fake *fakeIGDB)
		wantStatus   int
		wantLocation string
	}{
		{"invalid ID", "/games/abc/refresh", func(*fakeIGDB) {}, http.StatusNotFound, ""},
		{"unknown to IGDB", "/games/1942/refresh", func(f *fakeIGDB) { f.gameErr = igdb.ErrGameNotFound },
			http.StatusNotFound, ""},
		{"IGDB fails", "/games/1942/refresh", func(f *fakeIGDB) { f.gameErr = errors.New("down") },
			http.StatusInternalServerError, ""},
		{"DLC fail", "/games/1942/refresh", func(f *fakeIGDB) { f.dlcsErr = errors.New("down") },
			http.StatusInternalServerError, ""},
		{"success", "/games/1942/refresh", func(*fakeIGDB) {}, http.StatusSeeOther, "/games/1942"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			fake := addStaleTestGame(t, server)
			tt.change(fake)

			w := postForm(t, server, tt.path, "")
			if w.Code != tt.wantStatus {
				t.Errorf("POST %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
			if got := w.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("POST %s Location = %q, want %q", tt.path, got, tt.wantLocation)
			}
		})
	}
}

func TestHandleRefreshGameSaves(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addStaleTestGame(t, server)
	fake.dlcs = loadIGDBGames(t, "dlcs.json")

	if w := postForm(t, server, "/games/1942/refresh", ""); w.Code != http.StatusSeeOther {
		t.Fatalf("POST /games/1942/refresh status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	details := getTestGame(t, server)
	if details.Game.Title != "The Witcher 3: Wild Hunt" {
		t.Errorf("refresh title = %v, want %v", details.Game.Title, "The Witcher 3: Wild Hunt")
	}
	if !details.Game.FetchedAt.Equal(refreshTime) {
		t.Errorf("refresh FetchedAt = %v, want %v", details.Game.FetchedAt, refreshTime)
	}
	if details.Game.DlcsFetchedAt == nil {
		t.Fatalf("refresh DlcsFetchedAt = nil, want %v", refreshTime)
	}
	if !details.Game.DlcsFetchedAt.Equal(refreshTime) {
		t.Errorf("refresh DlcsFetchedAt = %v, want %v", *details.Game.DlcsFetchedAt, refreshTime)
	}
	if len(details.DLCs) != 8 {
		t.Errorf("refresh DLCs = %d, want %d", len(details.DLCs), 8)
	}
	if fake.dlcsCalls != 1 {
		t.Errorf("refresh DLCs() calls = %d, want %d", fake.dlcsCalls, 1)
	}
}

func TestHandleRefreshGameDLC(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addStaleTestGame(t, server)
	fake.game = loadIGDBGame(t, "game_by_id_dlc.json")

	w := postForm(t, server, "/games/13166/refresh", "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST /games/13166/refresh status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/13166")
	if fake.dlcsCalls != 0 {
		t.Errorf("refresh DLCs() calls = %d, want %d", fake.dlcsCalls, 0)
	}
}

func TestHandleGameUpdatedAt(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addStaleTestGame(t, server)
	zone := "Europe/Amsterdam"
	if err := server.store.SetUserTimeZone(t.Context(), testUserID, &zone); err != nil {
		t.Fatalf("SetUserTimeZone() failed: %v", err)
	}

	w := getTestGamePage(t, server)
	// On 1 November 2026 Amsterdam is at UTC+1, so staleTime (04:00 UTC) shows as 05:00.
	assertBodyContains(t, w,
		`Updated from IGDB on <time datetime="2026-11-01T05:00:00+01:00">1 November 2026, 05:00</time>`)
	assertBodyContains(t, w, `action="/games/1942/refresh"`)
}

func TestHandleGameDLCParentInLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGame(t, server)
	fake.game = loadIGDBGame(t, "game_by_id_dlc.json")

	w := getGamePage(t, server, 13166)
	assertBodyContains(t, w, `action="/games/13166/library"`)
	assertBodyContains(t, w, "Add to library")
}

func TestHandleGameDLCParentNotInLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}
	server.igdbClient = fake
	getTestGamePage(t, server)
	fake.game = loadIGDBGame(t, "game_by_id_dlc.json")

	w := getGamePage(t, server, 13166)
	assertBodyContains(t, w, "The Witcher 3: Wild Hunt - Blood and Wine")
	assertBodyNotContains(t, w, `action="/games/13166/library"`)
	assertBodyNotContains(t, w, "Add to library")
}

// TestHandleGameDLCWithoutBaseGame checks that the page of a DLC leaves out the section "DLC" when its base game is not
// in the catalog, and when IGDB has no base game for it.
func TestHandleGameDLCWithoutBaseGame(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		game      igdb.Game
		igdbID    int64
		wantTitle string
	}{
		{
			"base game not in the catalog",
			loadIGDBGame(t, "game_by_id_dlc.json"),
			13166,
			"The Witcher 3: Wild Hunt - Blood and Wine",
		},
		{"no base game in IGDB", igdb.Game{ID: 500, Name: "Episode", GameType: 1}, 500, "Episode"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{game: tt.game}

			w := getGamePage(t, server, tt.igdbID)
			assertBodyContains(t, w, tt.wantTitle)
			assertBodyContains(t, w, "<p>Not in your library.</p>")
			assertBodyNotContains(t, w, "<h2>DLC</h2>")
		})
	}
}

func TestHandleGameNotInIGDB(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{gameErr: igdb.ErrGameNotFound}

	req := httptest.NewRequest(http.MethodGet, "/games/999999", nil)
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestNewGamePage checks which add forms the game page offers for each kind of game and each place of the game.
func TestNewGamePage(t *testing.T) {
	t.Parallel()
	mainGame := dbgen.Game{IgdbID: 100, GameType: int64(igdb.GameTypeMain)}
	dlc := dbgen.Game{IgdbID: 201, GameType: int64(igdb.GameTypeDLCAddon)}

	tests := []struct {
		name          string
		overview      database.GameOverview
		wantLibrary   bool
		wantWishlist  bool
		wantDLCAdding bool
	}{
		{"standalone game, in neither", database.GameOverview{Game: mainGame}, true, true, false},
		{"standalone game, wishlisted", database.GameOverview{Game: mainGame, Wishlisted: true}, true, false, false},
		{"standalone game, in the library", database.GameOverview{Game: mainGame, InLibrary: true}, false, false, false},
		{
			"DLC, base game in the library",
			database.GameOverview{Game: dlc, Parent: &mainGame, ParentInLibrary: true},
			false, false, true,
		},
		{
			"DLC, base game not in the library",
			database.GameOverview{Game: dlc, Parent: &mainGame},
			false, false, false,
		},
		{
			"DLC in the library",
			database.GameOverview{Game: dlc, InLibrary: true, Parent: &mainGame, ParentInLibrary: true},
			false, false, false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := newGamePage(tt.overview, nil, nil, time.UTC)
			if page.CanAddToLibrary != tt.wantLibrary {
				t.Errorf("CanAddToLibrary = %v, want %v", page.CanAddToLibrary, tt.wantLibrary)
			}
			if page.CanAddToWishlist != tt.wantWishlist {
				t.Errorf("CanAddToWishlist = %v, want %v", page.CanAddToWishlist, tt.wantWishlist)
			}
			if page.CanAddDLC != tt.wantDLCAdding {
				t.Errorf("CanAddDLC = %v, want %v", page.CanAddDLC, tt.wantDLCAdding)
			}
		})
	}
}

func TestHandleGameInLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/details", "status=completed&rating=9")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, "The Witcher 3: Wild Hunt")
	assertBodyContains(t, w, "PC (Microsoft Windows)")
	assertBodyContains(t, w, `name="status" value="completed" checked`)
}

// TestHandleGameRatingInputChecked checks that the rating input of the game page checks the saved rating.
func TestHandleGameRatingInputChecked(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		rating string
		want   string
	}{
		{"rated", "9", `name="rating" value="9" checked`},
		{"unrated", "", `name="rating" value="" checked`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			w := postForm(t, server, "/games/1942/details", "status=completed&rating="+tt.rating)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
			}

			assertBodyContains(t, getTestGamePage(t, server), tt.want)
		})
	}
}

func TestHandleGameInLibraryWishlisted(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "The Witcher 3: Wild Hunt")
	assertBodyNotContains(t, w, `name="status"`)
	assertBodyNotContains(t, w, "/playthroughs")
	assertBodyContains(t, w, `action="/games/1942/library"`)
	assertBodyNotContains(t, w, `action="/games/1942/wishlist"`)
	assertBodyContains(t, w, "On your wishlist.")
	assertBodyNotContains(t, w, "Not owned on any platform.")
}

func TestHandleGameNotInLibraryForms(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, `action="/games/1942/library"`)
	assertBodyContains(t, w, `action="/games/1942/wishlist"`)
	assertBodyContains(t, w, "Not in your library.")
}

func TestHandleAddWishlistedGameToLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := postForm(t, server, "/games/1942/library", "platform_id=6")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")

	details := getTestGame(t, server)
	if details.Wishlisted {
		t.Error("Wishlisted = true, want false")
	}
	if details.Status != "backlog" {
		t.Errorf("Status = %q, want %q", details.Status, "backlog")
	}
}

func TestHandleGameActivePlaythrough(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	startTestPlaythrough(t, server, "Hard mode run", "6")

	details := getTestGame(t, server)
	playthrough := onlyPlaythrough(t, details).Playthrough
	if playthrough.StartedAt == nil {
		t.Fatal("StartedAt = nil, want a date")
	}
	playthroughID := playthrough.ID

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "Hard mode run")
	assertBodyContains(t, w, `value="playing" aria-pressed="true"`)
	assertBodyContains(t, w, "<span>PC (Microsoft Windows)</span>")
	assertBodyContains(t, w, fmt.Sprintf("/games/1942/playthroughs/%d/outcome", playthroughID))
	assertBodyContains(t, w, fmt.Sprintf("/games/1942/playthroughs/%d/delete", playthroughID))
	assertBodyContains(t, w, fmt.Sprintf(`action="/games/1942/playthroughs/%d"`, playthroughID))
	assertBodyContains(t, w, `<option value="6" selected>PC (Microsoft Windows)</option>`)
	assertBodyContains(t, w, fmt.Sprintf(`value="%s"`, playthrough.StartedAt.Format("2006-01-02")))
	assertBodyNotContains(t, w, `name="finished_at"`)
}

func TestHandleGameCompletedPlaythrough(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "Hard mode run", "6")

	w := postForm(t, server, fmt.Sprintf("/games/1942/playthroughs/%d/outcome", playthroughID), "outcome=abandoned")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("set outcome status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, "Hard mode run")
	assertBodyContains(t, w, "<span>PC (Microsoft Windows)</span>")
	assertBodyContains(t, w, `value="abandoned" aria-pressed="true"`)
	assertBodyContains(t, w, `value="playing" aria-pressed="false"`)
	assertBodyContains(t, w, fmt.Sprintf("/games/1942/playthroughs/%d/outcome", playthroughID))
	assertBodyContains(t, w, fmt.Sprintf("/games/1942/playthroughs/%d/delete", playthroughID))
	assertBodyContains(t, w, `name="finished_at"`)
}

func TestHandleGameDLCs(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGame(t, server)
	fake.dlcs = loadIGDBGames(t, "dlcs.json")

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, `<span class="game-card__title">Hearts of Stone</span>`)
	assertBodyNotContains(t, w, "couldn't be loaded")
	if fake.dlcsCalls != 1 {
		t.Errorf("dlcsCalls after first view = %d, want %d", fake.dlcsCalls, 1)
	}
	if want := []int64{1942}; !slices.Equal(fake.dlcsParentIDs, want) {
		t.Errorf("DLCs() parent IDs = %v, want %v", fake.dlcsParentIDs, want)
	}

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, "Hearts of Stone")
	if fake.dlcsCalls != 1 {
		t.Errorf("dlcsCalls after second view = %d, want %d", fake.dlcsCalls, 1)
	}
}

func TestHandleGameCopyDLCs(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGame(t, server)
	fake.dlcs = loadIGDBGames(t, "dlcs.json")

	w := getTestGamePage(t, server)
	// Hearts of Stone (12503) is available on PC (6), the platform of the test copy.
	assertBodyContains(t, w, `</span> Hearts of Stone <span class="game-copy__year">2015</span></button>`)
	assertBodyNotContains(t, w, "DLC owned")
}

func TestHandleGameDLCsNotInLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}
	fake.dlcs = loadIGDBGames(t, "dlcs.json")
	server.igdbClient = fake

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "<h2>DLC</h2>")
	assertBodyContains(t, w, `<a href="/games/12503" class="game-card">`)
	assertBodyContains(t, w, `<span class="game-card__title">Hearts of Stone</span>`)
}

func TestHandleGameDLCsIncludeCopyDLC(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGameWithDLCs(t, server)

	w := getTestGamePage(t, server)
	if got := strings.Count(w.Body.String(), `class="game-card"`); got != 8 {
		t.Errorf("game cards = %d, want 8", got)
	}
}

func TestHandleGameDLCsError(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGame(t, server)
	fake.dlcsErr = errors.New("igdb unavailable")

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "couldn't be loaded")
	if fake.dlcsCalls != 1 {
		t.Errorf("dlcsCalls after first view = %d, want %d", fake.dlcsCalls, 1)
	}

	getTestGamePage(t, server)
	if fake.dlcsCalls != 2 {
		t.Errorf("dlcsCalls after second view = %d, want %d", fake.dlcsCalls, 2)
	}
}

func TestHandleGameNoDLCs(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGame(t, server)

	w := getTestGamePage(t, server)
	assertBodyNotContains(t, w, "<h2>DLC</h2>")
	if fake.dlcsCalls != 1 {
		t.Errorf("dlcsCalls after first view = %d, want %d", fake.dlcsCalls, 1)
	}

	getTestGamePage(t, server)
	if fake.dlcsCalls != 1 {
		t.Errorf("dlcsCalls after second view = %d, want %d", fake.dlcsCalls, 1)
	}
}

func TestHandleUpdateGameValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
	}{
		{"bad id", "/games/abc/details", "status=backlog&rating=10", http.StatusNotFound},
		{"no status", "/games/1942/details", "rating=10", http.StatusBadRequest},
		{"invalid status", "/games/1942/details", "status=invalid&rating=10", http.StatusBadRequest},
		{"low rating", "/games/1942/details", "status=backlog&rating=0", http.StatusBadRequest},
		{"high rating", "/games/1942/details", "status=backlog&rating=11", http.StatusBadRequest},
		{"invalid rating", "/games/1942/details", "status=backlog&rating=abc", http.StatusBadRequest},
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

func TestHandleUpdateGame(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/details", "status=completed&rating=9")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")
	details := getTestGame(t, server)
	if details.Status != "completed" {
		t.Errorf("status = %q, want %q", details.Status, "completed")
	}
	if details.Rating != 9 {
		t.Errorf("rating = %d, want %d", details.Rating, 9)
	}
}

func TestHandleUpdateGameNoRating(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/details", "status=completed&rating=")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")
	details := getTestGame(t, server)
	if details.Status != "completed" {
		t.Errorf("status = %q, want %q", details.Status, "completed")
	}
	if details.Rating != 0 {
		t.Errorf("rating = %d, want %d", details.Rating, 0)
	}
}

func TestHandleUpdateGameNotes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		notes string
		want  string
	}{
		{"trimmed", "  Buy the GOTY edition  ", "Buy the GOTY edition"},
		{"whitespace only", "   ", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			body := url.Values{"status": {"completed"}, "notes": {tt.notes}}.Encode()
			w := postForm(t, server, "/games/1942/details", body)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
			}
			if got := getTestGame(t, server).Notes; got != tt.want {
				t.Errorf("notes = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHandleUpdateGameNotesLength(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		notes string
		want  int
	}{
		{"over limit", strings.Repeat("a", maxNotesLength+1), http.StatusBadRequest},
		{"at limit", strings.Repeat("a", maxNotesLength), http.StatusSeeOther},
		{"multibyte at limit", strings.Repeat("é", maxNotesLength), http.StatusSeeOther},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			body := url.Values{"status": {"completed"}, "notes": {tt.notes}}.Encode()
			w := postForm(t, server, "/games/1942/details", body)
			if w.Code != tt.want {
				t.Errorf("update game status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func TestHandleGameNotesPrefill(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	body := url.Values{"status": {"completed"}, "notes": {"<b>hi</b>"}}.Encode()
	w := postForm(t, server, "/games/1942/details", body)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, "&lt;b&gt;hi&lt;/b&gt;</textarea>")
}

func TestHandleUpdateGameWishlisted(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := postForm(t, server, "/games/1942/details", "status=completed&rating=9")
	if w.Code != http.StatusNotFound {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandleGamePlaythroughEditFormSelectedPlatform(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGamePS4(t, server)
	if w := postForm(t, server, "/games/1942/playthroughs", "platform=48"); w.Code != http.StatusSeeOther {
		t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	playthroughID := onlyPlaythrough(t, getTestGame(t, server)).Playthrough.ID

	form := formByAction(t, getTestGamePage(t, server), fmt.Sprintf("/games/1942/playthroughs/%d", playthroughID))

	if got := strings.Count(form, "selected"); got != 1 {
		t.Errorf("selected options = %d, want 1 in %q", got, form)
	}
	if !strings.Contains(form, `<option value="48" selected>`) {
		t.Errorf("PS4 option is not selected in %q", form)
	}
	if strings.Contains(form, `<option value="6" selected>`) || strings.Contains(form, `<option value="" selected>`) {
		t.Errorf("a different option is selected in %q", form)
	}
}

func TestHandleGamePlaythroughEditFormNoPlatform(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	form := formByAction(t, getTestGamePage(t, server), fmt.Sprintf("/games/1942/playthroughs/%d", playthroughID))

	if got := strings.Count(form, "selected"); got != 1 {
		t.Errorf("selected options = %d, want 1 in %q", got, form)
	}
	if !strings.Contains(form, `<option value="" selected>No platform</option>`) {
		t.Errorf("No platform option is not selected in %q", form)
	}
}

func TestHandleGamePlaythroughOutcomeAriaPressed(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")
	action := fmt.Sprintf("/games/1942/playthroughs/%d/outcome", playthroughID)

	form := formByAction(t, getTestGamePage(t, server), action)
	if got := strings.Count(form, `aria-pressed="true"`); got != 1 {
		t.Errorf("pressed buttons = %d, want 1 in %q", got, form)
	}
	if !strings.Contains(form, `value="playing" aria-pressed="true"`) {
		t.Errorf("in progress is not pressed in %q", form)
	}

	if w := postForm(t, server, action, "outcome=abandoned"); w.Code != http.StatusSeeOther {
		t.Fatalf("set outcome status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	form = formByAction(t, getTestGamePage(t, server), action)
	if got := strings.Count(form, `aria-pressed="true"`); got != 1 {
		t.Errorf("pressed buttons = %d, want 1 in %q", got, form)
	}
	if !strings.Contains(form, `value="abandoned" aria-pressed="true"`) {
		t.Errorf("abandoned is not pressed in %q", form)
	}
	if !strings.Contains(form, `value="playing" aria-pressed="false"`) {
		t.Errorf("in progress is still pressed in %q", form)
	}
}

// TestGameFacts checks which rows the fact list has, and their order.
func TestGameFacts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		overview database.GameOverview
		want     []gameFact
	}{
		{"none", database.GameOverview{}, []gameFact{}},
		{
			"genres and platforms",
			database.GameOverview{
				Genres:    []dbgen.Genre{{IgdbID: 31, Name: "Adventure"}, {IgdbID: 12, Name: "Role-playing (RPG)"}},
				Platforms: []dbgen.Platform{{Name: "PC (Microsoft Windows)"}},
			},
			[]gameFact{
				{Term: "Genres", Values: []gameFactValue{
					{Text: "Adventure", Href: "/library?genre=31&order=asc&sort=title"},
					{Text: "Role-playing (RPG)", Href: "/library?genre=12&order=asc&sort=title"},
				}},
			},
		},
		{
			"platforms only",
			database.GameOverview{Platforms: []dbgen.Platform{{Name: "Nintendo Switch"}}},
			[]gameFact{},
		},
		{
			"all kinds",
			database.GameOverview{
				Platforms:  []dbgen.Platform{{Name: "PC (Microsoft Windows)"}},
				Genres:     []dbgen.Genre{{IgdbID: 12, Name: "Role-playing (RPG)"}},
				Themes:     []dbgen.Theme{{IgdbID: 1, Name: "Fantasy"}},
				GameModes:  []dbgen.GameMode{{IgdbID: 1, Name: "Single player"}},
				Developers: []dbgen.Company{{IgdbID: 908, Name: "CD Projekt RED"}},
				Publishers: []dbgen.Company{{IgdbID: 1, Name: "WB Games"}},
				Series:     []dbgen.Series{{IgdbID: 1, Name: "The Witcher"}},
				Franchises: []dbgen.Franchise{{IgdbID: 1, Name: "The Witcher"}},
			},
			[]gameFact{
				{Term: "Genres", Values: []gameFactValue{
					{Text: "Role-playing (RPG)", Href: "/library?genre=12&order=asc&sort=title"},
				}},
				{Term: "Themes", Values: []gameFactValue{{Text: "Fantasy"}}},
				{Term: "Game modes", Values: []gameFactValue{{Text: "Single player"}}},
				{Term: "Developers", Values: []gameFactValue{{Text: "CD Projekt RED"}}},
				{Term: "Publishers", Values: []gameFactValue{{Text: "WB Games"}}},
				{Term: "Series", Values: []gameFactValue{{Text: "The Witcher"}}},
				{Term: "Franchises", Values: []gameFactValue{{Text: "The Witcher"}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gameFacts(tt.overview); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("gameFacts() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestHandleGameFacts checks what the header of the game page shows in the fact list.
func TestHandleGameFacts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		get            func(t *testing.T, server *Server) *httptest.ResponseRecorder
		wantContains   []string
		wantNotContain []string
	}{
		{
			"with facts",
			func(t *testing.T, server *Server) *httptest.ResponseRecorder {
				addTestGame(t, server)
				return getTestGamePage(t, server)
			},
			[]string{
				"Genres</dt>", `<li><a href="/library?genre=12&amp;order=asc&amp;sort=title">Role-playing (RPG)</a></li>`,
				"Themes</dt>", "<li>Open world</li>", "Game modes</dt>",
				"Developers</dt>", "<li>CD Projekt RED</li>", "Publishers</dt>", "<li>WB Games</li>", "Series</dt>",
				"Franchises</dt>", "Release dates</dt>", "<li>PC (Microsoft Windows)</li>",
				`<time datetime="2015-05-19">19 May 2015</time>`, `<time datetime="2021-01-28">28 January 2021</time>`,
				`<time datetime="2022-12-14">14 December 2022</time>`, "Date unknown",
			},
			[]string{"Released on:", "Saber Interactive", "Platforms</dt>", "early access"},
		},
		{
			"without facts",
			func(t *testing.T, server *Server) *httptest.ResponseRecorder {
				server.igdbClient = &fakeIGDB{game: igdb.Game{ID: 3000, Name: "Bare Game"}}
				return getGamePage(t, server, 3000)
			},
			[]string{"Bare Game"},
			[]string{"fact-list"},
		},
		{
			"release dates only",
			func(t *testing.T, server *Server) *httptest.ResponseRecorder {
				server.igdbClient = &fakeIGDB{game: igdb.Game{
					ID:        3000,
					Name:      "Bare Game",
					Platforms: []igdb.NamedItem{{ID: 6, Name: "PC (Microsoft Windows)"}},
				}}
				return getGamePage(t, server, 3000)
			},
			[]string{"Release dates</dt>", "Date unknown", "<li>PC (Microsoft Windows)</li>"},
			[]string{"Genres</dt>"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := tt.get(t, newTestServer(t))

			for _, want := range tt.wantContains {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.wantNotContain {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}
