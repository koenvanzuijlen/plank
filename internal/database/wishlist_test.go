package database

import (
	"testing"
	"time"
)

// TestAddToWishlistTwice checks that a second add saves the new game data, and keeps one entry with the first date.
func TestAddToWishlistTwice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	first := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	second := time.Date(2026, 2, 3, 4, 5, 0, 0, time.UTC)
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(100, "Old"), first); err != nil {
		t.Fatalf("AddToWishlist() first failed: %v", err)
	}
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(100, "New"), second); err != nil {
		t.Fatalf("AddToWishlist() second error = %v, want nil", err)
	}

	entries, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(ListWishlist()) = %d, want 1", len(entries))
	}
	if got := entries[0].Game.Title; got != "New" {
		t.Errorf("entries[0].Game.Title = %q, want %q", got, "New")
	}
	if got := entries[0].AddedAt; !got.Equal(first) {
		t.Errorf("entries[0].AddedAt = %v, want %v", got, first)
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
	if !details.InLibrary {
		t.Fatal("InLibrary = false, want true")
	}
	if details.Wishlisted {
		t.Errorf("Wishlisted = true, want false")
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 6)
}

// TestRemoveFromWishlist checks that a removal empties the wishlist, and that a second removal counts as success.
func TestRemoveFromWishlist(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	for i := range 2 {
		if err := store.RemoveFromWishlist(ctx, 1, 500); err != nil {
			t.Errorf("RemoveFromWishlist() call %d error = %v, want nil", i+1, err)
		}
	}

	wishlisted, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(wishlisted) != 0 {
		t.Errorf("len(ListWishlist()) = %d, want 0", len(wishlisted))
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
	if !details.InLibrary {
		t.Fatal("InLibrary = false, want true")
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 11)
}
