package database

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/igdb"
)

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

// TestListLibraryEntry checks the platforms of a library entry, and the latest start date and the latest finish date of
// its playthroughs.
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
			name: "latest dates of several playthroughs",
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
				// A playthrough without a finish date does not clear the latest finish date.
				if _, err := store.StartPlaythrough(ctx, 1, 100, nil, nil, date(2, 1)); err != nil {
					t.Fatalf("StartPlaythrough(third) failed: %v", err)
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

// TestAddToLibrary checks the status, the owned platforms and the added date after an add, for each state that the game
// can have before the add. The game is in the library and not on the wishlist after each add. A game that was already in
// the library or on the wishlist keeps its first date.
func TestAddToLibrary(t *testing.T) {
	t.Parallel()
	first := *date(2026, 1, 1)
	second := *date(2026, 2, 1)
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(11, "Xbox"))
	nothing := func(*testing.T, *Store) {}
	wishlisted := func(t *testing.T, store *Store) {
		if err := store.AddToWishlist(t.Context(), 1, game, first); err != nil {
			t.Fatalf("AddToWishlist() failed: %v", err)
		}
	}
	ownedOn := func(platformIGDBID int64) func(t *testing.T, store *Store) {
		return func(t *testing.T, store *Store) {
			if err := store.AddToLibrary(t.Context(), 1, game, &platformIGDBID, first); err != nil {
				t.Fatalf("AddToLibrary(%d) before failed: %v", platformIGDBID, err)
			}
		}
	}
	completed := func(t *testing.T, store *Store) {
		if err := store.AddToLibrary(t.Context(), 1, game, nil, first); err != nil {
			t.Fatalf("AddToLibrary(nil) before failed: %v", err)
		}
		if err := store.UpdateGameDetails(t.Context(), 1, 100, GameDetails{Status: GameStatusCompleted}); err != nil {
			t.Fatalf("UpdateGameDetails() failed: %v", err)
		}
	}

	tests := []struct {
		name          string
		before        func(t *testing.T, store *Store)
		platform      *int64 // IGDB ID; nil for an add without a copy
		wantStatus    GameStatus
		wantPlatforms []int64
		wantAddedAt   time.Time
	}{
		{"new, not owned", nothing, nil, GameStatusBacklog, nil, second},
		{"new, owned", nothing, new(int64(6)), GameStatusBacklog, []int64{6}, second},
		{"wishlisted, not owned", wishlisted, nil, GameStatusBacklog, nil, first},
		{"wishlisted, owned", wishlisted, new(int64(6)), GameStatusBacklog, []int64{6}, first},
		{"completed without a copy", completed, new(int64(6)), GameStatusCompleted, []int64{6}, first},
		{"owned on another platform", ownedOn(11), new(int64(6)), GameStatusBacklog, []int64{6, 11}, first},
		{"owned on the same platform", ownedOn(6), new(int64(6)), GameStatusBacklog, []int64{6}, first},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			tt.before(t, store)

			if err := store.AddToLibrary(t.Context(), 1, game, tt.platform, second); err != nil {
				t.Fatalf("AddToLibrary() error = %v, want nil", err)
			}

			details := getGame(t, store, 100)
			if !details.InLibrary || details.Wishlisted {
				t.Errorf("InLibrary = %v, Wishlisted = %v, want true, false", details.InLibrary, details.Wishlisted)
			}
			if details.Status != tt.wantStatus {
				t.Errorf("Status = %q, want %q", details.Status, tt.wantStatus)
			}
			assertPlatformIDs(t, details.OwnedPlatforms, tt.wantPlatforms...)

			library, err := store.ListLibrary(t.Context(), 1)
			if err != nil {
				t.Fatalf("ListLibrary() failed: %v", err)
			}
			if len(library) != 1 {
				t.Fatalf("len(ListLibrary()) = %d, want 1", len(library))
			}
			if got := library[0].AddedAt; !got.Equal(tt.wantAddedAt) {
				t.Errorf("AddedAt = %v, want %v", got, tt.wantAddedAt)
			}
		})
	}
}

// TestAddToLibrarySavesGameForExistingCopy checks that an add of a copy that exists commits the new title and the new
// cover: the transaction stays usable after the unique violation.
func TestAddToLibrarySavesGameForExistingCopy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	for _, title := range []string{"Old", "New"} {
		game := newCatalogGame(100, title, newCatalogPlatform(6, "PC"))
		game.CoverURL = new("https://example.com/" + title + ".jpg")
		if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
			t.Fatalf("AddToLibrary(%q) failed: %v", title, err)
		}
	}

	game := getGame(t, store, 100).Game
	if game.Title != "New" {
		t.Errorf("Title = %q, want %q", game.Title, "New")
	}
	if got := derefOrNil(game.CoverUrl); got != "https://example.com/New.jpg" {
		t.Errorf("CoverUrl = %v, want %q", got, "https://example.com/New.jpg")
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

// TestUpdateGameDetails checks that an update stores all fields, and that an update without a rating and notes clears
// them.
func TestUpdateGameDetails(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	addOwnedGame(t, store, 100)

	steps := []struct {
		name       string
		details    GameDetails
		wantStatus GameStatus
		wantRating int64
		wantNotes  string
	}{
		{
			"set",
			GameDetails{Status: GameStatusCompleted, Rating: new(int64(7)), Notes: new("Buy the GOTY edition")},
			GameStatusCompleted, 7, "Buy the GOTY edition",
		},
		{"clear", GameDetails{Status: GameStatusPlaying}, GameStatusPlaying, 0, ""},
	}
	for _, step := range steps {
		if err := store.UpdateGameDetails(t.Context(), 1, 100, step.details); err != nil {
			t.Fatalf("%s: UpdateGameDetails() failed: %v", step.name, err)
		}

		got := getUserGame(t, store, 100)
		if got.Status != step.wantStatus {
			t.Errorf("%s: Status = %q, want %q", step.name, got.Status, step.wantStatus)
		}
		if got.Rating != step.wantRating {
			t.Errorf("%s: Rating = %d, want %d", step.name, got.Rating, step.wantRating)
		}
		if got.Notes != step.wantNotes {
			t.Errorf("%s: Notes = %q, want %q", step.name, got.Notes, step.wantNotes)
		}
	}
}

func TestUpdateGameDetailsErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		igdbID  int64
		status  GameStatus
		wantErr error
	}{
		{"invalid status", 100, GameStatus("bogus"), ErrInvalidGameStatus},
		{"wishlisted", 500, GameStatusPlaying, ErrUserGameNotFound},
		{"not in library", 999, GameStatusPlaying, ErrUserGameNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)
			addOwnedGame(t, store, 100)
			if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
				t.Fatalf("AddToWishlist() failed: %v", err)
			}

			err := store.UpdateGameDetails(ctx, 1, tt.igdbID, GameDetails{Status: tt.status})
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("UpdateGameDetails() error = %v, want %v", err, tt.wantErr)
			}
		})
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
		wantStatus GameStatus
	}{
		{"selected game", 1, 100, GameStatusCompleted},
		{"second selected game", 1, 101, GameStatusCompleted},
		{"game not selected", 1, 102, GameStatusBacklog},
		{"wishlisted game skipped", 1, 103, ""},
		{"other user's game", anna.ID, 100, GameStatusBacklog},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			details, err := store.GetGame(ctx, tt.userID, tt.igdbID)
			if err != nil {
				t.Fatalf("GetGame(%d, %d) failed: %v", tt.userID, tt.igdbID, err)
			}
			if !details.InLibrary && !details.Wishlisted {
				t.Fatalf("GetGame(%d, %d) is in neither place, want library or wishlist", tt.userID, tt.igdbID)
			}
			if details.Status != tt.wantStatus {
				t.Errorf("Status = %q, want %q", details.Status, tt.wantStatus)
			}
		})
	}

	if !getUserGame(t, store, 103).Wishlisted {
		t.Error("Wishlisted = false, want true")
	}
}

// TestEditLibraryGamesErrors checks that an invalid status, a list of another user and an unknown list change nothing:
// the game keeps its status, and the list stays empty.
func TestEditLibraryGamesErrors(t *testing.T) {
	t.Parallel()
	completed := GameStatusCompleted
	tests := []struct {
		name    string
		edit    LibraryEdit
		wantErr error
	}{
		{"invalid status", LibraryEdit{Status: new(GameStatus("bogus"))}, ErrInvalidGameStatus},
		{"list of another user", LibraryEdit{Status: &completed, GameListID: new(int64(1))}, ErrGameListNotFound},
		{"unknown list", LibraryEdit{Status: &completed, GameListID: new(int64(99))}, ErrGameListNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTwoUserStore(t)
			addOwnedGame(t, store, 100)
			if list := createGameList(t, store, 2, "Mine"); list.ID != 1 {
				t.Fatalf("createGameList() ID = %d, want %d", list.ID, 1)
			}

			err := store.EditLibraryGames(ctx, 1, []int64{100}, tt.edit, gameListT1)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("EditLibraryGames() error = %v, want %v", err, tt.wantErr)
			}

			if got := getUserGame(t, store, 100).Status; got != "backlog" {
				t.Errorf("Status = %v, want %v", got, "backlog")
			}
			if got := gameListIGDBIDs(t, store, 2, 1); len(got) != 0 {
				t.Errorf("games in list = %v, want none", got)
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

	if got := getUserGame(t, store, 100).Status; got != "backlog" {
		t.Errorf("Status = %v, want %v", got, "backlog")
	}
}

// TestRemoveFromLibrary checks that a removal of a base game also removes its DLC, and keeps the DLC of another game,
// the DLC of another user and the catalog. The game then starts without its old playthroughs and DLC data when the user
// adds it again.
func TestRemoveFromLibrary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTwoUserStore(t)
	setupRemoveFromLibrary(t, store)
	annaGame := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
	if err := store.AddToLibrary(ctx, 2, annaGame, nil, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() for anna failed: %v", err)
	}
	if err := store.AddDLCToLibrary(ctx, 2, 100, 201, time.Now().UTC()); err != nil {
		t.Fatalf("AddDLCToLibrary(201) for anna failed: %v", err)
	}

	if err := store.RemoveFromLibrary(ctx, 1, 100); err != nil {
		t.Fatalf("RemoveFromLibrary() failed: %v", err)
	}

	for _, igdbID := range []int64{100, 201, 202} {
		if details := getGame(t, store, igdbID); details.InLibrary || details.Wishlisted {
			t.Errorf("GetGame(%d) = %v, %v, want not in library or wishlist", igdbID, details.InLibrary, details.Wishlisted)
		}
	}

	assertDLCStatus(t, findDLC(t, getGame(t, store, 300), 401), GameStatusBacklog)
	annaDLC, err := store.GetGame(ctx, 2, 201)
	if err != nil {
		t.Fatalf("GetGame(201) for anna failed: %v", err)
	}
	if !annaDLC.InLibrary {
		t.Error("DLC 201 of anna InLibrary = false, want true")
	}

	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"))
	if err := store.AddToLibrary(ctx, 1, game, new(int64(6)), time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if !details.InLibrary {
		t.Fatal("InLibrary = false, want true")
	}
	if details.Status != GameStatusBacklog {
		t.Errorf("Status = %q, want %q", details.Status, GameStatusBacklog)
	}
	if len(details.Playthroughs) != 0 {
		t.Errorf("len(Playthroughs) = %d, want 0", len(details.Playthroughs))
	}
	if findDLC(t, details, 201).InLibrary {
		t.Errorf("DLC 201 InLibrary = true, want false")
	}
	assertCopyDLCs(t, details.CopyDLCs[6], map[int64]bool{201: false, 202: false})
}

// setupRemoveFromLibrary extends setupLibraryDLCs with playthroughs on 100 and 201 and adds game 300's DLC 401 to the
// library.
func setupRemoveFromLibrary(t *testing.T, store *Store) {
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

// TestRemoveFromLibraryDLC checks that a DLC that is removed from the library stays owned.
func TestRemoveFromLibraryDLC(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	setupRemoveFromLibrary(t, store)

	if err := store.RemoveFromLibrary(ctx, 1, 201); err != nil {
		t.Fatalf("RemoveFromLibrary() failed: %v", err)
	}

	if details := getGame(t, store, 201); details.InLibrary || details.Wishlisted {
		t.Errorf("GetGame(201) InLibrary = %v, Wishlisted = %v, want both false", details.InLibrary, details.Wishlisted)
	}
	assertCopyDLCs(t, getGame(t, store, 100).CopyDLCs[6], map[int64]bool{201: true, 202: false})
}

func TestRemoveFromLibraryKeepsStandaloneExpansion(t *testing.T) {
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

	if err := store.RemoveFromLibrary(ctx, 1, 100); err != nil {
		t.Fatalf("RemoveFromLibrary() failed: %v", err)
	}

	assertPlatformIDs(t, getGame(t, store, 501).OwnedPlatforms, 130)
}

func TestRemoveFromLibraryWishlistedGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wishlisted Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	if err := store.RemoveFromLibrary(ctx, 1, 500); err != nil {
		t.Errorf("RemoveFromLibrary() error = %v, want nil", err)
	}

	wishlisted, err := store.ListWishlist(ctx, 1)
	if err != nil {
		t.Fatalf("ListWishlist() failed: %v", err)
	}
	if len(wishlisted) != 1 {
		t.Errorf("len(ListWishlist()) = %d, want 1", len(wishlisted))
	}
}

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
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(80, "The Witcher"), now); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	other, err := store.CreateUser(ctx, "other", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser() failed: %v", err)
	}
	if err := store.AddToWishlist(ctx, other.ID, newCatalogGame(478, "The Witcher 2"), now); err != nil {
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
