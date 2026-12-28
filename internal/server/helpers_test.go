package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/auth"
	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/database/dbtest"
	"github.com/koenvanzuijlen/plank/internal/igdb"
	"github.com/koenvanzuijlen/plank/internal/schedule"
)

// testVersion is the version of the test server. The value cannot appear in a page by accident.
const testVersion = "0.0.0-test"

// fakeIGDB is a mock implementation of the IGDB client used for testing.
type fakeIGDB struct {
	searchResults []igdb.Game
	searchErr     error
	game          igdb.Game
	gameErr       error
	gameCalls     int
	dlcs          []igdb.Game
	dlcsErr       error
	dlcsCalls     int
	dlcsParentIDs []int64 // the parent IDs of the last DLCs call

	games    []igdb.Game
	gamesErr error
	gamesIDs []int64 // the IDs of the last GamesByIDs call

	itemLists    igdb.ItemLists
	itemListsErr error
}

// SearchGames returns the configured search results and error.
func (c *fakeIGDB) SearchGames(_ context.Context, _ string) ([]igdb.Game, error) {
	return c.searchResults, c.searchErr
}

// GameByID counts the call and returns the configured game and error, whatever the ID.
func (c *fakeIGDB) GameByID(_ context.Context, _ int64) (igdb.Game, error) {
	c.gameCalls++
	return c.game, c.gameErr
}

// GamesByIDs records the IDs and returns the configured games and error, whatever the IDs.
func (c *fakeIGDB) GamesByIDs(_ context.Context, ids []int64) ([]igdb.Game, error) {
	c.gamesIDs = ids
	return c.games, c.gamesErr
}

// DLCs counts the call, records the parent IDs, and returns the configured DLC and error, whatever the IDs.
func (c *fakeIGDB) DLCs(_ context.Context, parentIDs []int64) ([]igdb.Game, error) {
	c.dlcsCalls++
	c.dlcsParentIDs = parentIDs
	return c.dlcs, c.dlcsErr
}

// ItemLists returns the configured lists and error.
func (c *fakeIGDB) ItemLists(_ context.Context) (igdb.ItemLists, error) {
	return c.itemLists, c.itemListsErr
}

// loadIGDBGames loads a list of IGDB games from a fixture located in the testdata directory.
func loadIGDBGames(t *testing.T, name string) []igdb.Game {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../igdb/testdata", name))
	if err != nil {
		t.Fatalf("os.ReadFile() failed: %v", err)
	}
	var games []igdb.Game
	if err := json.Unmarshal(data, &games); err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}
	return games
}

// loadIGDBGame loads the first IGDB game from a fixture located in the testdata directory.
func loadIGDBGame(t *testing.T, name string) igdb.Game {
	t.Helper()
	games := loadIGDBGames(t, name)
	if len(games) == 0 {
		t.Fatalf("len(%s) = 0, want at least 1", name)
	}
	return games[0]
}

// testPassword is the password of the admin that newSignedOutTestServer creates.
const testPassword = "correct horse battery"

// testPasswordHash returns the hash of testPassword. It computes the hash once per test run.
var testPasswordHash = sync.OnceValue(func() string { return auth.HashPassword(testPassword) })

// testUserID is the ID of the admin that newSignedOutTestServer creates.
const testUserID = 1

// testSessionToken is the session token that newTestServer adds to requests without a session cookie.
const testSessionToken = "test-session-token"

// newTestServer returns a signed-in Server with a fresh database in a temporary directory and no IGDB client. The
// server adds a session cookie to each request that has none. Tests that call IGDB set server.igdbClient to a
// fakeIGDB.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	server := newSignedOutTestServer(t)
	_, err := server.store.CreateSession(
		t.Context(), testUserID, auth.HashSessionToken(testSessionToken), time.Now().UTC(),
	)
	if err != nil {
		t.Fatalf("CreateSession() failed: %v", err)
	}
	next := server.handler
	server.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(sessionCookieName); err != nil {
			r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: testSessionToken})
		}
		next.ServeHTTP(w, r)
	})
	return server
}

// migratedDatabase is a database file with all migrations applied and no other data.
var migratedDatabase = dbtest.NewTemplate(func(path string) error {
	store, err := database.Open(context.Background(), slog.New(slog.DiscardHandler), path)
	if err != nil {
		return err
	}
	// Close moves the write-ahead log into the database file, so the file is complete when ReadFile reads it.
	return store.Close()
})

// newServerWithoutSetup returns a Server whose setup is not done. Its database is a copy of migratedDatabase and has no
// admin.
func newServerWithoutSetup(t *testing.T) *Server {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)

	store, err := database.Open(t.Context(), logger, migratedDatabase.Copy(t))
	if err != nil {
		t.Fatalf("database.Open() failed: %v", err)
	}

	t.Cleanup(func() {
		_ = store.Close()
	})

	return New(logger, store, nil, Config{Version: testVersion})
}

// newSignedOutTestServer returns a Server whose setup is done with the admin "admin" and testPassword. No session
// exists.
func newSignedOutTestServer(t *testing.T) *Server {
	t.Helper()
	server := newServerWithoutSetup(t)
	if _, err := server.store.CompleteSetup(t.Context(), "admin", testPasswordHash()); err != nil {
		t.Fatalf("CompleteSetup() failed: %v", err)
	}
	return server
}

// addSignedInUser creates a user with the role user and testPassword, and a session with the token
// "<username>-token". It returns the user and the session cookie. It fails the test if the user or the session cannot
// be created.
func addSignedInUser(t *testing.T, server *Server, username string) (database.User, *http.Cookie) {
	t.Helper()
	ctx := t.Context()
	user, err := server.store.CreateUser(ctx, username, testPasswordHash(), database.UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser(%q) failed: %v", username, err)
	}
	token := username + "-token"
	if _, err := server.store.CreateSession(ctx, user.ID, auth.HashSessionToken(token), time.Now().UTC()); err != nil {
		t.Fatalf("CreateSession(%q) failed: %v", username, err)
	}
	return user, &http.Cookie{Name: sessionCookieName, Value: token}
}

// sendRequest sends a request through server.ServeHTTP and returns the response. A POST request has the form content
// type. A nil cookie is left out.
func sendRequest(
	t *testing.T, server *Server, method, path, body string, cookies ...*http.Cookie,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, cookie := range cookies {
		if cookie != nil {
			req.AddCookie(cookie)
		}
	}
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)
	return w
}

// sessionCookie returns the session cookie set by w, or nil if w sets none.
func sessionCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	return nil
}

// addTestGame adds The Witcher 3 (1942) to the library, owned on PC (6), and returns the fake IGDB client.
func addTestGame(t *testing.T, server *Server) *fakeIGDB {
	t.Helper()
	fake := &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}
	server.igdbClient = fake
	w := postForm(t, server, "/games/1942/library", "platform_id=6")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	return fake
}

// addTestGamePS4 adds The Witcher 3 on PC and PS4 (48).
func addTestGamePS4(t *testing.T, server *Server) {
	t.Helper()
	addTestGame(t, server)
	if w := postForm(t, server, "/games/1942/library", "platform_id=48"); w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}
}

// refreshTime is the time of the refresh in the tests.
var refreshTime = time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)

// staleTime is the time of the old catalog data in the tests, before refreshTime.
var staleTime = time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC)

// addStaleTestGame adds The Witcher 3 (1942) to the library with addTestGame, then overwrites its catalog data with the
// title "Old title", fetched at staleTime, and no platforms. It sets the clock of server to refreshTime and returns the
// fake IGDB client.
func addStaleTestGame(t *testing.T, server *Server) *fakeIGDB {
	t.Helper()
	fake := addTestGame(t, server)
	stale := database.CatalogGame{IGDBID: 1942, Title: "Old title", GameType: igdb.GameTypeMain}
	if err := server.store.SaveGame(t.Context(), stale, staleTime); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}
	server.now = func() time.Time { return refreshTime }
	return fake
}

// wishlistTestGame adds The Witcher 3 (1942) to the wishlist and returns the fake IGDB client.
func wishlistTestGame(t *testing.T, server *Server) *fakeIGDB {
	t.Helper()
	fake := &fakeIGDB{game: loadIGDBGames(t, "game_by_id.json")[0]}
	server.igdbClient = fake
	w := postForm(t, server, "/games/1942/wishlist", "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("wishlist status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	return fake
}

// getTestGamePage requests the game page for The Witcher 3 and asserts a 200 response.
func getTestGamePage(t *testing.T, server *Server) *httptest.ResponseRecorder {
	t.Helper()
	return getGamePage(t, server, 1942)
}

// getGamePage requests the game page for igdbID and asserts a 200 response.
func getGamePage(t *testing.T, server *Server, igdbID int64) *httptest.ResponseRecorder {
	t.Helper()
	return getPage(t, server, "/games/"+strconv.FormatInt(igdbID, 10))
}

// getPage requests path and asserts a 200 response.
func getPage(t *testing.T, server *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := sendRequest(t, server, http.MethodGet, path, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want %d", path, w.Code, http.StatusOK)
	}
	return w
}

// getTestGame returns The Witcher 3 (1942) from the library or wishlist. It fails the test if it isn't there.
func getTestGame(t *testing.T, server *Server) database.GameOverview {
	t.Helper()
	overview, err := server.store.GetGame(t.Context(), testUserID, 1942)
	if err != nil {
		t.Fatalf("GetGame() failed: %v", err)
	}
	if !overview.InLibrary && !overview.Wishlisted {
		t.Fatal("GetGame(1942) is in neither place, want library or wishlist")
	}
	return overview
}

// onlyPlaythrough returns the single playthrough of overview. It fails the test if there isn't exactly one.
func onlyPlaythrough(t *testing.T, overview database.GameOverview) database.PlaythroughEntry {
	t.Helper()
	if len(overview.Playthroughs) != 1 {
		t.Fatalf("len(Playthroughs) = %d, want 1", len(overview.Playthroughs))
	}
	return overview.Playthroughs[0]
}

// postForm sends a POST request with the given form body to the specified URL and returns the response recorder.
func postForm(t *testing.T, server *Server, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return sendRequest(t, server, http.MethodPost, path, body)
}

// collapseSpace replaces every run of whitespace in s with a single space, so assertions don't depend on template
// formatting.
func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// assertBodyContains reports an error if the response body does not contain want, ignoring whitespace differences.
func assertBodyContains(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	if !strings.Contains(collapseSpace(w.Body.String()), collapseSpace(want)) {
		t.Errorf("body does not contain %q", want)
	}
}

// assertBodyNotContains reports an error if the response body contains unwanted, ignoring whitespace differences.
func assertBodyNotContains(t *testing.T, w *httptest.ResponseRecorder, unwanted string) {
	t.Helper()
	if strings.Contains(collapseSpace(w.Body.String()), collapseSpace(unwanted)) {
		t.Errorf("body unexpectedly contains %q", unwanted)
	}
}

// assertLocation reports an error if the Location header does not equal want.
func assertLocation(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := w.Header().Get("Location"); got != want {
		t.Errorf("Location header = %q, want %q", got, want)
	}
}

// derefOrNil returns the value p points to, or nil, so failure messages show a value instead of an address.
func derefOrNil[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// mustParse returns the schedule of the cron expression value. It fails the test if value is not valid.
func mustParse(t *testing.T, value string) schedule.Schedule {
	t.Helper()
	s, err := schedule.Parse(value)
	if err != nil {
		t.Fatalf("schedule.Parse(%q) failed: %v", value, err)
	}
	return s
}

// testDLCPath is the ownership toggle for Hearts of Stone (12503) on The Witcher 3's PC copy (6).
const testDLCPath = "/games/1942/copies/6/dlcs/12503"

// testAddDLCPath adds Hearts of Stone (12503), a DLC of The Witcher 3, to the library separately.
const testAddDLCPath = "/games/12503/library"

// testDLCGame returns Hearts of Stone (12503) as IGDB serves it.
func testDLCGame(t *testing.T) igdb.Game {
	t.Helper()
	dlcs := loadIGDBGames(t, "dlcs.json")
	i := slices.IndexFunc(dlcs, func(g igdb.Game) bool { return g.ID == 12503 })
	if i == -1 {
		t.Fatal("dlcs.json has no game 12503")
	}
	return dlcs[i]
}

// postAddTestDLC posts testAddDLCPath while fake serves Hearts of Stone from IGDB, then restores the previous game.
func postAddTestDLC(t *testing.T, server *Server, fake *fakeIGDB) *httptest.ResponseRecorder {
	t.Helper()
	previous := fake.game
	fake.game = testDLCGame(t)
	defer func() { fake.game = previous }()
	return postForm(t, server, testAddDLCPath, "")
}

// addTestGameWithDLCs adds The Witcher 3 on PC and views its page so its DLCs are fetched and stored.
func addTestGameWithDLCs(t *testing.T, server *Server) *fakeIGDB {
	t.Helper()
	fake := addTestGame(t, server)
	fake.dlcs = loadIGDBGames(t, "dlcs.json")
	getTestGamePage(t, server)
	return fake
}

// startTestPlaythrough adds The Witcher 3 (1942) to the library on PC, starts a playthrough with the given name and
// platform (both may be empty), and returns its ID.
func startTestPlaythrough(t *testing.T, server *Server, name, platformIGDBID string) int64 {
	t.Helper()
	addTestGame(t, server)

	form := url.Values{"name": {name}, "platform": {platformIGDBID}}.Encode()
	w := postForm(t, server, "/games/1942/playthroughs", form)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	overview := getTestGame(t, server)
	return onlyPlaythrough(t, overview).Playthrough.ID
}

// createTestGameList creates a list with name for the test user and returns its ID. It fails the test if the list
// cannot be created.
func createTestGameList(t *testing.T, server *Server, name string) int64 {
	t.Helper()
	list, err := server.store.CreateGameList(t.Context(), testUserID, database.GameListDetails{Name: name})
	if err != nil {
		t.Fatalf("CreateGameList(%q) failed: %v", name, err)
	}
	return list.ID
}

// addToTestGameList adds The Witcher 3 (1942) to the list with listID through the store. It fails the test if the
// game cannot be added.
func addToTestGameList(t *testing.T, server *Server, listID int64) {
	t.Helper()
	game := catalogGameFromIGDB(loadIGDBGame(t, "game_by_id.json"))
	if err := server.store.AddToGameList(t.Context(), testUserID, listID, game, time.Now().UTC()); err != nil {
		t.Fatalf("AddToGameList(%d) failed: %v", listID, err)
	}
}

// entryBuilder returns a function that builds library entries with IGDB IDs counting up from 1.
func entryBuilder() func(title string, status database.GameStatus, started, finished *time.Time) database.LibraryEntry {
	var nextID int64
	return func(title string, status database.GameStatus, started, finished *time.Time) database.LibraryEntry {
		nextID++
		return database.LibraryEntry{
			Game:           dbgen.Game{Title: title, IgdbID: nextID},
			Status:         status,
			LastStartedAt:  started,
			LastFinishedAt: finished,
		}
	}
}

// day returns a pointer to the given date in 2026.
func day(month time.Month, d int) *time.Time {
	t := time.Date(2026, month, d, 0, 0, 0, 0, time.UTC)
	return &t
}

// addedOn sets the added date of entry to added and returns it.
func addedOn(entry database.LibraryEntry, added *time.Time) database.LibraryEntry {
	entry.AddedAt = *added
	return entry
}

// titles returns the titles of entries in order.
func titles(entries []database.LibraryEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Game.Title)
	}
	return out
}

// timelineDate returns the calendar date s, in the form 2006-01-02, at midnight UTC.
func timelineDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatalf("time.Parse(%q) failed: %v", s, err)
	}
	return d
}

// timelineTestRow returns a playthrough of the year for the timeline tests. An empty date or platform means none.
func timelineTestRow(
	t *testing.T, title string, name *string, outcome, started, finished, platform string,
) database.YearPlaythrough {
	t.Helper()
	row := database.YearPlaythrough{
		Playthrough: dbgen.Playthrough{Name: name, Outcome: outcome},
		Game:        dbgen.Game{Title: title},
	}
	if started != "" {
		row.Playthrough.StartedAt = new(timelineDate(t, started))
	}
	if finished != "" {
		row.Playthrough.FinishedAt = new(timelineDate(t, finished))
	}
	if platform != "" {
		row.PlatformName = new(platform)
	}
	return row
}

// formByAction returns the form of the response body whose action attribute equals action, with whitespace collapsed.
func formByAction(t *testing.T, w *httptest.ResponseRecorder, action string) string {
	t.Helper()
	body := collapseSpace(w.Body.String())
	marker := `action="` + action + `"`
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("body has no form with %s", marker)
	}
	end := strings.Index(body[start:], "</form>")
	if end < 0 {
		t.Fatalf("form with %s is not closed", marker)
	}
	return body[start : start+end]
}
