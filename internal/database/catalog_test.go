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

	platforms := []dbgen.UpsertPlatformParams{newPlatformParams(6, "PC"), newPlatformParams(48, "PS4")}
	if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(100, "Test Game"), Platforms: platforms}); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	details := getGame(t, store, 100)
	if details.Game.Title != "Test Game" {
		t.Errorf("Title = %q, want %q", details.Game.Title, "Test Game")
	}
	if details.UserGame != nil {
		t.Errorf("UserGame = %v, want nil", *details.UserGame)
	}
	assertPlatformIDs(t, details.Platforms, 6, 48)
}

func TestSaveGameReplacesPlatforms(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	first := []dbgen.UpsertPlatformParams{newPlatformParams(6, "PC"), newPlatformParams(48, "PS4")}
	if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(100, "Test Game"), Platforms: first}); err != nil {
		t.Fatalf("SaveGame() first failed: %v", err)
	}
	second := []dbgen.UpsertPlatformParams{newPlatformParams(130, "Switch")}
	if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(100, "Test Game"), Platforms: second}); err != nil {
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
	game := CatalogGame{
		Game:      newGameParams(100, "Test Game"),
		Platforms: []dbgen.UpsertPlatformParams{newPlatformParams(6, "PC"), newPlatformParams(48, "PS4"), newPlatformParams(130, "Switch")},
		Releases: map[int64]PlatformRelease{
			6:   {ReleasedAt: &may19, DateFormat: &day},
			130: {ReleasedAt: &oct15, DateFormat: &day, EarlyAccess: true},
		},
	}
	if err := store.SaveGame(ctx, game); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	type release struct {
		igdbID      int64
		name        string
		releasedAt  string
		dateFormat  string
		earlyAccess bool
	}
	want := []release{
		{6, "PC", "2015-05-19T00:00:00Z", "YYYYMMDD", false},
		{130, "Switch", "2019-10-15T00:00:00Z", "YYYYMMDD", true},
		{48, "PS4", "", "", false},
	}
	got := []release{}
	for _, row := range getGame(t, store, 100).PlatformReleases {
		r := release{igdbID: row.IgdbID, name: row.Name, earlyAccess: row.EarlyAccess}
		if row.ReleasedAt != nil {
			r.releasedAt = row.ReleasedAt.UTC().Format(time.RFC3339)
		}
		if row.ReleaseDateFormat != nil {
			r.dateFormat = *row.ReleaseDateFormat
		}
		got = append(got, r)
	}
	if !slices.Equal(got, want) {
		t.Errorf("PlatformReleases = %v, want %v", got, want)
	}
}

func TestSaveGameKeepsDLCsFetchedAt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(100, "Test Game")}); err != nil {
		t.Fatalf("SaveGame() first failed: %v", err)
	}
	fetchedAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := store.SaveDLCs(ctx, 100, nil, fetchedAt); err != nil {
		t.Fatalf("SaveDLCs() failed: %v", err)
	}
	if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(100, "Test Game")}); err != nil {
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
				if err := store.SaveGame(t.Context(), CatalogGame{Game: newGameParams(id, "Test Game")}); err != nil {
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
	if err := store.AddToWishlist(ctx, CatalogGame{Game: newGameParams(101, "Wishlisted")}, 1, now); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	// 102 is in a list.
	list := createGameList(t, store, 1, "Favorites")
	if err := store.AddToGameList(ctx, 1, list.ID, CatalogGame{Game: newGameParams(102, "Listed")}, now); err != nil {
		t.Fatalf("AddToGameList(102) failed: %v", err)
	}
	// 103 was only viewed, with DLC 203.
	if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(103, "Viewed")}); err != nil {
		t.Fatalf("SaveGame(103) failed: %v", err)
	}
	if err := store.SaveDLCs(ctx, 103, []CatalogGame{newDLC(203, 103, "DLC of viewed game", released)}, now); err != nil {
		t.Fatalf("SaveDLCs(103) failed: %v", err)
	}
	// DLC 301 of base game 300 is in a list; 302 is the other DLC of 300.
	if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(300, "Base of listed DLC")}); err != nil {
		t.Fatalf("SaveGame(300) failed: %v", err)
	}
	dlc301 := newDLC(301, 300, "Listed DLC", released)
	dlc302 := newDLC(302, 300, "Other DLC", released)
	if err := store.SaveDLCs(ctx, 300, []CatalogGame{dlc301, dlc302}, now); err != nil {
		t.Fatalf("SaveDLCs(300) failed: %v", err)
	}
	if err := store.AddToGameList(ctx, 1, list.ID, CatalogGame{Game: dlc301.Game}, now); err != nil {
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
	rpg := newGenreParams(12, "Role-playing (RPG)")
	tests := []struct {
		name   string
		first  []dbgen.UpsertGenreParams
		second []dbgen.UpsertGenreParams
		want   []string
	}{
		{
			"sorted by name",
			[]dbgen.UpsertGenreParams{rpg, newGenreParams(31, "Adventure")},
			[]dbgen.UpsertGenreParams{rpg, newGenreParams(31, "Adventure")},
			[]string{"Adventure", "Role-playing (RPG)"},
		},
		{"replaced", []dbgen.UpsertGenreParams{rpg}, []dbgen.UpsertGenreParams{newGenreParams(32, "Indie")}, []string{"Indie"}},
		{"removed", []dbgen.UpsertGenreParams{rpg}, nil, []string{}},
		{
			"renamed by IGDB",
			[]dbgen.UpsertGenreParams{newGenreParams(12, "RPG")},
			[]dbgen.UpsertGenreParams{rpg},
			[]string{"Role-playing (RPG)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)

			if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(100, "Test Game"), Genres: tt.first}); err != nil {
				t.Fatalf("SaveGame() first call failed: %v", err)
			}
			if err := store.SaveGame(ctx, CatalogGame{Game: newGameParams(100, "Test Game"), Genres: tt.second}); err != nil {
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
			CatalogGame{Themes: []dbgen.UpsertThemeParams{newThemeParams(1, "Action")}},
			CatalogGame{Themes: []dbgen.UpsertThemeParams{newThemeParams(17, "Fantasy"), newThemeParams(38, "Open world")}},
			func(game GameOverview) []string {
				return itemNames(game.Themes, func(t dbgen.Theme) string { return t.Name })
			},
			[]string{"Fantasy", "Open world"},
		},
		{
			"game modes",
			CatalogGame{GameModes: []dbgen.UpsertGameModeParams{newGameModeParams(1, "Single player")}},
			CatalogGame{GameModes: []dbgen.UpsertGameModeParams{newGameModeParams(2, "Multiplayer")}},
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
			CatalogGame{Series: []dbgen.UpsertSeriesParams{newSeriesParams(62, "The Witcher")}},
			CatalogGame{Series: []dbgen.UpsertSeriesParams{newSeriesParams(137, "Gwent")}},
			func(game GameOverview) []string {
				return itemNames(game.Series, func(s dbgen.Series) string { return s.Name })
			},
			[]string{"Gwent"},
		},
		{
			"franchises",
			CatalogGame{Franchises: []dbgen.UpsertFranchiseParams{newFranchiseParams(452, "The Witcher")}},
			CatalogGame{Franchises: []dbgen.UpsertFranchiseParams{newFranchiseParams(1, "Star Wars")}},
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

			tt.first.Game = newGameParams(100, "Test Game")
			if err := store.SaveGame(ctx, tt.first); err != nil {
				t.Fatalf("SaveGame() first call failed: %v", err)
			}
			tt.second.Game = newGameParams(100, "Test Game")
			if err := store.SaveGame(ctx, tt.second); err != nil {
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

	game := CatalogGame{
		Game: newGameParams(100, "Test Game"),
		Companies: []CatalogCompany{
			newCatalogCompany(908, "CD Projekt RED", true, false),
			newCatalogCompany(4291, "CD Projekt", true, true),
			newCatalogCompany(50, "WB Games", false, true),
		},
	}
	if err := store.SaveGame(ctx, game); err != nil {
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
		company := newCatalogCompany(908, "CD Projekt RED", true, false)
		company.Company.FetchedAt = fetchedAt
		game := CatalogGame{Game: newGameParams(100, "Test Game"), Companies: []CatalogCompany{company}}
		if err := store.SaveGame(ctx, game); err != nil {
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

	game := CatalogGame{
		Game:      newGameParams(100, "Test Game"),
		Companies: []CatalogCompany{newCatalogCompany(946, "Saber Interactive", false, false)},
	}
	if err := store.SaveGame(ctx, game); err == nil {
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
		Game:       newGameParams(100, "Viewed"),
		Genres:     []dbgen.UpsertGenreParams{newGenreParams(12, "RPG")},
		Themes:     []dbgen.UpsertThemeParams{newThemeParams(17, "Fantasy")},
		GameModes:  []dbgen.UpsertGameModeParams{newGameModeParams(1, "Single player")},
		Companies:  []CatalogCompany{newCatalogCompany(908, "CD Projekt RED", true, false)},
		Series:     []dbgen.UpsertSeriesParams{newSeriesParams(62, "The Witcher")},
		Franchises: []dbgen.UpsertFranchiseParams{newFranchiseParams(452, "The Witcher")},
	}
	if err := store.SaveGame(ctx, game); err != nil {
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

func TestAddSavesCatalogData(t *testing.T) {
	t.Parallel()
	game := CatalogGame{
		Game:      newGameParams(100, "Test Game"),
		Platforms: []dbgen.UpsertPlatformParams{newPlatformParams(6, "PC"), newPlatformParams(48, "PS4")},
		Genres:    []dbgen.UpsertGenreParams{newGenreParams(12, "Role-playing (RPG)")},
		Themes:    []dbgen.UpsertThemeParams{newThemeParams(17, "Fantasy")},
	}
	tests := []struct {
		name string
		add  func(t *testing.T, store *Store, now time.Time) error
	}{
		{"library", func(t *testing.T, store *Store, now time.Time) error {
			return store.AddToLibrary(t.Context(), game, nil, 1, now)
		}},
		{"wishlist", func(t *testing.T, store *Store, now time.Time) error {
			return store.AddToWishlist(t.Context(), game, 1, now)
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

			if err := tt.add(t, store, time.Now().UTC()); err != nil {
				t.Fatalf("add to %s failed: %v", tt.name, err)
			}

			details := getGame(t, store, 100)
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
