package database

import (
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/igdb"
)

func TestGetGameWithPlaythroughs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	platformIGDBID := int64(11)

	game := newCatalogGame(100, "Test Game", newCatalogPlatform(platformIGDBID, "Xbox"))
	err := store.AddToLibrary(ctx, 1, game, &platformIGDBID, time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	name := "Test Playthrough newer"
	_, err = store.StartPlaythrough(ctx, 1, 100, &platformIGDBID, &name, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	name = "Test Playthrough older"
	_, err = store.StartPlaythrough(ctx, 1, 100, nil, &name, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("StartPlaythrough() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if len(details.Playthroughs) != 2 {
		t.Fatalf("len(Playthroughs) = %d, want 2", len(details.Playthroughs))
	}
	// Should be ordered by the time they were started, with the newest first
	if details.Playthroughs[0].Playthrough.Name == nil || *details.Playthroughs[0].Playthrough.Name != "Test Playthrough newer" {
		t.Errorf("Playthroughs[0].Name = %v, want %v", derefOrNil(details.Playthroughs[0].Playthrough.Name), "Test Playthrough newer")
	}
	if details.Playthroughs[0].PlatformName == nil || *details.Playthroughs[0].PlatformName != "Xbox" {
		t.Errorf("Playthroughs[0].PlatformName = %v, want %v", derefOrNil(details.Playthroughs[0].PlatformName), "Xbox")
	}
	if details.Playthroughs[0].PlatformIgdbID == nil || *details.Playthroughs[0].PlatformIgdbID != 11 {
		t.Errorf("Playthroughs[0].PlatformIgdbID = %v, want %v", derefOrNil(details.Playthroughs[0].PlatformIgdbID), 11)
	}
	if details.Playthroughs[1].Playthrough.Name == nil || *details.Playthroughs[1].Playthrough.Name != "Test Playthrough older" {
		t.Errorf("Playthroughs[1].Name = %v, want %v", derefOrNil(details.Playthroughs[1].Playthrough.Name), "Test Playthrough older")
	}
	if details.Playthroughs[1].PlatformName != nil {
		t.Errorf("Playthroughs[1].PlatformName = %v, want %v", derefOrNil(details.Playthroughs[1].PlatformName), nil)
	}
	if details.Playthroughs[1].PlatformIgdbID != nil {
		t.Errorf("Playthroughs[1].PlatformIgdbID = %v, want %v", derefOrNil(details.Playthroughs[1].PlatformIgdbID), nil)
	}
}

func TestGetGameWishlist(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	// Add a game to the user's wishlist before attempting to retrieve it
	err := store.AddToWishlist(ctx, 1, newCatalogGame(100, "Test Game"), time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.InLibrary {
		t.Error("InLibrary = true, want false")
	}
	if !details.Wishlisted {
		t.Error("Wishlisted = false, want true")
	}
	if details.Game.Title != "Test Game" {
		t.Errorf("Title = %v, want %v", details.Game.Title, "Test Game")
	}
	if details.Status != "" {
		t.Errorf("Status = %q, want %q", details.Status, "")
	}
	if len(details.OwnedPlatforms) != 0 {
		t.Errorf("len(Platforms) = %d, want 0", len(details.OwnedPlatforms))
	}
}

func TestGetGameCatalogOnly(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	if err := store.SaveGame(ctx, newCatalogGame(100, "Test Game"), time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}
	releasedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	dlcs := []CatalogGame{
		newDLC(201, 100, "DLC A", releasedAt, newCatalogPlatform(6, "PC")),
		newDLC(202, 100, "DLC B", releasedAt, newCatalogPlatform(6, "PC")),
	}
	if err := store.SaveDLCs(ctx, 100, dlcs, time.Now().UTC()); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.Game.Title != "Test Game" {
		t.Errorf("Title = %v, want %v", details.Game.Title, "Test Game")
	}
	if details.InLibrary || details.Wishlisted {
		t.Errorf("InLibrary = %v, Wishlisted = %v, want both false", details.InLibrary, details.Wishlisted)
	}
	if len(details.OwnedPlatforms) != 0 {
		t.Errorf("len(OwnedPlatforms) = %d, want 0", len(details.OwnedPlatforms))
	}
	if len(details.Playthroughs) != 0 {
		t.Errorf("len(Playthroughs) = %d, want 0", len(details.Playthroughs))
	}
	if len(details.CopyDLCs) != 0 {
		t.Errorf("len(CopyDLCs) = %d, want 0", len(details.CopyDLCs))
	}
	if len(details.DLCs) != 2 {
		t.Fatalf("len(DLCs) = %d, want 2", len(details.DLCs))
	}
	for _, igdbID := range []int64{201, 202} {
		if findDLC(t, details, igdbID).InLibrary {
			t.Errorf("DLC %d InLibrary = true, want false", igdbID)
		}
	}
}

// TestGetGameDLC checks the base game of a DLC, the platforms on which the user owns the DLC, and whether the base game
// is in the library.
func TestGetGameDLC(t *testing.T) {
	t.Parallel()
	dlc := newDLC(201, 100, "Test DLC", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	dlcWithoutParent := newCatalogGame(500, "Episode")
	dlcWithoutParent.GameType = igdb.GameTypeDLCAddon

	tests := []struct {
		name                string
		setup               func(t *testing.T, store *Store)
		dlcIGDBID           int64
		wantParent          int64 // IGDB ID; 0 for a DLC without a base game
		wantOwnedPlatforms  []int64
		wantParentInLibrary bool
	}{
		{"owned, in the library", setupLibraryDLCs, 201, 100, []int64{6}, true},
		{"not owned, in the library", setupLibraryDLCs, 202, 100, nil, true},
		{"owned, not in the library", func(t *testing.T, store *Store) {
			setupDLCOwnership(t, store)
			if err := store.SetDLCOwned(t.Context(), 1, 100, 6, 201, true); err != nil {
				t.Fatalf("SetDLCOwned() failed: %v", err)
			}
		}, 201, 100, []int64{6}, true},
		{"base game on the wishlist", func(t *testing.T, store *Store) {
			if err := store.AddToWishlist(t.Context(), 1, newCatalogGame(100, "Test Game"), time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}
			if err := store.SaveGame(t.Context(), dlc, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() failed: %v", err)
			}
		}, 201, 100, nil, false},
		{"base game not in the catalog", func(t *testing.T, store *Store) {
			if err := store.SaveGame(t.Context(), dlc, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() failed: %v", err)
			}
		}, 201, 0, nil, false},
		{"no base game in IGDB", func(t *testing.T, store *Store) {
			if err := store.SaveGame(t.Context(), dlcWithoutParent, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() failed: %v", err)
			}
		}, 500, 0, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			tt.setup(t, store)

			details := getGame(t, store, tt.dlcIGDBID)
			var parent int64
			if details.Parent != nil {
				parent = details.Parent.IgdbID
			}
			if parent != tt.wantParent {
				t.Errorf("Parent IGDB ID = %d, want %d", parent, tt.wantParent)
			}
			assertPlatformIDs(t, details.OwnedPlatforms, tt.wantOwnedPlatforms...)
			if details.ParentInLibrary != tt.wantParentInLibrary {
				t.Errorf("ParentInLibrary = %v, want %v", details.ParentInLibrary, tt.wantParentInLibrary)
			}
		})
	}
}
