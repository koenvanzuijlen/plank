package server

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/koenvanzuijlen/plank/internal/igdb"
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

	games          []igdb.Game
	gamesErr       error
	gamesIDs       []int // the IDs of the last GamesByIDs call
	dlcsOfGames    []igdb.Game
	dlcsOfGamesErr error
	dlcsOfGamesIDs []int // the parent IDs of the last DLCsOfGames call

	namedItems          map[string][]igdb.NamedItem // by endpoint
	namedItemsErr       error
	namedItemsEndpoints []string // the endpoints of all NamedItems calls, in order
}

// SearchGames returns the configured search results and error.
func (c *fakeIGDB) SearchGames(_ context.Context, _ string) ([]igdb.Game, error) {
	return c.searchResults, c.searchErr
}

// GameByID counts the call and returns the configured game and error, whatever the ID.
func (c *fakeIGDB) GameByID(_ context.Context, _ int) (igdb.Game, error) {
	c.gameCalls++
	return c.game, c.gameErr
}

// GamesByIDs records the IDs and returns the configured games and error, whatever the IDs.
func (c *fakeIGDB) GamesByIDs(_ context.Context, ids []int) ([]igdb.Game, error) {
	c.gamesIDs = ids
	return c.games, c.gamesErr
}

// DLCs counts the call and returns the configured DLC and error, whatever the ID.
func (c *fakeIGDB) DLCs(_ context.Context, _ int) ([]igdb.Game, error) {
	c.dlcsCalls++
	return c.dlcs, c.dlcsErr
}

// DLCsOfGames records the parent IDs and returns the configured DLC and error, whatever the IDs.
func (c *fakeIGDB) DLCsOfGames(_ context.Context, parentIDs []int) ([]igdb.Game, error) {
	c.dlcsOfGamesIDs = parentIDs
	return c.dlcsOfGames, c.dlcsOfGamesErr
}

// NamedItems records the endpoint and returns the configured items of endpoint and error.
func (c *fakeIGDB) NamedItems(_ context.Context, endpoint string) ([]igdb.NamedItem, error) {
	c.namedItemsEndpoints = append(c.namedItemsEndpoints, endpoint)
	return c.namedItems[endpoint], c.namedItemsErr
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

// migratedDatabase returns the content of a database file with all migrations applied and no other data. It runs the
// migrations once per test run. Returns an error if the database cannot be created or read.
var migratedDatabase = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "plank-test")
	if err != nil {
		return nil, fmt.Errorf("create directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	path := filepath.Join(dir, "migrated.db")
	store, err := database.Open(context.Background(), slog.New(slog.DiscardHandler), path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// Close moves the write-ahead log into the database file, so the file is complete when ReadFile reads it.
	if err := store.Close(); err != nil {
		return nil, fmt.Errorf("close database: %w", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read database: %w", err)
	}
	return content, nil
})

// newServerWithoutSetup returns a Server whose setup is not done. Its database is a copy of migratedDatabase and has no
// admin.
func newServerWithoutSetup(t *testing.T) *Server {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)

	path := filepath.Join(t.TempDir(), "test.db")
	content, err := migratedDatabase()
	if err != nil {
		t.Fatalf("migratedDatabase() failed: %v", err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("os.WriteFile() failed: %v", err)
	}
	store, err := database.Open(t.Context(), logger, path)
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

// serveWithCookie sends a request through server.ServeHTTP. It sets the form content type when body is not empty.
// A nil cookie sends no cookie.
func serveWithCookie(
	t *testing.T, server *Server, method, path, body string, cookie *http.Cookie,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		req.AddCookie(cookie)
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
	w := httptest.NewRecorder()
	server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want %d", path, w.Code, http.StatusOK)
	}
	return w
}

// getTestGame returns The Witcher 3 (1942) from the library or wishlist. It fails the test if it isn't there.
func getTestGame(t *testing.T, server *Server) database.GameOverview {
	t.Helper()
	details, err := server.store.GetGame(t.Context(), testUserID, 1942)
	if err != nil {
		t.Fatalf("GetGame() failed: %v", err)
	}
	if details.UserGame == nil {
		t.Fatal("GetGame(1942) UserGame = nil, want an entry")
	}
	return details
}

// onlyPlaythrough returns the single playthrough of details. It fails the test if there isn't exactly one.
func onlyPlaythrough(t *testing.T, details database.GameOverview) dbgen.ListPlaythroughsForUserGameIDRow {
	t.Helper()
	if len(details.Playthroughs) != 1 {
		t.Fatalf("len(Playthroughs) = %d, want 1", len(details.Playthroughs))
	}
	return details.Playthroughs[0]
}

// postForm sends a POST request with the given form body to the specified URL and returns the response recorder.
func postForm(t *testing.T, server *Server, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)
	return w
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

	details := getTestGame(t, server)
	return onlyPlaythrough(t, details).Playthrough.ID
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
	now := time.Now().UTC()
	game := upsertGameParamsFromIGDB(loadIGDBGame(t, "game_by_id.json"), now)
	if err := server.store.AddToGameList(t.Context(), testUserID, listID, database.CatalogGame{Game: game}, now); err != nil {
		t.Fatalf("AddToGameList(%d) failed: %v", listID, err)
	}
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
