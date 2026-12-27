package database

import (
	"errors"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/igdb"
)

func TestGetGameOwned(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	if details.Game.Title != "Test Game" {
		t.Errorf("Title = %v, want %v", details.Game.Title, "Test Game")
	}
	if details.UserGame.Status == nil || *details.UserGame.Status != "backlog" {
		t.Errorf("UserGame.Status = %v, want %v", derefOrNil(details.UserGame.Status), "backlog")
	}
	if details.UserGame.Wishlisted {
		t.Errorf("UserGame.Wishlisted = %v, want %v", details.UserGame.Wishlisted, false)
	}
	if len(details.OwnedPlatforms) != 1 {
		t.Fatalf("len(Platforms) = %d, want 1", len(details.OwnedPlatforms))
	}
	if details.OwnedPlatforms[0].Name != "Xbox" {
		t.Errorf("Platform.Name = %v, want %v", details.OwnedPlatforms[0].Name, "Xbox")
	}
	if len(details.Playthroughs) != 0 {
		t.Errorf("len(Playthroughs) = %d, want 0", len(details.Playthroughs))
	}
}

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
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	if details.Game.Title != "Test Game" {
		t.Errorf("Title = %v, want %v", details.Game.Title, "Test Game")
	}
	if details.UserGame.Status != nil {
		t.Errorf("UserGame.Status = %v, want %v", derefOrNil(details.UserGame.Status), nil)
	}
	if !details.UserGame.Wishlisted {
		t.Errorf("UserGame.Wishlisted = %v, want %v", details.UserGame.Wishlisted, true)
	}
	if len(details.OwnedPlatforms) != 0 {
		t.Errorf("len(Platforms) = %d, want 0", len(details.OwnedPlatforms))
	}
}

func TestGetGameNotInCatalog(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	_, err := store.GetGame(t.Context(), 1, 999)
	if !errors.Is(err, ErrGameNotInCatalog) {
		t.Fatalf("GetGame() error = %v, want %v", err, ErrGameNotInCatalog)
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
	if details.UserGame != nil {
		t.Errorf("UserGame = %+v, want nil", *details.UserGame)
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

func TestGetGameOwnedDLCNotInLibrary(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupDLCOwnership(t, store)
	if err := store.SetDLCOwned(t.Context(), 1, 100, 6, 201, true); err != nil {
		t.Fatalf("SetDLCOwned() failed: %v", err)
	}

	details := getGame(t, store, 201)
	if details.UserGame != nil {
		t.Errorf("UserGame = %+v, want nil", *details.UserGame)
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 6)
}

// TestGetGameDLCWithoutParent checks that GetGame returns a DLC that has no base game in IGDB.
func TestGetGameDLCWithoutParent(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	dlc := newCatalogGame(500, "Episode")
	dlc.GameType = igdb.GameTypeDLCAddon
	if err := store.SaveGame(t.Context(), dlc, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 500)
	if details.Parent != nil {
		t.Errorf("Parent = %+v, want nil", *details.Parent)
	}
	if details.ParentInLibrary {
		t.Error("ParentInLibrary = true, want false")
	}
}
