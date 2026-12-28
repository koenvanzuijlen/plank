package server

import (
	"errors"
	"net/http"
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
		wantNot    []string
	}{
		{
			name:    "no lists",
			want:    []string{`You have no lists yet.`},
			wantNot: []string{`action="/games/1942/lists"`},
		},
		{
			name:       "not in a list",
			createList: true,
			want:       []string{`Not in any of your lists.`, `action="/games/1942/lists"`},
			wantNot:    []string{`action="/games/1942/lists/1/remove"`},
		},
		{
			name:       "in the list",
			createList: true,
			addGame:    true,
			want:       []string{`href="/lists/1"`, `action="/games/1942/lists/1/remove"`},
			wantNot:    []string{`action="/games/1942/lists"`},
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
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
}

// TestHandleGameFromIGDB checks that the page of a game outside the library shows the data of the game from IGDB, and
// the forms that add the game to the library and the wishlist.
func TestHandleGameFromIGDB(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGame(t, "game_by_id.json")}

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, "The Witcher 3: Wild Hunt")
	assertBodyContains(t, w, `<time datetime="2015-05-19">2015</time>`)
	assertBodyContains(t, w, "is an open-world action role-playing game")
	assertBodyContains(t, w, `<a href="/library?genre=12&amp;order=asc&amp;sort=title">Role-playing (RPG)</a>`)
	assertBodyContains(t, w, `<time datetime="2021-01-28">28 January 2021</time>`)
	assertBodyContains(t, w, `action="/games/1942/library"`)
	assertBodyContains(t, w, `action="/games/1942/wishlist"`)
	assertBodyNotContains(t, w, `name="status"`)
}

// TestHandleGameCached checks that a second view reads the game from the catalog, without a request to IGDB.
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

// TestHandleGameIGDBErrors checks the status when IGDB has no answer for a game that is not in the catalog.
func TestHandleGameIGDBErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"IGDB fails", errors.New("down"), http.StatusInternalServerError},
		{"unknown to IGDB", igdb.ErrGameNotFound, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.igdbClient = &fakeIGDB{gameErr: tt.err}

			w := sendRequest(t, server, http.MethodGet, "/games/1942", "")
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

// TestHandleGameUpdatedAt checks that the page shows the fetch time of the game in the time zone of the user.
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

// TestHandleGameDLCWithoutBaseGame checks that the page of a DLC leaves out the section "DLC" and does not request DLC
// from IGDB, when its base game is not in the catalog, and when IGDB has no base game for it.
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
			fake := &fakeIGDB{game: tt.game}
			server.igdbClient = fake

			w := getGamePage(t, server, tt.igdbID)
			assertBodyContains(t, w, tt.wantTitle)
			assertBodyContains(t, w, "<p>Not in your library.</p>")
			assertBodyNotContains(t, w, "<h2>DLC</h2>")
			if fake.dlcsCalls != 0 {
				t.Errorf("DLCs() calls = %d, want %d", fake.dlcsCalls, 0)
			}
		})
	}
}

// TestHandleGameDetailsForm checks that the form shows the saved status, rating and notes. A wrong value in the form
// overwrites the saved value on the next save.
func TestHandleGameDetailsForm(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "filled",
			body: "status=completed&rating=9&notes=%3Cb%3Ehi%3C%2Fb%3E",
			want: []string{
				`name="status" value="completed" checked`,
				`name="rating" value="9" checked`,
				`&lt;b&gt;hi&lt;/b&gt;</textarea>`,
			},
		},
		{name: "unrated", body: "status=completed&rating=", want: []string{`name="rating" value="" checked`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			w := postForm(t, server, "/games/1942/details", tt.body)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
			}

			w = getTestGamePage(t, server)
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
		})
	}
}

// TestHandleGameInLibraryWishlisted checks that the page of a wishlisted game has the form that adds the game to the
// library, but not the status field, the playthroughs or the wishlist form.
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

// TestHandleGamePlaythroughForms checks that the forms of a playthrough show its name, dates and outcome, and that the
// finish date shows only for a playthrough that is not in progress.
func TestHandleGamePlaythroughForms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		outcome string
		want    []string
		wantNot []string
	}{
		{
			name:    "in progress",
			outcome: "playing",
			want: []string{
				`action="/games/1942/playthroughs/1/outcome"`,
				`action="/games/1942/playthroughs/1/delete"`,
				`name="name" value="Hard mode run"`,
				`name="started_at" value="2026-02-02"`,
				`value="playing" aria-pressed="true"`,
			},
			wantNot: []string{`name="finished_at"`},
		},
		{
			name:    "abandoned",
			outcome: "abandoned",
			want: []string{
				`value="abandoned" aria-pressed="true"`,
				`value="playing" aria-pressed="false"`,
				`name="finished_at" value="2026-02-02"`,
				`Finished <time datetime="2026-02-02">`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.now = func() time.Time { return time.Date(2026, 2, 2, 12, 0, 0, 0, time.UTC) }
			startTestPlaythrough(t, server, "Hard mode run", "6")
			w := postForm(t, server, "/games/1942/playthroughs/1/outcome", "outcome="+tt.outcome)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("set outcome status = %d, want %d", w.Code, http.StatusSeeOther)
			}

			w = getTestGamePage(t, server)
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
			for _, unwanted := range tt.wantNot {
				assertBodyNotContains(t, w, unwanted)
			}
		})
	}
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

// TestHandleAddOwnedCopyForm checks that the form offers only platforms on which the user does not own the game.
func TestHandleAddOwnedCopyForm(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, `action="/games/1942/copies"`)
	assertBodyContains(t, w, `<option value="48">`)

	_, form, ok := strings.Cut(w.Body.String(), `action="/games/1942/copies"`)
	if !ok {
		t.Fatal("copies form not found")
	}
	form, _, _ = strings.Cut(form, "</form>")
	if strings.Contains(form, `value="6"`) {
		t.Errorf("copies form offers PC, which is already owned:\n%s", form)
	}
}

// TestHandleGameDLCsError checks that a failed DLC request shows a message, and that the next view sends the request
// again.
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

// TestHandleGameNoDLCs checks that a game without DLC has no section "DLC", and that the next view does not send the
// DLC request again.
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

// TestHandleGamePlaythroughEditFormPlatform checks that the edit form selects the platform of the playthrough, and no
// other option.
func TestHandleGamePlaythroughEditFormPlatform(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		platform string
		want     string
	}{
		{"platform", "48", `<option value="48" selected>`},
		{"no platform", "", `<option value="" selected>No platform</option>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGamePS4(t, server)
			w := postForm(t, server, "/games/1942/playthroughs", "platform="+tt.platform)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
			}

			form := formByAction(t, getTestGamePage(t, server), "/games/1942/playthroughs/1")
			if got := strings.Count(form, "selected"); got != 1 {
				t.Errorf("selected options = %d, want 1 in %q", got, form)
			}
			if !strings.Contains(form, tt.want) {
				t.Errorf("edit form = %q, want it to contain %q", form, tt.want)
			}
		})
	}
}

func TestHandleRefreshGame(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		change       func(fake *fakeIGDB)
		wantStatus   int
		wantLocation string
	}{
		{"unknown to IGDB", func(f *fakeIGDB) { f.gameErr = igdb.ErrGameNotFound }, http.StatusNotFound, ""},
		{"IGDB fails", func(f *fakeIGDB) { f.gameErr = errors.New("down") }, http.StatusInternalServerError, ""},
		{"DLC fail", func(f *fakeIGDB) { f.dlcsErr = errors.New("down") }, http.StatusInternalServerError, ""},
		{"success", func(*fakeIGDB) {}, http.StatusSeeOther, "/games/1942"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			fake := addStaleTestGame(t, server)
			tt.change(fake)

			w := postForm(t, server, "/games/1942/refresh", "")
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)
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

// TestHandleRefreshGameDLC checks that the refresh of a DLC does not request a list of DLC from IGDB.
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
