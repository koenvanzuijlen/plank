package database

import (
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/igdb"
)

func TestSaveDLCs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	dlcs := []CatalogGame{
		newDLC(203, 100, "DLC C", base.AddDate(0, 2, 0)),
		newDLC(201, 100, "DLC A", base),
		newDLC(202, 100, "DLC B", base.AddDate(0, 1, 0)),
	}
	fetchedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	if err := store.SaveDLCs(ctx, 100, dlcs, fetchedAt); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.Game.DlcsFetchedAt == nil {
		t.Errorf("DlcsFetchedAt = nil, want set")
	}
	if len(details.DLCs) != 3 {
		t.Fatalf("len(DLCs) = %d, want 3", len(details.DLCs))
	}
	want := []int64{203, 202, 201}
	for i, dlc := range details.DLCs {
		if dlc.Game.IgdbID != want[i] {
			t.Errorf("DLCs[%d].IgdbID = %d, want %d", i, dlc.Game.IgdbID, want[i])
		}
		if !dlc.Game.FetchedAt.Equal(fetchedAt) {
			t.Errorf("DLCs[%d].FetchedAt = %v, want %v", i, dlc.Game.FetchedAt, fetchedAt)
		}
	}
}

func TestSaveDLCsPlatforms(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)
	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	dlc := newDLC(201, 100, "DLC A", releasedAt, newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
	if err := store.SaveDLCs(ctx, 100, []CatalogGame{dlc}, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}

	if got := countGamePlatforms(t, store, 201); got != 2 {
		t.Errorf("game_platforms for 201 = %d, want 2", got)
	}
	for _, igdbID := range []int64{6, 48} {
		if _, err := store.queries.GetPlatformByIGDBID(ctx, igdbID); err != nil {
			t.Errorf("GetPlatformByIGDBID(%d) failed: %v", igdbID, err)
		}
	}
}

// countGamePlatforms returns the number of game_platforms links for the game with the given IGDB ID.
func countGamePlatforms(t *testing.T, store *Store, igdbID int64) int {
	t.Helper()
	var n int
	err := store.db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM game_platforms gp JOIN games g ON g.id = gp.game_id WHERE g.igdb_id = ?`, igdbID,
	).Scan(&n)
	if err != nil {
		t.Fatalf("count game_platforms failed: %v", err)
	}
	return n
}

func TestSaveDLCsReplacesPlatforms(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)
	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	first := newDLC(201, 100, "DLC A", releasedAt, newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
	if err := store.SaveDLCs(ctx, 100, []CatalogGame{first}, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() first failed: %v", err)
	}
	second := newDLC(201, 100, "DLC A", releasedAt, newCatalogPlatform(6, "PC"))
	if err := store.SaveDLCs(ctx, 100, []CatalogGame{second}, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() second failed: %v", err)
	}

	if got := countGamePlatforms(t, store, 201); got != 1 {
		t.Errorf("game_platforms for 201 = %d, want 1", got)
	}
}

func TestSaveDLCsEmpty(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	if err := store.SaveDLCs(ctx, 100, nil, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.Game.DlcsFetchedAt == nil {
		t.Errorf("DlcsFetchedAt = nil, want set")
	}
	if len(details.DLCs) != 0 {
		t.Errorf("len(DLCs) = %d, want 0", len(details.DLCs))
	}
}

// TestSaveDLCsMissingParent checks that a save fails and stores nothing when the base game is not in the catalog.
func TestSaveDLCsMissingParent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	dlc := newDLC(201, 100, "DLC A", releasedAt, newCatalogPlatform(6, "PC"))
	err := store.SaveDLCs(ctx, 100, []CatalogGame{dlc}, time.Now().UTC())
	if err == nil {
		t.Fatal("SaveDLCs() error = nil, want an error")
	}

	// The transaction must roll back, so the DLC and its platform links are not stored either.
	if _, err := store.queries.GetGameByIGDBID(ctx, 201); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("GetGameByIGDBID(201) error = %v, want %v", err, sql.ErrNoRows)
	}
	var links int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_platforms`).Scan(&links); err != nil {
		t.Fatalf("count game_platforms failed: %v", err)
	}
	if links != 0 {
		t.Errorf("game_platforms count = %d, want 0", links)
	}
}

func TestSaveDLCsTwice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)
	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	first := []CatalogGame{
		newDLC(201, 100, "DLC A", releasedAt),
		newDLC(202, 100, "DLC B", releasedAt.AddDate(0, 1, 0)),
	}
	if err := store.SaveDLCs(ctx, 100, first, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() first failed: %v", err)
	}
	second := []CatalogGame{
		newDLC(201, 100, "DLC A Renamed", releasedAt),
		newDLC(202, 100, "DLC B", releasedAt.AddDate(0, 1, 0)),
	}
	if err := store.SaveDLCs(ctx, 100, second, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() second failed: %v", err)
	}

	details := getGame(t, store, 100)
	if len(details.DLCs) != 2 {
		t.Fatalf("len(DLCs) = %d, want 2", len(details.DLCs))
	}
	i := slices.IndexFunc(details.DLCs, func(g GameDLC) bool { return g.Game.IgdbID == 201 })
	if i == -1 {
		t.Fatalf("DLC 201 not found in DLCs")
	}
	if details.DLCs[i].Game.Title != "DLC A Renamed" {
		t.Errorf("DLC 201 Title = %q, want %q", details.DLCs[i].Game.Title, "DLC A Renamed")
	}
}

func TestSaveDLCsExcludesStandaloneExpansion(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)
	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := store.SaveDLCs(ctx, 100, []CatalogGame{newDLC(201, 100, "DLC A", releasedAt)}, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}
	standalone := newDLC(300, 100, "Standalone Expansion", releasedAt)
	standalone.GameType = igdb.GameTypeStandaloneExpansion
	if err := store.SaveGame(ctx, standalone, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if len(details.DLCs) != 1 {
		t.Fatalf("len(DLCs) = %d, want 1", len(details.DLCs))
	}
	if slices.ContainsFunc(details.DLCs, func(g GameDLC) bool { return g.Game.IgdbID == 300 }) {
		t.Errorf("DLCs contains standalone expansion 300, want it excluded")
	}
}

func TestSetDLCOwned(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, true); err != nil {
		t.Fatalf("SetDLCOwned() failed: %v", err)
	}

	copyDLCs := getGame(t, store, 100).CopyDLCs
	assertCopyDLCs(t, copyDLCs[6], map[int64]bool{201: true, 202: false})
	assertCopyDLCs(t, copyDLCs[48], map[int64]bool{201: false})
}

func TestSetDLCOwnedTwice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	for i := range 2 {
		if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, true); err != nil {
			t.Fatalf("SetDLCOwned() call %d failed: %v", i+1, err)
		}
	}

	assertCopyDLCs(t, getGame(t, store, 100).CopyDLCs[6], map[int64]bool{201: true, 202: false})
}

// TestSetDLCOwnedUnown checks that SetDLCOwned with false removes the ownership of an owned DLC.
func TestSetDLCOwnedUnown(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, true); err != nil {
		t.Fatalf("SetDLCOwned(true) failed: %v", err)
	}
	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, false); err != nil {
		t.Fatalf("SetDLCOwned(false) failed: %v", err)
	}

	assertCopyDLCs(t, getGame(t, store, 100).CopyDLCs[6], map[int64]bool{201: false, 202: false})
}

// TestSetDLCOwnedUnownNotOwned checks that SetDLCOwned with false counts as success for a DLC that is not owned.
func TestSetDLCOwnedUnownNotOwned(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, false); err != nil {
		t.Fatalf("SetDLCOwned(false) failed: %v", err)
	}

	assertCopyDLCs(t, getGame(t, store, 100).CopyDLCs[6], map[int64]bool{201: false, 202: false})
}

func TestSetDLCOwnedCopyDLCNotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		platformIGDBID int64
		dlcIGDBID      int64
	}{
		{"dlc not on platform", 48, 202},
		{"no copy on platform", 130, 201},
		{"other game's dlc", 6, 401},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			setupDLCOwnership(t, store)

			err := store.SetDLCOwned(t.Context(), 1, 100, tt.platformIGDBID, tt.dlcIGDBID, true)
			if !errors.Is(err, ErrDLCNotOnCopy) {
				t.Errorf("SetDLCOwned() error = %v, want %v", err, ErrDLCNotOnCopy)
			}
		})
	}
}

func TestSetDLCOwnedUserGameNotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		igdbID int64
	}{
		{"wishlisted", 500},
		{"not in library", 999},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			setupDLCOwnership(t, store)
			if err := store.AddToWishlist(t.Context(), 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}

			err := store.SetDLCOwned(t.Context(), 1, tt.igdbID, 6, 201, true)
			if !errors.Is(err, ErrUserGameNotFound) {
				t.Errorf("SetDLCOwned() error = %v, want %v", err, ErrUserGameNotFound)
			}
		})
	}
}

func TestAddDLCToLibrary(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	if err := store.AddDLCToLibrary(t.Context(), 1, 100, 201, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary() failed: %v", err)
	}

	details := getGame(t, store, 100)
	assertDLCStatus(t, findDLC(t, details, 201), GameStatusBacklog)
	if findDLC(t, details, 202).InLibrary {
		t.Errorf("DLC 202 InLibrary = true, want false")
	}
}

func TestAddDLCToLibraryTwice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	if err := store.AddDLCToLibrary(ctx, 1, 100, 201, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary() first failed: %v", err)
	}
	if err := store.UpdateGameDetails(ctx, 1, 201, GameDetails{Status: GameStatusCompleted}); err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}
	if err := store.AddDLCToLibrary(ctx, 1, 100, 201, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary() second failed: %v", err)
	}

	assertDLCStatus(t, findDLC(t, getGame(t, store, 100), 201), GameStatusCompleted)
}

func TestAddDLCToLibraryKeepsOwnership(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, true); err != nil {
		t.Fatalf("SetDLCOwned() failed: %v", err)
	}
	if err := store.AddDLCToLibrary(ctx, 1, 100, 201, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary() failed: %v", err)
	}

	assertCopyDLCs(t, getGame(t, store, 100).CopyDLCs[6], map[int64]bool{201: true, 202: false})
}

func TestAddDLCToLibraryNotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		dlcIGDBID int64
	}{
		{"unknown dlc", 999},
		{"other game's dlc", 401},
		{"standalone expansion", 501},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			setupDLCOwnership(t, store)
			standalone := newDLC(501, 100, "Standalone Expansion", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
			standalone.GameType = igdb.GameTypeStandaloneExpansion
			if err := store.SaveGame(ctx, standalone, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() failed: %v", err)
			}

			err := store.AddDLCToLibrary(ctx, 1, 100, tt.dlcIGDBID, time.Now().UTC())
			if !errors.Is(err, ErrDLCNotFound) {
				t.Errorf("AddDLCToLibrary() error = %v, want %v", err, ErrDLCNotFound)
			}
		})
	}
}

func TestAddDLCToLibraryUserGameNotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		igdbID int64
	}{
		{"wishlisted", 500},
		{"not in library", 999},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			setupDLCOwnership(t, store)
			if err := store.AddToWishlist(t.Context(), 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}

			err := store.AddDLCToLibrary(t.Context(), 1, tt.igdbID, 201, time.Now().UTC())
			if !errors.Is(err, ErrUserGameNotFound) {
				t.Errorf("AddDLCToLibrary() error = %v, want %v", err, ErrUserGameNotFound)
			}
		})
	}
}

func TestGetGameCopyDLCs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	platforms := []CatalogPlatform{
		newCatalogPlatform(6, "PC"),
		newCatalogPlatform(48, "PS4"),
		newCatalogPlatform(130, "Switch"),
	}
	game := newCatalogGame(100, "Test Game", platforms...)
	for _, platform := range platforms {
		if err := store.AddToLibrary(ctx, 1, game, &platform.IGDBID, time.Now().UTC()); err != nil {
			t.Fatalf("AddToLibrary(%s) failed: %v", platform.Name, err)
		}
	}

	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	dlcs := []CatalogGame{
		newDLC(201, 100, "DLC A", releasedAt, newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4")),
		newDLC(202, 100, "DLC B", releasedAt.AddDate(0, 1, 0), newCatalogPlatform(6, "PC")),
	}
	if err := store.SaveDLCs(ctx, 100, dlcs, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}

	if err := store.SetDLCOwned(ctx, 1, 100, 6, 201, true); err != nil {
		t.Fatalf("SetDLCOwned() failed: %v", err)
	}

	copyDLCs := getGame(t, store, 100).CopyDLCs

	assertCopyDLCs(t, copyDLCs[6], map[int64]bool{201: true, 202: false})
	assertCopyDLCs(t, copyDLCs[48], map[int64]bool{201: false})

	if len(copyDLCs[130]) != 0 {
		t.Errorf("len(CopyDLCs[130]) = %d, want 0", len(copyDLCs[130]))
	}
}

// TestGetGameOwnedDLC checks that a DLC has its base game and the platform on which the user owns the DLC.
func TestGetGameOwnedDLC(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupLibraryDLCs(t, store)

	details := getGame(t, store, 201)
	if details.Parent == nil || details.Parent.IgdbID != 100 {
		t.Errorf("Parent = %v, want game 100", derefOrNil(details.Parent))
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 6)
}

// TestGetGameUnownedLibraryDLC checks that a DLC that is in the library but not owned has its base game and no owned
// platforms.
func TestGetGameUnownedLibraryDLC(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupLibraryDLCs(t, store)

	details := getGame(t, store, 202)
	if details.Parent == nil || details.Parent.IgdbID != 100 {
		t.Errorf("Parent = %v, want game 100", derefOrNil(details.Parent))
	}
	assertPlatformIDs(t, details.OwnedPlatforms)
}

// TestGetGameParentOfLibraryDLC checks that a base game has no base game itself, and keeps its own owned platforms.
func TestGetGameParentOfLibraryDLC(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupLibraryDLCs(t, store)

	details := getGame(t, store, 100)
	if details.Parent != nil {
		t.Errorf("Parent = %v, want nil", *details.Parent)
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 6, 48)
}

// TestGetGameStandaloneExpansion checks that a standalone expansion counts as a game of its own: it has no base game,
// although IGDB gives it a parent, and it has its own owned platforms.
func TestGetGameStandaloneExpansion(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupLibraryDLCs(t, store)

	standalone := newDLC(501, 100, "Standalone Expansion", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	standalone.GameType = igdb.GameTypeStandaloneExpansion
	standalone.Platforms = []CatalogPlatform{newCatalogPlatform(130, "Switch")}
	if err := store.AddToLibrary(ctx, 1, standalone, new(int64(130)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	details := getGame(t, store, 501)
	if details.Parent != nil {
		t.Errorf("Parent = %v, want nil", *details.Parent)
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 130)
}

func TestGetGameDLCParentInLibrary(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupLibraryDLCs(t, store)

	details := getGame(t, store, 202)
	if !details.ParentInLibrary {
		t.Error("ParentInLibrary = false, want true")
	}
}

func TestGetGameDLCParentWishlisted(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	if err := store.AddToWishlist(ctx, 1, newCatalogGame(100, "Test Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	dlc := newDLC(201, 100, "Test DLC", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := store.SaveGame(ctx, dlc, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 201)
	if details.Parent == nil || details.Parent.IgdbID != 100 {
		t.Errorf("Parent = %v, want game 100", derefOrNil(details.Parent))
	}
	if details.ParentInLibrary {
		t.Error("ParentInLibrary = true, want false")
	}
}

func TestGetGameDLCParentNotInCatalog(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	dlc := newDLC(201, 100, "Orphan DLC", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := store.SaveGame(t.Context(), dlc, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 201)
	if details.Parent != nil {
		t.Errorf("Parent = %v, want nil", *details.Parent)
	}
	if details.ParentInLibrary {
		t.Error("ParentInLibrary = true, want false")
	}
}

func TestAddToLibraryKeepsDLCsFetchedAt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	if err := store.SaveDLCs(ctx, 100, nil, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"))
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.Game.DlcsFetchedAt == nil {
		t.Errorf("DlcsFetchedAt = nil, want still set")
	}
}
