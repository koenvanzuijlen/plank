package database

import (
	"testing"
	"time"
)

func TestListWishlist(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	added := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(100, "Test Game"), added); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	entries, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(ListWishlist()) = %d, want 1", len(entries))
	}
	if got := entries[0].Game.Title; got != "Test Game" {
		t.Errorf("entries[0].Game.Title = %q, want %q", got, "Test Game")
	}
	if got := entries[0].AddedAt; !got.Equal(added) {
		t.Errorf("entries[0].AddedAt = %v, want %v", got, added)
	}
}

func TestAddToWishlist(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game")
	now := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)

	if err := store.AddToWishlist(ctx, 1, game, now); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	wishlisted, err := store.queries.ListWishlistedUserGames(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlistedUserGames() failed: %v", err)
	}

	if len(wishlisted) != 1 {
		t.Fatalf("len(wishlisted) = %d, want 1", len(wishlisted))
	}
	if wishlisted[0].Game.Title != "Test Game" {
		t.Errorf("wishlisted[0].Game.Title = %q, want %q", wishlisted[0].Game.Title, "Test Game")
	}
	if wishlisted[0].UserGame.Status != nil {
		t.Errorf("wishlisted[0].UserGame.Status = %v, want %v", wishlisted[0].UserGame.Status, nil)
	}
	if got := wishlisted[0].UserGame.AddedAt; !got.Equal(now) {
		t.Errorf("wishlisted[0].UserGame.AddedAt = %v, want %v", got, now)
	}
}

func TestAddToWishlistDuplicate(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game")
	first := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	second := time.Date(2026, 2, 3, 4, 5, 0, 0, time.UTC)
	if err := store.AddToWishlist(ctx, 1, game, first); err != nil {
		t.Fatalf("AddToWishlist() first failed: %v", err)
	}
	if err := store.AddToWishlist(ctx, 1, game, second); err != nil {
		t.Fatalf("AddToWishlist() second error = %v, want nil", err)
	}

	entries, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(ListWishlist()) = %d, want 1", len(entries))
	}
	if got := entries[0].AddedAt; !got.Equal(first) {
		t.Errorf("entries[0].AddedAt = %v, want %v", got, first)
	}
}

// TestAddToWishlistSavesGameForExistingEntry checks that a repeated add commits the new game data.
func TestAddToWishlistSavesGameForExistingEntry(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	for _, title := range []string{"Old", "New"} {
		if err := store.AddToWishlist(t.Context(), 1, newCatalogGame(100, title), time.Now().UTC()); err != nil {
			t.Fatalf("AddToWishlist(%q) failed: %v", title, err)
		}
	}

	if got := getGame(t, store, 100).Game.Title; got != "New" {
		t.Errorf("Title = %q, want %q", got, "New")
	}
}

func TestAddToWishlistOwnedGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"))

	// Add the game to the collection first
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	// Attempt to add the same game to the wishlist
	if err := store.AddToWishlist(ctx, 1, game, time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() error = %v, want nil", err)
	}

	// Ensure wishlist is empty
	wishlisted, err := store.queries.ListWishlistedUserGames(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlistedUserGames() failed: %v", err)
	}
	if len(wishlisted) != 0 {
		t.Fatalf("len(wishlisted) = %d, want 0", len(wishlisted))
	}

	// Ensure the game is still in the collection
	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	if details.UserGame.Wishlisted {
		t.Errorf("Wishlisted = true, want false")
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 6)
}

func TestRemoveFromWishlist(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	if err := store.RemoveFromWishlist(ctx, 1, 500); err != nil {
		t.Fatalf("RemoveFromWishlist() failed: %v", err)
	}

	wishlisted, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(wishlisted) != 0 {
		t.Errorf("len(ListWishlist()) = %d, want 0", len(wishlisted))
	}
}

func TestRemoveFromWishlistNoEntry(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	if err := store.RemoveFromWishlist(ctx, 1, 999); err != nil {
		t.Errorf("RemoveFromWishlist() error = %v, want nil", err)
	}

	wishlisted, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(wishlisted) != 1 {
		t.Errorf("len(ListWishlist()) = %d, want 1", len(wishlisted))
	}
}

func TestRemoveFromWishlistLibraryGame(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	if err := store.RemoveFromWishlist(t.Context(), 1, 100); err != nil {
		t.Errorf("RemoveFromWishlist() error = %v, want nil", err)
	}

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 11)
}
