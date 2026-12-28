package database

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

func TestSaveGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
	game.Summary = new("A test summary.")
	if err := store.SaveGame(ctx, game, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.Game.Title != "Test Game" {
		t.Errorf("Title = %q, want %q", details.Game.Title, "Test Game")
	}
	if got := derefOrNil(details.Game.Summary); got != "A test summary." {
		t.Errorf("Summary = %v, want %q", got, "A test summary.")
	}
	if details.InLibrary || details.Wishlisted {
		t.Errorf("InLibrary = %v, Wishlisted = %v, want both false", details.InLibrary, details.Wishlisted)
	}
	assertPlatformIDs(t, details.Platforms, 6, 48)
}

// TestSaveGameFetchedAt checks that a save stores the fetch time in the game and in its catalog items.
func TestSaveGameFetchedAt(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	fetchedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)

	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"))
	game.Genres = []CatalogItem{{IGDBID: 12, Name: "RPG"}}
	if err := store.SaveGame(t.Context(), game, fetchedAt); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if !details.Game.FetchedAt.Equal(fetchedAt) {
		t.Errorf("Game.FetchedAt = %v, want %v", details.Game.FetchedAt, fetchedAt)
	}
	if len(details.Genres) != 1 || len(details.Platforms) != 1 {
		t.Fatalf("len(Genres), len(Platforms) = %d, %d, want 1, 1", len(details.Genres), len(details.Platforms))
	}
	if !details.Genres[0].FetchedAt.Equal(fetchedAt) {
		t.Errorf("Genres[0].FetchedAt = %v, want %v", details.Genres[0].FetchedAt, fetchedAt)
	}
	if !details.Platforms[0].FetchedAt.Equal(fetchedAt) {
		t.Errorf("Platforms[0].FetchedAt = %v, want %v", details.Platforms[0].FetchedAt, fetchedAt)
	}
}

func TestSaveGameReplacesPlatforms(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	first := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
	if err := store.SaveGame(ctx, first, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() first failed: %v", err)
	}
	second := newCatalogGame(100, "Test Game", newCatalogPlatform(130, "Switch"))
	if err := store.SaveGame(ctx, second, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() second failed: %v", err)
	}

	details := getGame(t, store, 100)
	assertPlatformIDs(t, details.Platforms, 130)
}

func TestSaveGamePlatformReleases(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	may19 := time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)
	oct15 := time.Date(2019, 10, 15, 0, 0, 0, 0, time.UTC)
	day := "YYYYMMDD"
	pc := newCatalogPlatform(6, "PC")
	pc.Release = PlatformRelease{ReleasedAt: &may19, DateFormat: &day}
	ps4 := newCatalogPlatform(48, "PS4")
	nintendoSwitch := newCatalogPlatform(130, "Switch")
	nintendoSwitch.Release = PlatformRelease{ReleasedAt: &oct15, DateFormat: &day, EarlyAccess: true}
	if err := store.SaveGame(ctx, newCatalogGame(100, "Test Game", pc, ps4, nintendoSwitch), time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	type release struct {
		platform    string
		releasedAt  string
		dateFormat  string
		earlyAccess bool
	}
	want := []release{
		{"PC", "2015-05-19T00:00:00Z", "YYYYMMDD", false},
		{"Switch", "2019-10-15T00:00:00Z", "YYYYMMDD", true},
		{"PS4", "", "", false},
	}
	got := []release{}
	for _, gameRelease := range getGame(t, store, 100).Releases {
		r := release{platform: gameRelease.PlatformName, earlyAccess: gameRelease.EarlyAccess}
		if gameRelease.ReleasedAt != nil {
			r.releasedAt = gameRelease.ReleasedAt.UTC().Format(time.RFC3339)
		}
		if gameRelease.DateFormat != nil {
			r.dateFormat = *gameRelease.DateFormat
		}
		got = append(got, r)
	}
	if !slices.Equal(got, want) {
		t.Errorf("Releases = %v, want %v", got, want)
	}
}

func TestSaveGameKeepsDLCsFetchedAt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	if err := store.SaveGame(ctx, newCatalogGame(100, "Test Game"), time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() first failed: %v", err)
	}
	fetchedAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := store.SaveDLCs(ctx, 100, nil, fetchedAt); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}
	if err := store.SaveGame(ctx, newCatalogGame(100, "Test Game"), time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() second failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.Game.DlcsFetchedAt == nil {
		t.Fatal("DlcsFetchedAt = nil, want still set")
	}
	if !details.Game.DlcsFetchedAt.Equal(fetchedAt) {
		t.Errorf("DlcsFetchedAt = %v, want %v", *details.Game.DlcsFetchedAt, fetchedAt)
	}
}

func TestListCatalogIGDBIDs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, store *Store)
		want  []int64
	}{
		{"empty", func(*testing.T, *Store) {}, nil},
		{"sorted", func(t *testing.T, store *Store) {
			for _, id := range []int64{300, 100} {
				if err := store.SaveGame(t.Context(), newCatalogGame(id, "Test Game"), time.Now().UTC()); err != nil {
					t.Fatalf("SaveGame() failed: %v", err)
				}
			}
			addOwnedGame(t, store, 200)
		}, []int64{100, 200, 300}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			tt.setup(t, store)

			got, err := store.ListCatalogIGDBIDs(t.Context())
			if err != nil {
				t.Fatalf("ListCatalogIGDBIDs() failed: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ListCatalogIGDBIDs() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDeleteUnusedGames(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)
	now := time.Now().UTC()
	released := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	// 100 is in the library, with DLC 201.
	addOwnedGame(t, store, 100)
	if err := store.SaveDLCs(ctx, 100, []CatalogGame{newDLC(201, 100, "DLC of library game", released)}, now); err != nil {
		t.Fatalf("SaveDLCs(100) failed: %v", err)
	}
	// 101 is on the wishlist.
	if err := store.AddToWishlist(ctx, 1, newCatalogGame(101, "Wishlisted"), now); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	// 102 is in a list.
	list := createGameList(t, store, 1, "Favorites")
	if err := store.AddToGameList(ctx, 1, list.ID, newCatalogGame(102, "Listed"), now); err != nil {
		t.Fatalf("AddToGameList(102) failed: %v", err)
	}
	// 103 was only viewed, with DLC 203.
	if err := store.SaveGame(ctx, newCatalogGame(103, "Viewed"), now); err != nil {
		t.Fatalf("SaveGame(103) failed: %v", err)
	}
	if err := store.SaveDLCs(ctx, 103, []CatalogGame{newDLC(203, 103, "DLC of viewed game", released)}, now); err != nil {
		t.Fatalf("SaveDLCs(103) failed: %v", err)
	}
	// DLC 301 of base game 300 is in a list; 302 is the other DLC of 300.
	if err := store.SaveGame(ctx, newCatalogGame(300, "Base of listed DLC"), now); err != nil {
		t.Fatalf("SaveGame(300) failed: %v", err)
	}
	dlc301 := newDLC(301, 300, "Listed DLC", released)
	dlc302 := newDLC(302, 300, "Other DLC", released)
	if err := store.SaveDLCs(ctx, 300, []CatalogGame{dlc301, dlc302}, now); err != nil {
		t.Fatalf("SaveDLCs(300) failed: %v", err)
	}
	if err := store.AddToGameList(ctx, 1, list.ID, dlc301, now); err != nil {
		t.Fatalf("AddToGameList(301) failed: %v", err)
	}

	deleted, err := store.DeleteUnusedGames(ctx)
	if err != nil {
		t.Fatalf("DeleteUnusedGames() failed: %v", err)
	}
	if deleted != 2 {
		t.Errorf("DeleteUnusedGames() = %d, want 2", deleted)
	}

	got, err := store.ListCatalogIGDBIDs(ctx)
	if err != nil {
		t.Fatalf("ListCatalogIGDBIDs() failed: %v", err)
	}
	want := []int64{100, 101, 102, 201, 300, 301, 302}
	if !slices.Equal(got, want) {
		t.Errorf("ListCatalogIGDBIDs() = %v, want %v", got, want)
	}

	deleted, err = store.DeleteUnusedGames(ctx)
	if err != nil {
		t.Fatalf("DeleteUnusedGames() second call failed: %v", err)
	}
	if deleted != 0 {
		t.Errorf("DeleteUnusedGames() second call = %d, want 0", deleted)
	}
}

func TestDeleteUnusedGamesEmpty(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	deleted, err := store.DeleteUnusedGames(t.Context())
	if err != nil {
		t.Fatalf("DeleteUnusedGames() failed: %v", err)
	}
	if deleted != 0 {
		t.Errorf("DeleteUnusedGames() = %d, want 0", deleted)
	}
}

func TestSaveGameGenres(t *testing.T) {
	t.Parallel()
	rpg := CatalogItem{IGDBID: 12, Name: "Role-playing (RPG)"}
	tests := []struct {
		name   string
		first  []CatalogItem
		second []CatalogItem
		want   []string
	}{
		{
			"sorted by name",
			[]CatalogItem{rpg, {IGDBID: 31, Name: "Adventure"}},
			[]CatalogItem{rpg, {IGDBID: 31, Name: "Adventure"}},
			[]string{"Adventure", "Role-playing (RPG)"},
		},
		{"replaced", []CatalogItem{rpg}, []CatalogItem{{IGDBID: 32, Name: "Indie"}}, []string{"Indie"}},
		{"removed", []CatalogItem{rpg}, nil, []string{}},
		{
			"renamed by IGDB",
			[]CatalogItem{{IGDBID: 12, Name: "RPG"}},
			[]CatalogItem{rpg},
			[]string{"Role-playing (RPG)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)

			game := newCatalogGame(100, "Test Game")
			game.Genres = tt.first
			if err := store.SaveGame(ctx, game, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() first call failed: %v", err)
			}
			game.Genres = tt.second
			if err := store.SaveGame(ctx, game, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() second call failed: %v", err)
			}

			got := []string{}
			for _, genre := range getGame(t, store, 100).Genres {
				got = append(got, genre.Name)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Genres = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSaveGameCatalogData(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		first  CatalogGame
		second CatalogGame
		names  func(GameOverview) []string
		want   []string
	}{
		{
			"themes",
			CatalogGame{Themes: []CatalogItem{{IGDBID: 1, Name: "Action"}}},
			CatalogGame{Themes: []CatalogItem{{IGDBID: 17, Name: "Fantasy"}, {IGDBID: 38, Name: "Open world"}}},
			func(game GameOverview) []string {
				return itemNames(game.Themes, func(t dbgen.Theme) string { return t.Name })
			},
			[]string{"Fantasy", "Open world"},
		},
		{
			"game modes",
			CatalogGame{GameModes: []CatalogItem{{IGDBID: 1, Name: "Single player"}}},
			CatalogGame{GameModes: []CatalogItem{{IGDBID: 2, Name: "Multiplayer"}}},
			func(game GameOverview) []string {
				return itemNames(game.GameModes, func(m dbgen.GameMode) string { return m.Name })
			},
			[]string{"Multiplayer"},
		},
		{
			"developers",
			CatalogGame{Companies: []CatalogCompany{newCatalogCompany(908, "CD Projekt RED", true, false)}},
			CatalogGame{Companies: []CatalogCompany{newCatalogCompany(4291, "CD Projekt", true, true)}},
			func(game GameOverview) []string { return companyNames(game.Developers) },
			[]string{"CD Projekt"},
		},
		{
			"publishers",
			CatalogGame{Companies: []CatalogCompany{newCatalogCompany(908, "CD Projekt RED", true, false)}},
			CatalogGame{Companies: []CatalogCompany{newCatalogCompany(4291, "CD Projekt", true, true)}},
			func(game GameOverview) []string { return companyNames(game.Publishers) },
			[]string{"CD Projekt"},
		},
		{
			"series",
			CatalogGame{Series: []CatalogItem{{IGDBID: 62, Name: "The Witcher"}}},
			CatalogGame{Series: []CatalogItem{{IGDBID: 137, Name: "Gwent"}}},
			func(game GameOverview) []string {
				return itemNames(game.Series, func(s dbgen.Series) string { return s.Name })
			},
			[]string{"Gwent"},
		},
		{
			"franchises",
			CatalogGame{Franchises: []CatalogItem{{IGDBID: 452, Name: "The Witcher"}}},
			CatalogGame{Franchises: []CatalogItem{{IGDBID: 1, Name: "Star Wars"}}},
			func(game GameOverview) []string {
				return itemNames(game.Franchises, func(f dbgen.Franchise) string { return f.Name })
			},
			[]string{"Star Wars"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)

			tt.first.IGDBID, tt.first.Title = 100, "Test Game"
			if err := store.SaveGame(ctx, tt.first, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() first call failed: %v", err)
			}
			tt.second.IGDBID, tt.second.Title = 100, "Test Game"
			if err := store.SaveGame(ctx, tt.second, time.Now().UTC()); err != nil {
				t.Fatalf("SaveGame() second call failed: %v", err)
			}

			got := tt.names(getGame(t, store, 100))
			if !slices.Equal(got, tt.want) {
				t.Errorf("names = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetGameCompanyRoles(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	game := newCatalogGame(100, "Test Game")
	game.Companies = []CatalogCompany{
		newCatalogCompany(908, "CD Projekt RED", true, false),
		newCatalogCompany(4291, "CD Projekt", true, true),
		newCatalogCompany(50, "WB Games", false, true),
	}
	if err := store.SaveGame(ctx, game, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 100)
	wantDevelopers := []string{"CD Projekt", "CD Projekt RED"}
	if got := companyNames(details.Developers); !slices.Equal(got, wantDevelopers) {
		t.Errorf("Developers = %v, want %v", got, wantDevelopers)
	}
	wantPublishers := []string{"CD Projekt", "WB Games"}
	if got := companyNames(details.Publishers); !slices.Equal(got, wantPublishers) {
		t.Errorf("Publishers = %v, want %v", got, wantPublishers)
	}
}

// TestSaveGameCompanyFetchedAt checks that a save stores the fetch time of a company, and that a later save replaces
// it.
func TestSaveGameCompanyFetchedAt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	fetchTimes := []time.Time{
		time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC),
	}
	for _, fetchedAt := range fetchTimes {
		game := newCatalogGame(100, "Test Game")
		game.Companies = []CatalogCompany{newCatalogCompany(908, "CD Projekt RED", true, false)}
		if err := store.SaveGame(ctx, game, fetchedAt); err != nil {
			t.Fatalf("SaveGame() failed: %v", err)
		}

		developers := getGame(t, store, 100).Developers
		if len(developers) != 1 {
			t.Fatalf("len(Developers) = %d, want %d", len(developers), 1)
		}
		if got := developers[0].FetchedAt; !got.Equal(fetchedAt) {
			t.Errorf("Developers[0].FetchedAt = %v, want %v", got, fetchedAt)
		}
	}
}

func TestSaveGameCompanyWithoutRole(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	game := newCatalogGame(100, "Test Game")
	game.Companies = []CatalogCompany{newCatalogCompany(946, "Saber Interactive", false, false)}
	if err := store.SaveGame(ctx, game, time.Now().UTC()); err == nil {
		t.Errorf("SaveGame() error = nil, want an error")
	}

	if _, err := store.GetGame(ctx, 1, 100); !errors.Is(err, ErrGameNotInCatalog) {
		t.Errorf("GetGame() error = %v, want %v", err, ErrGameNotInCatalog)
	}
}

func TestDeleteUnusedGamesWithCatalogData(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	game := CatalogGame{
		IGDBID:     100,
		Title:      "Viewed",
		Genres:     []CatalogItem{{IGDBID: 12, Name: "RPG"}},
		Themes:     []CatalogItem{{IGDBID: 17, Name: "Fantasy"}},
		GameModes:  []CatalogItem{{IGDBID: 1, Name: "Single player"}},
		Companies:  []CatalogCompany{newCatalogCompany(908, "CD Projekt RED", true, false)},
		Series:     []CatalogItem{{IGDBID: 62, Name: "The Witcher"}},
		Franchises: []CatalogItem{{IGDBID: 452, Name: "The Witcher"}},
	}
	if err := store.SaveGame(ctx, game, time.Now().UTC()); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	deleted, err := store.DeleteUnusedGames(ctx)
	if err != nil {
		t.Fatalf("DeleteUnusedGames() failed: %v", err)
	}
	if deleted != 1 {
		t.Errorf("DeleteUnusedGames() = %d, want 1", deleted)
	}
}

// TestAddSavesCatalogData checks that an add to the library, to the wishlist and to a list each save the platforms, the
// genres, the themes and the fetch time of the game.
func TestAddSavesCatalogData(t *testing.T) {
	t.Parallel()
	game := newCatalogGame(100, "Test Game", newCatalogPlatform(6, "PC"), newCatalogPlatform(48, "PS4"))
	game.Genres = []CatalogItem{{IGDBID: 12, Name: "Role-playing (RPG)"}}
	game.Themes = []CatalogItem{{IGDBID: 17, Name: "Fantasy"}}
	tests := []struct {
		name string
		add  func(t *testing.T, store *Store, now time.Time) error
	}{
		{"library", func(t *testing.T, store *Store, now time.Time) error {
			return store.AddToLibrary(t.Context(), 1, game, nil, now)
		}},
		{"wishlist", func(t *testing.T, store *Store, now time.Time) error {
			return store.AddToWishlist(t.Context(), 1, game, now)
		}},
		{"list", func(t *testing.T, store *Store, now time.Time) error {
			list, err := store.CreateGameList(t.Context(), 1, GameListDetails{Name: "RPGs"})
			if err != nil {
				t.Fatalf("CreateGameList() failed: %v", err)
			}
			return store.AddToGameList(t.Context(), 1, list.ID, game, now)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)

			now := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
			if err := tt.add(t, store, now); err != nil {
				t.Fatalf("add to %s failed: %v", tt.name, err)
			}

			details := getGame(t, store, 100)
			if !details.Game.FetchedAt.Equal(now) {
				t.Errorf("Game.FetchedAt = %v, want %v", details.Game.FetchedAt, now)
			}
			assertPlatformIDs(t, details.Platforms, 6, 48)
			if len(details.Genres) != 1 || details.Genres[0].IgdbID != 12 {
				t.Errorf("Genres = %v, want one genre with IGDB ID 12", details.Genres)
			}
			if len(details.Themes) != 1 || details.Themes[0].IgdbID != 17 {
				t.Errorf("Themes = %v, want one theme with IGDB ID 17", details.Themes)
			}
		})
	}
}
