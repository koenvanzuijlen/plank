package database

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/database/dbtest"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// newCatalogGame returns a main game with the given IGDB ID, title and platforms.
func newCatalogGame(igdbID int64, title string, platforms ...CatalogPlatform) CatalogGame {
	return CatalogGame{IGDBID: igdbID, Title: title, GameType: igdb.GameTypeMain, Platforms: platforms}
}

// newCatalogPlatform returns a platform with the given IGDB ID and name, and an unknown release.
func newCatalogPlatform(igdbID int64, name string) CatalogPlatform {
	return CatalogPlatform{IGDBID: igdbID, Name: name}
}

// newCatalogCompany returns a catalog company with the given IGDB ID, name and roles.
func newCatalogCompany(igdbID int64, name string, developer, publisher bool) CatalogCompany {
	return CatalogCompany{
		IGDBID:    igdbID,
		Name:      name,
		Developer: developer,
		Publisher: publisher,
	}
}

// companyNames returns the name of each company.
func companyNames(companies []dbgen.Company) []string {
	return itemNames(companies, func(c dbgen.Company) string { return c.Name })
}

// itemNames returns the name of each item, read with name. It returns an empty slice, not nil, for no items.
func itemNames[T any](items []T, name func(T) string) []string {
	names := []string{}
	for _, item := range items {
		names = append(names, name(item))
	}
	return names
}

// migratedDatabase is a database file with all migrations applied and no other data.
var migratedDatabase = dbtest.NewTemplate(func(path string) error {
	store, err := Open(context.Background(), slog.New(slog.DiscardHandler), path)
	if err != nil {
		return err
	}
	// Close moves the write-ahead log into the database file, so the file is complete when ReadFile reads it.
	return store.Close()
})

// newTestStore returns a Store for a copy of migratedDatabase in a temporary directory. It fails the test if the store
// cannot be opened.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	db, err := Open(t.Context(), slog.New(slog.DiscardHandler), migratedDatabase.Copy(t))
	if err != nil {
		t.Fatalf("Open() failed: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

// newTwoUserStore returns a store with the admin "koen" (ID 1) and the user "anna" (ID 2).
func newTwoUserStore(t *testing.T) *Store {
	t.Helper()
	store := newTestStore(t)
	ctx := t.Context()

	if _, err := store.CompleteSetup(ctx, "koen", "hash"); err != nil {
		t.Fatalf("CompleteSetup() failed: %v", err)
	}
	_, err := store.db.ExecContext(ctx, "INSERT INTO users(id, username, password_hash) VALUES (2, 'anna', '!')")
	if err != nil {
		t.Fatalf("insert user anna: %v", err)
	}
	return store
}

// addOwnedGame adds a game to user 1's collection on a default platform. It fails the test if the game cannot be added.
func addOwnedGame(t *testing.T, store *Store, igdbID int64) {
	t.Helper()
	game := newCatalogGame(igdbID, "Test Game", newCatalogPlatform(11, "Xbox"))
	err := store.AddToLibrary(t.Context(), 1, game, new(int64(11)), time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}
}

// getGame returns the overview of the game with the given IGDB ID for user 1. It fails the test if GetGame returns an
// error.
func getGame(t *testing.T, store *Store, igdbID int64) GameOverview {
	t.Helper()
	details, err := store.GetGame(t.Context(), 1, igdbID)
	if err != nil {
		t.Fatalf("GetGame() failed: %v", err)
	}
	return details
}

// getUserGame returns the overview of a game in user 1's library or wishlist. It fails the test if the game is in
// neither.
func getUserGame(t *testing.T, store *Store, igdbID int64) GameOverview {
	t.Helper()
	details := getGame(t, store, igdbID)
	if !details.InLibrary && !details.Wishlisted {
		t.Fatalf("GetGame(%d) is in neither place, want library or wishlist", igdbID)
	}
	return details
}

// getUserGameID returns the internal ID of the user's library or wishlist entry for the given IGDB ID. It fails the
// test if there is none.
func getUserGameID(t *testing.T, store *Store, userID, igdbID int64) int64 {
	t.Helper()
	entry, err := store.queries.GetUserGameByIGDBID(t.Context(), dbgen.GetUserGameByIGDBIDParams{
		UserID: userID,
		IgdbID: igdbID,
	})
	if err != nil {
		t.Fatalf("GetUserGameByIGDBID(%d, %d) failed: %v", userID, igdbID, err)
	}
	return entry.UserGame.ID
}

// onlyPlaythrough returns the single playthrough of details. It fails the test if there isn't exactly one.
func onlyPlaythrough(t *testing.T, details GameOverview) PlaythroughEntry {
	t.Helper()
	if len(details.Playthroughs) != 1 {
		t.Fatalf("len(Playthroughs) = %d, want 1", len(details.Playthroughs))
	}
	return details.Playthroughs[0]
}

// createGameList creates a list with name and no description for the user. It fails the test if the list cannot be
// created.
func createGameList(t *testing.T, store *Store, userID int64, name string) dbgen.GameList {
	t.Helper()
	list, err := store.CreateGameList(t.Context(), userID, GameListDetails{Name: name})
	if err != nil {
		t.Fatalf("CreateGameList(%q) failed: %v", name, err)
	}
	return list
}

// gameListT1 is the first date of a list item in the tests. Later dates add hours to it.
var gameListT1 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// addToGameList adds game to the list of the user at addedAt. It fails the test if the game cannot be added.
func addToGameList(
	t *testing.T,
	store *Store,
	userID, listID int64,
	game CatalogGame,
	addedAt time.Time,
) {
	t.Helper()
	if err := store.AddToGameList(t.Context(), userID, listID, game, addedAt); err != nil {
		t.Fatalf("AddToGameList(%d, %d) failed: %v", listID, game.IGDBID, err)
	}
}

// date returns a pointer to midnight UTC of the given day, the form of a stored playthrough date.
func date(y int, m time.Month, d int) *time.Time {
	return new(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

// derefOrNil returns the value p points to, or nil, so failure messages show a value instead of an address.
func derefOrNil[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// newDLC returns a DLC of parentIGDBID, released at releasedAt and available on platforms, as SaveDLCs takes it.
func newDLC(igdbID, parentIGDBID int64, title string, releasedAt time.Time, platforms ...CatalogPlatform) CatalogGame {
	dlc := newCatalogGame(igdbID, title, platforms...)
	dlc.ParentIGDBID = &parentIGDBID
	dlc.GameType = igdb.GameTypeDLCAddon
	dlc.ReleasedAt = &releasedAt
	return dlc
}

// setupDLCOwnership owns game 100 on PC (6) and PS4 (48) with DLC 201 (PC, PS4) and DLC 202 (PC only), and game 300
// on PC with DLC 401 (PC).
func setupDLCOwnership(t *testing.T, store *Store) {
	t.Helper()
	ctx := t.Context()
	// Game 300 goes first so game 100's user game ID (2) differs from the user ID (1).
	copies := []struct {
		igdbID         int64
		platformIGDBID int64
	}{
		{300, 6},
		{100, 6},
		{100, 48},
	}
	for _, c := range copies {
		game := newCatalogGame(c.igdbID, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
		if err := store.AddToLibrary(ctx, 1, game, &c.platformIGDBID, time.Now().UTC()); err != nil {
			t.Fatalf("AddToLibrary(%d, platform %d) failed: %v", c.igdbID, c.platformIGDBID, err)
		}
	}

	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	dlcs := []CatalogGame{
		newDLC(201, 100, "DLC A", releasedAt, newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4")),
		newDLC(202, 100, "DLC B", releasedAt, newCatalogPlatform(6, "PC")),
	}
	if err := store.SaveDLCs(ctx, 100, dlcs, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs(100) failed: %v", err)
	}
	if err := store.SaveDLCs(ctx, 300, []CatalogGame{newDLC(401, 300, "Other DLC", releasedAt, newCatalogPlatform(6, "PC"))}, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs(300) failed: %v", err)
	}
}

// setupLibraryDLCs extends setupDLCOwnership by owning DLC 201 on PC and tracking DLCs 201 and 202.
func setupLibraryDLCs(t *testing.T, store *Store) {
	t.Helper()
	ctx := t.Context()
	setupDLCOwnership(t, store)
	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, true); err != nil {
		t.Fatalf("SetDLCOwned() failed: %v", err)
	}
	for _, dlcIGDBID := range []int64{201, 202} {
		if err := store.AddDLCToLibrary(ctx, 1, 100, dlcIGDBID, time.Now().UTC()); err != nil {
			t.Fatalf("AddDLCToLibrary(%d) failed: %v", dlcIGDBID, err)
		}
	}
}

// findDLC returns the DLC with the given IGDB ID from the library game, failing the test if it's missing.
func findDLC(t *testing.T, game GameOverview, igdbID int64) GameDLC {
	t.Helper()
	i := slices.IndexFunc(game.DLCs, func(g GameDLC) bool { return g.Game.IgdbID == igdbID })
	if i == -1 {
		t.Fatalf("DLC %d not found in DLCs", igdbID)
	}
	return game.DLCs[i]
}

// assertCopyDLCs checks that got contains exactly the DLCs in want (keyed by IGDB ID) with the given owned state.
func assertCopyDLCs(t *testing.T, got []CopyDLC, want map[int64]bool) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len(CopyDLCs) = %d, want %d", len(got), len(want))
	}
	for igdbID, wantOwned := range want {
		i := slices.IndexFunc(got, func(d CopyDLC) bool { return d.Game.IgdbID == igdbID })
		if i == -1 {
			t.Errorf("DLC %d not found", igdbID)
			continue
		}
		if got[i].Owned != wantOwned {
			t.Errorf("DLC %d Owned = %v, want %v", igdbID, got[i].Owned, wantOwned)
		}
	}
}

// assertDLCStatus checks that the DLC is tracked with the given status.
func assertDLCStatus(t *testing.T, dlc GameDLC, want GameStatus) {
	t.Helper()
	if !dlc.InLibrary {
		t.Errorf("DLC %d InLibrary = false, want true", dlc.Game.IgdbID)
	}
	if dlc.Status != want {
		t.Errorf("DLC %d Status = %q, want %q", dlc.Game.IgdbID, dlc.Status, want)
	}
}

// assertPlatformIDs checks that got contains exactly the platforms with the given IGDB IDs, in any order.
func assertPlatformIDs(t *testing.T, got []dbgen.Platform, want ...int64) {
	t.Helper()
	ids := make([]int64, 0, len(got))
	for _, p := range got {
		ids = append(ids, p.IgdbID)
	}
	slices.Sort(ids)
	slices.Sort(want)
	if !slices.Equal(ids, want) {
		t.Errorf("Platforms IGDB IDs = %v, want %v", ids, want)
	}
}
