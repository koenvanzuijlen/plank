package database

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// newGameParams returns UpsertGame parameters for a main game with the given IGDB ID and title.
func newGameParams(igdbID int64, title string) dbgen.UpsertGameParams {
	return dbgen.UpsertGameParams{
		IgdbID:    igdbID,
		FetchedAt: time.Now().UTC(),
		Title:     title,
		GameType:  0,
	}
}

// newPlatformParams returns UpsertPlatform parameters for a platform with the given IGDB ID and name.
func newPlatformParams(igdbID int64, name string) dbgen.UpsertPlatformParams {
	return dbgen.UpsertPlatformParams{
		IgdbID:    igdbID,
		FetchedAt: time.Now().UTC(),
		Name:      name,
	}
}

// newGenreParams returns UpsertGenre parameters for a genre with the given IGDB ID and name.
func newGenreParams(igdbID int64, name string) dbgen.UpsertGenreParams {
	return dbgen.UpsertGenreParams{
		IgdbID:    igdbID,
		FetchedAt: time.Now().UTC(),
		Name:      name,
	}
}

// newThemeParams returns UpsertTheme parameters for a theme with the given IGDB ID and name.
func newThemeParams(igdbID int64, name string) dbgen.UpsertThemeParams {
	return dbgen.UpsertThemeParams{
		IgdbID:    igdbID,
		FetchedAt: time.Now().UTC(),
		Name:      name,
	}
}

// newGameModeParams returns UpsertGameMode parameters for a game mode with the given IGDB ID and name.
func newGameModeParams(igdbID int64, name string) dbgen.UpsertGameModeParams {
	return dbgen.UpsertGameModeParams{
		IgdbID:    igdbID,
		FetchedAt: time.Now().UTC(),
		Name:      name,
	}
}

// newSeriesParams returns UpsertSeries parameters for a series with the given IGDB ID and name.
func newSeriesParams(igdbID int64, name string) dbgen.UpsertSeriesParams {
	return dbgen.UpsertSeriesParams{
		IgdbID:    igdbID,
		FetchedAt: time.Now().UTC(),
		Name:      name,
	}
}

// newFranchiseParams returns UpsertFranchise parameters for a franchise with the given IGDB ID and name.
func newFranchiseParams(igdbID int64, name string) dbgen.UpsertFranchiseParams {
	return dbgen.UpsertFranchiseParams{
		IgdbID:    igdbID,
		FetchedAt: time.Now().UTC(),
		Name:      name,
	}
}

// newCatalogCompany returns a catalog company with the given IGDB ID, name and roles.
func newCatalogCompany(igdbID int64, name string, developer, publisher bool) CatalogCompany {
	return CatalogCompany{
		Company:   dbgen.UpsertCompanyParams{IgdbID: igdbID, FetchedAt: time.Now().UTC(), Name: name},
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

// migratedDatabase returns the content of a database file with all migrations applied and no other data. It runs the
// migrations once per test run. Returns an error if the database cannot be created or read.
var migratedDatabase = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "plank-test")
	if err != nil {
		return nil, fmt.Errorf("create directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	path := filepath.Join(dir, "migrated.db")
	store, err := Open(context.Background(), slog.New(slog.DiscardHandler), path)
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

// newTestStore returns a Store for a copy of migratedDatabase in a temporary directory. It fails the test if the store
// cannot be opened.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	content, err := migratedDatabase()
	if err != nil {
		t.Fatalf("migratedDatabase() failed: %v", err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("os.WriteFile() failed: %v", err)
	}
	db, err := Open(t.Context(), slog.New(slog.DiscardHandler), path)
	if err != nil {
		t.Fatalf("Open() failed: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

// addOwnedGame adds a game to user 1's collection on a default platform. It fails the test if the game cannot be added.
func addOwnedGame(t *testing.T, store *Store, igdbID int64) {
	t.Helper()
	err := store.AddToLibrary(t.Context(), CatalogGame{Game: newGameParams(igdbID, "Test Game")}, new(newPlatformParams(11, "Xbox")), 1, time.Now().UTC())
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

// getUserGame returns user 1's library or wishlist entry for the given IGDB ID. It fails the test if there is none.
func getUserGame(t *testing.T, store *Store, igdbID int64) dbgen.UserGame {
	t.Helper()
	details := getGame(t, store, igdbID)
	if details.UserGame == nil {
		t.Fatalf("GetGame(%d) UserGame = nil, want an entry", igdbID)
	}
	return *details.UserGame
}

// onlyPlaythrough returns the single playthrough of details. It fails the test if there isn't exactly one.
func onlyPlaythrough(t *testing.T, details GameOverview) dbgen.ListPlaythroughsForUserGameIDRow {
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

// derefOrNil returns the value p points to, or nil, so failure messages show a value instead of an address.
func derefOrNil[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// newDLC returns a DLC of parentIGDBID, released at releasedAt and available on platforms, as SaveDLCs takes it.
func newDLC(igdbID, parentIGDBID int64, title string, releasedAt time.Time, platforms ...dbgen.UpsertPlatformParams) CatalogGame {
	params := newGameParams(igdbID, title)
	params.ParentIgdbID = &parentIGDBID
	params.GameType = int64(igdb.GameTypeDLCAddon)
	params.ReleasedAt = &releasedAt
	return CatalogGame{Game: params, Platforms: platforms}
}

// setupDLCOwnership owns game 100 on PC (6) and PS4 (48) with DLC 201 (PC, PS4) and DLC 202 (PC only), and game 300
// on PC with DLC 401 (PC).
func setupDLCOwnership(t *testing.T, store *Store) {
	t.Helper()
	ctx := t.Context()
	// Game 300 goes first so game 100's user game ID (2) differs from the user ID (1).
	copies := []struct {
		igdbID   int64
		platform dbgen.UpsertPlatformParams
	}{
		{300, newPlatformParams(6, "PC")},
		{100, newPlatformParams(6, "PC")},
		{100, newPlatformParams(48, "PS4")},
	}
	for _, c := range copies {
		if err := store.AddToLibrary(ctx, CatalogGame{Game: newGameParams(c.igdbID, "Test Game")}, &c.platform, 1, time.Now().UTC()); err != nil {
			t.Fatalf("AddToLibrary(%d, %s) failed: %v", c.igdbID, c.platform.Name, err)
		}
	}

	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	dlcs := []CatalogGame{
		newDLC(201, 100, "DLC A", releasedAt, newPlatformParams(6, "PC"), newPlatformParams(48, "PS4")),
		newDLC(202, 100, "DLC B", releasedAt, newPlatformParams(6, "PC")),
	}
	if err := store.SaveDLCs(ctx, 100, dlcs, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs(100) failed: %v", err)
	}
	if err := store.SaveDLCs(ctx, 300, []CatalogGame{newDLC(401, 300, "Other DLC", releasedAt, newPlatformParams(6, "PC"))}, time.Now().UTC()); err != nil {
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

// findDLC returns the DLC row with the given IGDB ID from the library game, failing the test if it's missing.
func findDLC(t *testing.T, game GameOverview, igdbID int64) dbgen.ListDLCGamesRow {
	t.Helper()
	i := slices.IndexFunc(game.DLCs, func(g dbgen.ListDLCGamesRow) bool { return g.Game.IgdbID == igdbID })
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

// assertDLCStatus checks that the DLC row is tracked with the given status.
func assertDLCStatus(t *testing.T, dlc dbgen.ListDLCGamesRow, want GameStatus) {
	t.Helper()
	if !dlc.InLibrary {
		t.Errorf("DLC %d InLibrary = false, want true", dlc.Game.IgdbID)
	}
	if dlc.Status == nil || *dlc.Status != string(want) {
		t.Errorf("DLC %d Status = %v, want %q", dlc.Game.IgdbID, derefOrNil(dlc.Status), want)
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
