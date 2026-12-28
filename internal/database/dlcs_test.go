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

// TestSetDLCOwned checks that SetDLCOwned sets the ownership of the given DLC on the given copy, and that the same
// value twice counts as success. Each step starts with the result of the step before it.
func TestSetDLCOwned(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	steps := []struct {
		name  string
		owned bool
	}{
		{"own", true},
		{"own again", true},
		{"disown", false},
		{"disown again", false},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			if err := store.SetDLCOwned(t.Context(), 1, 100, 6, 201, step.owned); err != nil {
				t.Fatalf("SetDLCOwned(%v) error = %v, want nil", step.owned, err)
			}

			copyDLCs := getGame(t, store, 100).CopyDLCs
			assertCopyDLCs(t, copyDLCs[6], map[int64]bool{201: step.owned, 202: false})
			assertCopyDLCs(t, copyDLCs[48], map[int64]bool{201: false})
		})
	}
}

func TestSetDLCOwnedErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		igdbID         int64
		platformIGDBID int64
		dlcIGDBID      int64
		wantErr        error
	}{
		{"dlc not on platform", 100, 48, 202, ErrDLCNotOnCopy},
		{"no copy on platform", 100, 130, 201, ErrDLCNotOnCopy},
		{"other game's dlc", 100, 6, 401, ErrDLCNotOnCopy},
		{"wishlisted", 500, 6, 201, ErrUserGameNotFound},
		{"not in library", 999, 6, 201, ErrUserGameNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			setupDLCOwnership(t, store)
			if err := store.AddToWishlist(t.Context(), 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}

			err := store.SetDLCOwned(t.Context(), 1, tt.igdbID, tt.platformIGDBID, tt.dlcIGDBID, true)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("SetDLCOwned() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// TestAddDLCToLibrary checks that an add gives the DLC the status backlog, and that a second add keeps the status that
// the user gave it.
func TestAddDLCToLibrary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupDLCOwnership(t, store)

	if err := store.AddDLCToLibrary(ctx, 1, 100, 201, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary() first failed: %v", err)
	}

	details := getGame(t, store, 100)
	assertDLCStatus(t, findDLC(t, details, 201), GameStatusBacklog)
	if findDLC(t, details, 202).InLibrary {
		t.Errorf("DLC 202 InLibrary = true, want false")
	}

	if err := store.UpdateGameDetails(ctx, 1, 201, GameDetails{Status: GameStatusCompleted}); err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}
	if err := store.AddDLCToLibrary(ctx, 1, 100, 201, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary() second failed: %v", err)
	}

	assertDLCStatus(t, findDLC(t, getGame(t, store, 100), 201), GameStatusCompleted)
}

func TestAddDLCToLibraryErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		parentIGDBID int64
		dlcIGDBID    int64
		wantErr      error
	}{
		{"unknown dlc", 100, 999, ErrDLCNotFound},
		{"other game's dlc", 100, 401, ErrDLCNotFound},
		{"standalone expansion", 100, 501, ErrDLCNotFound},
		{"wishlisted", 500, 201, ErrUserGameNotFound},
		{"not in library", 999, 201, ErrUserGameNotFound},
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
			if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}

			err := store.AddDLCToLibrary(ctx, 1, tt.parentIGDBID, tt.dlcIGDBID, time.Now().UTC())
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("AddDLCToLibrary() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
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
