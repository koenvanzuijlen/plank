package database

import (
	"errors"
	"slices"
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

func TestUpdateGameDetails(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	// Update the status and rating of the game in the user's library
	rating := int64(5)
	err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusPlaying, Rating: &rating})
	if err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	if details.Game.Title != "Test Game" {
		t.Errorf("Title = %v, want %v", details.Game.Title, "Test Game")
	}
	if details.UserGame.Status == nil || *details.UserGame.Status != "playing" {
		t.Errorf("UserGame.Status = %v, want %v", derefOrNil(details.UserGame.Status), "playing")
	}
	if details.UserGame.Rating == nil || *details.UserGame.Rating != 5 {
		t.Errorf("UserGame.Rating = %v, want %v", derefOrNil(details.UserGame.Rating), 5)
	}
}

func TestUpdateGameDetailsInvalidStatus(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	// Attempt to update the game with an invalid status, which should be rejected
	rating := int64(5)
	err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: "invalid_status", Rating: &rating})
	if !errors.Is(err, ErrInvalidGameStatus) {
		t.Fatalf("UpdateGameDetails() error = %v, want %v", err, ErrInvalidGameStatus)
	}

	// Verify the status and rating were left unchanged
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
	if details.UserGame.Rating != nil {
		t.Errorf("UserGame.Rating = %v, want %v", derefOrNil(details.UserGame.Rating), nil)
	}
}

func TestUpdateGameDetailsClearRating(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	// Update the status and rating of the game in the user's library
	rating := int64(5)
	err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusPlaying, Rating: &rating})
	if err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}

	// Verify the rating was set
	userGame := getUserGame(t, store, 100)
	if userGame.Rating == nil || *userGame.Rating != 5 {
		t.Errorf("UserGame.Rating = %v, want %v", derefOrNil(userGame.Rating), 5)
	}

	// Clear the rating by passing nil
	err = store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusPlaying})
	if err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}

	// Verify the rating was cleared
	userGame = getUserGame(t, store, 100)
	if userGame.Rating != nil {
		t.Errorf("UserGame.Rating = %v, want %v", derefOrNil(userGame.Rating), nil)
	}
}

func TestUpdateGameDetailsNotes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	addOwnedGame(t, store, 100)

	rating := int64(7)
	notes := "Buy the GOTY edition"
	err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusPlaying, Rating: &rating, Notes: &notes})
	if err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}

	userGame := getUserGame(t, store, 100)
	if userGame.Status == nil || *userGame.Status != "playing" {
		t.Errorf("UserGame.Status = %v, want %v", derefOrNil(userGame.Status), "playing")
	}
	if userGame.Rating == nil || *userGame.Rating != 7 {
		t.Errorf("UserGame.Rating = %v, want %v", derefOrNil(userGame.Rating), 7)
	}
	if userGame.Notes == nil || *userGame.Notes != notes {
		t.Errorf("UserGame.Notes = %v, want %q", derefOrNil(userGame.Notes), notes)
	}

	// Updating without notes clears them
	err = store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusPlaying, Rating: &rating})
	if err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}

	userGame = getUserGame(t, store, 100)
	if userGame.Notes != nil {
		t.Errorf("UserGame.Notes = %v, want %v", derefOrNil(userGame.Notes), nil)
	}
}

func TestUpdateGameDetailsWishlistedGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	// Add a game to the user's wishlist only
	err := store.AddToWishlist(ctx, 1, newCatalogGame(100, "Test Game"), time.Now().UTC())
	if err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	// Attempt to update a wishlisted game, which should fail since it isn't owned
	err = store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusPlaying})
	if !errors.Is(err, ErrUserGameNotFound) {
		t.Fatalf("UpdateGameDetails() error = %v, want %v", err, ErrUserGameNotFound)
	}

	// Verify the wishlisted game was left without a status
	userGame := getUserGame(t, store, 100)
	if userGame.Status != nil {
		t.Errorf("UserGame.Status = %v, want %v", derefOrNil(userGame.Status), nil)
	}
}

// setupRemoveUserGame extends setupLibraryDLCs with playthroughs on 100 and 201 and adds game 300's DLC 401 to the
// library.
func setupRemoveUserGame(t *testing.T, store *Store) {
	t.Helper()
	ctx := t.Context()
	setupLibraryDLCs(t, store)
	for _, igdbID := range []int64{100, 201} {
		if _, err := store.StartPlaythrough(ctx, 1, igdbID, nil, nil, time.Now().UTC()); err != nil {
			t.Fatalf("StartPlaythrough(%d) failed: %v", igdbID, err)
		}
	}
	if err := store.AddDLCToLibrary(ctx, 1, 300, 401, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary(401) failed: %v", err)
	}
}

func TestEditLibraryGames(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	for _, igdbID := range []int64{100, 101, 102} {
		addOwnedGame(t, store, igdbID)
	}
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(103, "Wishlisted Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist(103) failed: %v", err)
	}
	anna, err := store.CreateUser(ctx, "anna", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser(anna) failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, anna.ID, newCatalogGame(100, "Test Game"), nil, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary(100) for anna failed: %v", err)
	}

	edit := LibraryEdit{Status: new(GameStatus("completed"))}
	err = store.EditLibraryGames(ctx, 1, []int64{100, 101, 103, 999}, edit, time.Now().UTC())
	if err != nil {
		t.Fatalf("EditLibraryGames() failed: %v", err)
	}

	tests := []struct {
		name       string
		userID     int64
		igdbID     int64
		wantStatus any
	}{
		{"selected game", 1, 100, "completed"},
		{"second selected game", 1, 101, "completed"},
		{"game not selected", 1, 102, "backlog"},
		{"wishlisted game skipped", 1, 103, nil},
		{"other user's game", anna.ID, 100, "backlog"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			details, err := store.GetGame(ctx, tt.userID, tt.igdbID)
			if err != nil {
				t.Fatalf("GetGame(%d, %d) failed: %v", tt.userID, tt.igdbID, err)
			}
			if details.UserGame == nil {
				t.Fatalf("GetGame(%d, %d).UserGame = nil, want an entry", tt.userID, tt.igdbID)
			}
			if got := derefOrNil(details.UserGame.Status); got != tt.wantStatus {
				t.Errorf("UserGame.Status = %v, want %v", got, tt.wantStatus)
			}
		})
	}

	if userGame := getUserGame(t, store, 103); !userGame.Wishlisted {
		t.Errorf("UserGame.Wishlisted = %v, want %v", userGame.Wishlisted, true)
	}
}

func TestEditLibraryGamesNoChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		igdbIDs []int64
		edit    LibraryEdit
		wantErr error
	}{
		{"invalid status", []int64{100}, LibraryEdit{Status: new(GameStatus("bogus"))}, ErrInvalidGameStatus},
		{"no change", []int64{100}, LibraryEdit{}, nil},
		{"no games", []int64{}, LibraryEdit{Status: new(GameStatus("completed"))}, nil},
		{"list without games", []int64{}, LibraryEdit{GameListID: new(int64(99))}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			addOwnedGame(t, store, 100)

			err := store.EditLibraryGames(t.Context(), 1, tt.igdbIDs, tt.edit, time.Now().UTC())
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("EditLibraryGames() error = %v, want %v", err, tt.wantErr)
			}

			userGame := getUserGame(t, store, 100)
			if got := derefOrNil(userGame.Status); got != "backlog" {
				t.Errorf("UserGame.Status = %v, want %v", got, "backlog")
			}
		})
	}
}

// TestEditLibraryGamesGameList checks that a mass edit with a list adds only the library games of the user, that a
// game already in the list keeps its first date, and that the status does not change.
func TestEditLibraryGamesGameList(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	t1 := gameListT1
	t2 := t1.Add(time.Hour)

	for _, igdbID := range []int64{100, 101, 102} {
		addOwnedGame(t, store, igdbID)
	}
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(103, "Wishlisted Game"), t1); err != nil {
		t.Fatalf("AddToWishlist(103) failed: %v", err)
	}
	anna, err := store.CreateUser(ctx, "anna", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser(anna) failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, anna.ID, newCatalogGame(104, "Anna Game"), nil, t1); err != nil {
		t.Fatalf("AddToLibrary(104) for anna failed: %v", err)
	}
	list := createGameList(t, store, 1, "RPGs")
	addToGameList(t, store, 1, list.ID, newCatalogGame(101, "Test Game"), t1)

	err = store.EditLibraryGames(ctx, 1, []int64{100, 101, 103, 104, 999}, LibraryEdit{GameListID: &list.ID}, t2)
	if err != nil {
		t.Fatalf("EditLibraryGames() failed: %v", err)
	}

	entries, err := store.ListGameListEntries(ctx, 1, list.ID)
	if err != nil {
		t.Fatalf("ListGameListEntries() failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len(ListGameListEntries()) = %d, want 2", len(entries))
	}

	// Both games have the title "Test Game", so the IGDB ID decides the order.
	tests := []struct {
		wantIGDBID  int64
		wantAddedAt time.Time
	}{
		{100, t2},
		{101, t1},
	}
	for i, tt := range tests {
		if got := entries[i].Game.IgdbID; got != tt.wantIGDBID {
			t.Errorf("entries[%d].Game.IgdbID = %d, want %d", i, got, tt.wantIGDBID)
		}
		if got := entries[i].AddedAt; !got.Equal(tt.wantAddedAt) {
			t.Errorf("entries[%d].AddedAt = %v, want %v", i, got, tt.wantAddedAt)
		}
	}

	if got := derefOrNil(getUserGame(t, store, 100).Status); got != "backlog" {
		t.Errorf("UserGame.Status = %v, want %v", got, "backlog")
	}
}

// TestEditLibraryGamesStatusAndGameList checks that one mass edit changes the status and adds the game to the list.
func TestEditLibraryGamesStatusAndGameList(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)
	list := createGameList(t, store, 1, "RPGs")

	edit := LibraryEdit{Status: new(GameStatus("completed")), GameListID: &list.ID}
	if err := store.EditLibraryGames(ctx, 1, []int64{100}, edit, gameListT1); err != nil {
		t.Fatalf("EditLibraryGames() failed: %v", err)
	}

	if got := derefOrNil(getUserGame(t, store, 100).Status); got != "completed" {
		t.Errorf("UserGame.Status = %v, want %v", got, "completed")
	}
	entries, err := store.ListGameListEntries(ctx, 1, list.ID)
	if err != nil {
		t.Fatalf("ListGameListEntries() failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Game.IgdbID != 100 {
		t.Errorf("ListGameListEntries() = %v, want game 100", entries)
	}
}

// TestEditLibraryGamesGameListNotFound checks that a list of another user or an unknown list changes nothing, also not
// the status.
func TestEditLibraryGamesGameListNotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		listID  int64
		wantErr error
	}{
		{"other user", 1, ErrGameListNotFound},
		{"unknown list", 99, ErrGameListNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)
			anna, err := store.CreateUser(ctx, "anna", "hash", UserRoleUser)
			if err != nil {
				t.Fatalf("CreateUser(anna) failed: %v", err)
			}
			createGameList(t, store, anna.ID, "Mine")

			edit := LibraryEdit{Status: new(GameStatus("completed")), GameListID: new(tt.listID)}
			err = store.EditLibraryGames(ctx, 1, []int64{100}, edit, gameListT1)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("EditLibraryGames() error = %v, want %v", err, tt.wantErr)
			}

			if got := derefOrNil(getUserGame(t, store, 100).Status); got != "backlog" {
				t.Errorf("UserGame.Status = %v, want %v", got, "backlog")
			}
			entries, err := store.ListGameListEntries(ctx, anna.ID, 1)
			if err != nil {
				t.Fatalf("ListGameListEntries() failed: %v", err)
			}
			if len(entries) != 0 {
				t.Errorf("len(ListGameListEntries()) = %d, want 0", len(entries))
			}
		})
	}
}

func TestRemoveUserGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupRemoveUserGame(t, store)

	if err := store.RemoveUserGame(ctx, 1, 100, false); err != nil {
		t.Fatalf("RemoveUserGame() failed: %v", err)
	}

	for _, igdbID := range []int64{100, 201, 202} {
		if details := getGame(t, store, igdbID); details.UserGame != nil {
			t.Errorf("GetGame(%d) UserGame = %+v, want nil", igdbID, *details.UserGame)
		}
	}

	details := getGame(t, store, 300)
	assertDLCStatus(t, findDLC(t, details, 401), GameStatusBacklog)
	getGame(t, store, 401)

	if _, err := store.queries.GetGameByIGDBID(ctx, 201); err != nil {
		t.Errorf("GetGameByIGDBID(201) failed: %v", err)
	}
}

func TestRemoveUserGameReAdd(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupRemoveUserGame(t, store)

	if err := store.RemoveUserGame(ctx, 1, 100, false); err != nil {
		t.Fatalf("RemoveUserGame() failed: %v", err)
	}
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"))
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	if details.UserGame.Status == nil || *details.UserGame.Status != string(GameStatusBacklog) {
		t.Errorf("UserGame.Status = %v, want %q", derefOrNil(details.UserGame.Status), GameStatusBacklog)
	}
	if len(details.Playthroughs) != 0 {
		t.Errorf("len(Playthroughs) = %d, want 0", len(details.Playthroughs))
	}
	if findDLC(t, details, 201).InLibrary {
		t.Errorf("DLC 201 InLibrary = true, want false")
	}
	assertCopyDLCs(t, details.CopyDLCs[6], map[int64]bool{201: false, 202: false})
}

func TestRemoveUserGameLibraryDLC(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupRemoveUserGame(t, store)

	if err := store.RemoveUserGame(ctx, 1, 201, false); err != nil {
		t.Fatalf("RemoveUserGame() failed: %v", err)
	}

	if details := getGame(t, store, 201); details.UserGame != nil {
		t.Errorf("GetGame(201) UserGame = %+v, want nil", *details.UserGame)
	}
	assertCopyDLCs(t, getGame(t, store, 100).CopyDLCs[6], map[int64]bool{201: true, 202: false})
}

func TestRemoveUserGameWishlisted(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	if err := store.RemoveUserGame(ctx, 1, 500, true); err != nil {
		t.Fatalf("RemoveUserGame() failed: %v", err)
	}

	wishlisted, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(wishlisted) != 0 {
		t.Errorf("len(ListWishlist()) = %d, want 0", len(wishlisted))
	}
}

func TestRemoveUserGameKeepsStandaloneExpansion(t *testing.T) {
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

	if err := store.RemoveUserGame(ctx, 1, 100, false); err != nil {
		t.Fatalf("RemoveUserGame() failed: %v", err)
	}

	assertPlatformIDs(t, getGame(t, store, 501).OwnedPlatforms, 130)
}

func TestRemoveUserGameNotFound(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	err := store.RemoveUserGame(t.Context(), 1, 999, false)
	if !errors.Is(err, ErrUserGameNotFound) {
		t.Fatalf("RemoveUserGame() error = %v, want %v", err, ErrUserGameNotFound)
	}
}

func TestRemoveUserGameLibraryGameAsWishlisted(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	err := store.RemoveUserGame(t.Context(), 1, 100, true)
	if !errors.Is(err, ErrUserGameNotFound) {
		t.Fatalf("RemoveUserGame() error = %v, want %v", err, ErrUserGameNotFound)
	}

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 11)
}

func TestUpdateGameDetailsNotInLibrary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	// Attempt to update a game that doesn't exist in the library
	err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusPlaying})
	if !errors.Is(err, ErrUserGameNotFound) {
		t.Fatalf("UpdateGameDetails() error = %v, want %v", err, ErrUserGameNotFound)
	}
}

func TestListLibraryOrder(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupLibraryDLCs(t, store)
	if err := store.SetDLCOwned(ctx, 1, 100, 48, 201, true); err != nil {
		t.Fatalf("SetDLCOwned(201, PS4) failed: %v", err)
	}
	if err := store.SetDLCOwned(ctx, 1, 300, 6, 401, true); err != nil {
		t.Fatalf("SetDLCOwned(401, PC) failed: %v", err)
	}
	// Both main games are titled "Test Game"; rename 300 so the order is decided by title.
	if err := store.SaveGame(ctx, newCatalogGame(300, "Other Game"), time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame(300) failed: %v", err)
	}
	removed := newCatalogGame(500, "Removed Game", newCatalogPlatform(11, "Xbox"))
	if err := store.AddToLibrary(ctx, 1, removed, new(int64(11)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary(500) failed: %v", err)
	}
	if err := store.RemoveOwnedCopy(ctx, 1, 500, 11); err != nil {
		t.Fatalf("RemoveOwnedCopy(500) failed: %v", err)
	}
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(600, "Wishlisted Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist(600) failed: %v", err)
	}

	games, err := store.ListLibrary(ctx, 1)
	if err != nil {
		t.Fatalf("ListLibrary() failed: %v", err)
	}

	type entry struct {
		igdbID    int64
		platforms []string
	}
	got := make([]entry, 0, len(games))
	for _, g := range games {
		got = append(got, entry{igdbID: g.Game.IgdbID, platforms: g.Platforms})
	}
	want := []entry{
		{201, []string{"PC", "PS4"}},
		{202, []string{}},
		{300, []string{"PC"}},
		{500, []string{}},
		{100, []string{"PC", "PS4"}},
	}
	equal := slices.EqualFunc(got, want, func(a, b entry) bool {
		return a.igdbID == b.igdbID && slices.Equal(a.platforms, b.platforms)
	})
	if !equal {
		t.Errorf("ListLibrary() = %v, want %v", got, want)
	}
}

// TestListLibraryStatusAndRating checks the status, the rating and the added date of a library entry with a rating and
// of one without a rating.
func TestListLibraryStatusAndRating(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	t1 := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 3, 4, 5, 0, 0, time.UTC)

	if err := store.AddToLibrary(ctx, 1, newCatalogGame(100, "A"), nil, t1); err != nil {
		t.Fatalf("AddToLibrary(100) failed: %v", err)
	}
	details := GameDetails{Status: GameStatusCompleted, Rating: new(int64(9))}
	if err := store.UpdateGameDetails(ctx, 1, 100, details); err != nil {
		t.Fatalf("UpdateGameDetails(100) failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, newCatalogGame(200, "B"), nil, t2); err != nil {
		t.Fatalf("AddToLibrary(200) failed: %v", err)
	}

	games, err := store.ListLibrary(ctx, 1)
	if err != nil {
		t.Fatalf("ListLibrary() failed: %v", err)
	}
	if len(games) != 2 {
		t.Fatalf("len(ListLibrary()) = %d, want 2", len(games))
	}

	tests := []struct {
		wantIGDBID  int64
		wantStatus  GameStatus
		wantRating  int64
		wantAddedAt time.Time
	}{
		{wantIGDBID: 100, wantStatus: GameStatusCompleted, wantRating: 9, wantAddedAt: t1},
		{wantIGDBID: 200, wantStatus: GameStatusBacklog, wantRating: 0, wantAddedAt: t2},
	}
	for i, tt := range tests {
		got := games[i]
		if got.Game.IgdbID != tt.wantIGDBID {
			t.Errorf("games[%d].Game.IgdbID = %d, want %d", i, got.Game.IgdbID, tt.wantIGDBID)
		}
		if got.Status != tt.wantStatus {
			t.Errorf("games[%d].Status = %q, want %q", i, got.Status, tt.wantStatus)
		}
		if got.Rating != tt.wantRating {
			t.Errorf("games[%d].Rating = %d, want %d", i, got.Rating, tt.wantRating)
		}
		if !got.AddedAt.Equal(tt.wantAddedAt) {
			t.Errorf("games[%d].AddedAt = %v, want %v", i, got.AddedAt, tt.wantAddedAt)
		}
	}
}

func TestListLibraryEntry(t *testing.T) {
	t.Parallel()
	date := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 0, 0, 0, 0, time.UTC) }

	tests := []struct {
		name          string
		setup         func(t *testing.T, store *Store)
		wantPlatforms []string
		wantStarted   *time.Time
		wantFinished  *time.Time
	}{
		{
			name: "two platforms",
			setup: func(t *testing.T, store *Store) {
				addOwnedGame(t, store, 100)
				game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"))
				if err := store.AddToLibrary(t.Context(), 1, game, new(int64(6)), time.Now().UTC()); err != nil {
					t.Fatalf("AddToLibrary(PC) failed: %v", err)
				}
			},
			wantPlatforms: []string{"PC", "Xbox"},
		},
		{
			name: "no playthroughs",
			setup: func(t *testing.T, store *Store) {
				addOwnedGame(t, store, 100)
			},
			wantPlatforms: []string{"Xbox"},
		},
		{
			name: "latest dates of two playthroughs",
			setup: func(t *testing.T, store *Store) {
				ctx := t.Context()
				addOwnedGame(t, store, 100)
				first, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, date(1, 1))
				if err != nil {
					t.Fatalf("StartPlaythrough(first) failed: %v", err)
				}
				second, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, date(3, 1))
				if err != nil {
					t.Fatalf("StartPlaythrough(second) failed: %v", err)
				}
				// The first playthrough started earlier but finished later.
				if err := store.SetPlaythroughOutcome(ctx, 1, 100, second.ID, PlaythroughOutcomeCompleted, date(3, 15)); err != nil {
					t.Fatalf("SetPlaythroughOutcome(second) failed: %v", err)
				}
				if err := store.SetPlaythroughOutcome(ctx, 1, 100, first.ID, PlaythroughOutcomeCompleted, date(4, 1)); err != nil {
					t.Fatalf("SetPlaythroughOutcome(first) failed: %v", err)
				}
			},
			wantPlatforms: []string{"Xbox"},
			wantStarted:   new(date(3, 1)),
			wantFinished:  new(date(4, 1)),
		},
		{
			name: "only finish date",
			setup: func(t *testing.T, store *Store) {
				ctx := t.Context()
				addOwnedGame(t, store, 100)
				pt, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, date(1, 1))
				if err != nil {
					t.Fatalf("StartPlaythrough() failed: %v", err)
				}
				if err := store.SetPlaythroughOutcome(ctx, 1, 100, pt.ID, PlaythroughOutcomeCompleted, date(2, 1)); err != nil {
					t.Fatalf("SetPlaythroughOutcome() failed: %v", err)
				}
				if err := store.UpdatePlaythroughDetails(ctx, 1, 100, pt.ID, PlaythroughDetails{FinishedAt: new(date(2, 1))}); err != nil {
					t.Fatalf("UpdatePlaythroughDetails() failed: %v", err)
				}
			},
			wantPlatforms: []string{"Xbox"},
			wantFinished:  new(date(2, 1)),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			tt.setup(t, store)

			games, err := store.ListLibrary(t.Context(), 1)
			if err != nil {
				t.Fatalf("ListLibrary() failed: %v", err)
			}
			if len(games) != 1 {
				t.Fatalf("len(ListLibrary()) = %d, want 1", len(games))
			}
			got := games[0]
			if !slices.Equal(got.Platforms, tt.wantPlatforms) {
				t.Errorf("Platforms = %v, want %v", got.Platforms, tt.wantPlatforms)
			}
			if !equalTimePtr(got.LastStartedAt, tt.wantStarted) {
				t.Errorf("LastStartedAt = %v, want %v", derefOrNil(got.LastStartedAt), derefOrNil(tt.wantStarted))
			}
			if !equalTimePtr(got.LastFinishedAt, tt.wantFinished) {
				t.Errorf("LastFinishedAt = %v, want %v", derefOrNil(got.LastFinishedAt), derefOrNil(tt.wantFinished))
			}
		})
	}
}

// equalTimePtr reports whether a and b are both nil or point to the same instant.
func equalTimePtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func TestAddToLibraryClearsWishlist(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))

	if err := store.AddToWishlist(ctx, 1, game, time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	wishlisted, err := store.queries.ListWishlistedUserGames(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlistedUserGames() failed: %v", err)
	}
	if len(wishlisted) != 0 {
		t.Errorf("len(wishlisted) = %d, want 0", len(wishlisted))
	}

	assertPlatformIDs(t, getGame(t, store, 100).OwnedPlatforms, 6)
}

func TestAddToLibraryNotOwned(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))

	if err := store.AddToLibrary(ctx, 1, game, nil, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}
	// Adding it again without a platform is a no-op.
	if err := store.AddToLibrary(ctx, 1, game, nil, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() second failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	assertPlatformIDs(t, details.OwnedPlatforms)
	if s := details.UserGame.Status; s == nil || *s != string(GameStatusBacklog) {
		t.Errorf("Status = %v, want %q", derefOrNil(s), GameStatusBacklog)
	}

	games, err := store.ListLibrary(ctx, 1)
	if err != nil {
		t.Fatalf("ListLibrary() failed: %v", err)
	}
	if len(games) != 1 || games[0].Game.IgdbID != 100 || len(games[0].Platforms) != 0 {
		t.Errorf("ListLibrary() = %v, want one entry for 100 without platform", games)
	}
}

func TestAddToLibraryNotOwnedThenOwned(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))

	if err := store.AddToLibrary(ctx, 1, game, nil, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary(nil) failed: %v", err)
	}
	if err := store.UpdateGameDetails(ctx, 1, 100, GameDetails{Status: GameStatusCompleted}); err != nil {
		t.Fatalf("UpdateGameDetails() failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary(PC) failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 6)
	if s := details.UserGame.Status; s == nil || *s != string(GameStatusCompleted) {
		t.Errorf("Status = %v, want %q", derefOrNil(s), GameStatusCompleted)
	}
}

func TestAddToLibraryNotOwnedClearsWishlist(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))

	if err := store.AddToWishlist(ctx, 1, game, time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, game, nil, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	userGame := getUserGame(t, store, 100)
	if userGame.Wishlisted {
		t.Errorf("Wishlisted = true, want false")
	}
	if s := userGame.Status; s == nil || *s != string(GameStatusBacklog) {
		t.Errorf("Status = %v, want %q", derefOrNil(s), GameStatusBacklog)
	}
}

func TestAddToLibrarySameGameDifferentPlatforms(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))
	if err := store.AddToLibrary(ctx, 1, game, new(int64(11)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() first failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() second failed: %v", err)
	}

	// One library entry with two owned copies.
	assertPlatformIDs(t, getGame(t, store, 100).OwnedPlatforms, 6, 11)
}

func TestAddToLibraryDifferentGamesSamePlatform(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	pc := newCatalogPlatform(6, "PC")

	if err := store.AddToLibrary(ctx, 1, newCatalogGame(100, "Test Game", pc), &pc.IGDBID, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() first failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, newCatalogGame(101, "Test Game 2", pc), &pc.IGDBID, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() second failed: %v", err)
	}

	// Two library entries, each with its own copy on the same platform.
	assertPlatformIDs(t, getGame(t, store, 100).OwnedPlatforms, 6)
	assertPlatformIDs(t, getGame(t, store, 101).OwnedPlatforms, 6)
}

func TestAddToLibrarySameGameSamePlatform(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))

	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() first failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() second error = %v, want nil", err)
	}

	library, err := store.ListLibrary(ctx, 1)
	if err != nil {
		t.Fatalf("ListLibrary() failed: %v", err)
	}
	if len(library) != 1 {
		t.Fatalf("len(ListLibrary()) = %d, want 1", len(library))
	}
	if got, want := library[0].Platforms, []string{"PC"}; !slices.Equal(got, want) {
		t.Errorf("Platforms = %v, want %v", got, want)
	}
}

// TestAddToLibrarySavesGameForExistingCopy checks that an add of a copy that exists commits the new game data: the
// transaction stays usable after the unique violation.
func TestAddToLibrarySavesGameForExistingCopy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	for _, title := range []string{"Old", "New"} {
		game := newCatalogGame(100, title, newCatalogPlatform(6, "PC"))
		if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
			t.Fatalf("AddToLibrary(%q) failed: %v", title, err)
		}
	}

	if got := getGame(t, store, 100).Game.Title; got != "New" {
		t.Errorf("Title = %q, want %q", got, "New")
	}
}

func TestAddToLibraryPreservesStatus(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))

	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() first failed: %v", err)
	}

	if _, err := store.db.ExecContext(ctx, "UPDATE user_games SET status = ?", "completed"); err != nil {
		t.Fatalf("ExecContext() failed: %v", err)
	}

	if err := store.AddToLibrary(ctx, 1, game, new(int64(11)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() second failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.UserGame == nil {
		t.Fatal("UserGame = nil, want an entry")
	}
	assertPlatformIDs(t, details.OwnedPlatforms, 6, 11)
	if s := details.UserGame.Status; s == nil || *s != "completed" {
		t.Errorf("Status = %v, want %q", derefOrNil(s), "completed")
	}
}

// TestAddToLibraryPlatformNotForGame checks that an add on a platform of another game fails and saves nothing.
func TestAddToLibraryPlatformNotForGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"))

	err := store.AddToLibrary(ctx, 1, game, new(int64(48)), time.Now().UTC())
	if !errors.Is(err, ErrPlatformNotForGame) {
		t.Errorf("AddToLibrary() error = %v, want %v", err, ErrPlatformNotForGame)
	}

	if _, err := store.GetGame(ctx, 1, 100); !errors.Is(err, ErrGameNotInCatalog) {
		t.Errorf("GetGame() error = %v, want %v", err, ErrGameNotInCatalog)
	}
}

func TestAddToLibraryUpdatesGameInfo(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	first := newCatalogGame(100, "Old Title", newCatalogPlatform(6, "PC"))
	if err := store.AddToLibrary(ctx, 1, first, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() first failed: %v", err)
	}

	cover := "https://example.com/cover.jpg"
	updated := newCatalogGame(100, "New Title", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))
	updated.CoverURL = &cover
	if err := store.AddToLibrary(ctx, 1, updated, new(int64(11)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() second failed: %v", err)
	}
	assertPlatformIDs(t, getGame(t, store, 100).OwnedPlatforms, 6, 11)

	game, err := store.queries.GetGameByIGDBID(ctx, 100)
	if err != nil {
		t.Fatalf("GetGameByIGDBID() failed: %v", err)
	}
	if game.Title != "New Title" {
		t.Errorf("Title = %q, want %q", game.Title, "New Title")
	}
	if game.CoverUrl == nil || *game.CoverUrl != cover {
		t.Errorf("CoverUrl = %v, want %q", game.CoverUrl, cover)
	}
}
