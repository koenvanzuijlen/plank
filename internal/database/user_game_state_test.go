package database

import (
	"maps"
	"testing"
	"time"
)

// TestListUserGameStates checks the state of a library game and a wishlist game, and that games of another user and
// unknown games are not in the map.
func TestListUserGameStates(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()
	now := time.Now().UTC()

	addOwnedGame(t, store, 1942)
	details := GameDetails{Status: GameStatusCompleted, Rating: new(int64(8))}
	if err := store.UpdateGameDetails(ctx, 1, 1942, details); err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}
	if err := store.AddToWishlist(ctx, CatalogGame{Game: newGameParams(80, "The Witcher")}, 1, now); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	other, err := store.CreateUser(ctx, "other", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser() failed: %v", err)
	}
	if err := store.AddToWishlist(ctx, CatalogGame{Game: newGameParams(478, "The Witcher 2")}, other.ID, now); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	got, err := store.ListUserGameStates(ctx, 1, []int64{1942, 80, 478, 999})
	if err != nil {
		t.Fatalf("ListUserGameStates() failed: %v", err)
	}
	want := map[int64]UserGameState{
		1942: {InLibrary: true, Status: GameStatusCompleted, Rating: 8},
		80:   {Wishlisted: true},
	}
	if !maps.Equal(got, want) {
		t.Errorf("ListUserGameStates() = %v, want %v", got, want)
	}
}

// TestListUserGameStatesEmpty checks that no IGDB IDs give an empty map and no error.
func TestListUserGameStatesEmpty(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	got, err := store.ListUserGameStates(t.Context(), 1, nil)
	if err != nil {
		t.Fatalf("ListUserGameStates() failed: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("ListUserGameStates() = %v, want an empty map", got)
	}
}
