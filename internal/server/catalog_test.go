package server

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

func TestRefreshCatalogGames(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addStaleTestGame(t, server)
	fake.games = []igdb.Game{loadIGDBGame(t, "game_by_id.json")}

	if err := server.refreshCatalog(t.Context()); err != nil {
		t.Fatalf("refreshCatalog()failed: %v", err)
	}

	if len(fake.gamesIDs) != 1 || fake.gamesIDs[0] != 1942 {
		t.Errorf("refreshCatalog()GamesByIDs IDs = %v, want %v", fake.gamesIDs, []int64{1942})
	}
	details := getTestGame(t, server)
	if details.Game.Title != "The Witcher 3: Wild Hunt" {
		t.Errorf("refreshCatalog()title = %v, want %v", details.Game.Title, "The Witcher 3: Wild Hunt")
	}
	if !details.Game.FetchedAt.Equal(refreshTime) {
		t.Errorf("refreshCatalog()FetchedAt = %v, want %v", details.Game.FetchedAt, refreshTime)
	}
	if len(details.Platforms) != 7 {
		t.Errorf("refreshCatalog()platforms = %d, want %d", len(details.Platforms), 7)
	}
	if len(details.Genres) != 2 {
		t.Errorf("refreshCatalog()genres = %d, want %d", len(details.Genres), 2)
	}
	if len(details.Developers) != 1 {
		t.Errorf("refreshCatalog()developers = %d, want %d", len(details.Developers), 1)
	}
	if len(details.Publishers) != 4 {
		t.Errorf("refreshCatalog()publishers = %d, want %d", len(details.Publishers), 4)
	}
}

func TestRefreshCatalogDeletesUnusedGames(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := newTestServer(t)
	fake := addStaleTestGame(t, server)
	viewed := database.CatalogGame{IGDBID: 1000, Title: "Viewed", GameType: igdb.GameTypeMain}
	if err := server.store.SaveGame(ctx, viewed, refreshTime); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}
	fake.games = []igdb.Game{loadIGDBGame(t, "game_by_id.json")}

	if err := server.refreshCatalog(ctx); err != nil {
		t.Fatalf("refreshCatalog()failed: %v", err)
	}

	if len(fake.gamesIDs) != 1 || fake.gamesIDs[0] != 1942 {
		t.Errorf("refreshCatalog()GamesByIDs IDs = %v, want %v", fake.gamesIDs, []int64{1942})
	}
	if _, err := server.store.GetGame(ctx, testUserID, 1000); !errors.Is(err, database.ErrGameNotInCatalog) {
		t.Errorf("GetGame(1000) error = %v, want %v", err, database.ErrGameNotInCatalog)
	}
}

func TestRefreshCatalogDLCs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		dlcs     []igdb.Game
		wantDLCs int
	}{
		{"with DLC", loadIGDBGames(t, "dlcs.json"), 8},
		{"without DLC", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			fake := addStaleTestGame(t, server)
			fake.games = []igdb.Game{loadIGDBGame(t, "game_by_id.json")}
			fake.dlcs = tt.dlcs

			if err := server.refreshCatalog(t.Context()); err != nil {
				t.Fatalf("refreshCatalog()failed: %v", err)
			}

			if len(fake.dlcsParentIDs) != 1 || fake.dlcsParentIDs[0] != 1942 {
				t.Errorf("refreshCatalog()DLCs parent IDs = %v, want %v", fake.dlcsParentIDs, []int64{1942})
			}
			details := getTestGame(t, server)
			if len(details.DLCs) != tt.wantDLCs {
				t.Errorf("refreshCatalog()DLCs = %d, want %d", len(details.DLCs), tt.wantDLCs)
			}
			if details.Game.DlcsFetchedAt == nil {
				t.Fatalf("refreshCatalog()DlcsFetchedAt = nil, want %v", refreshTime)
			}
			if !details.Game.DlcsFetchedAt.Equal(refreshTime) {
				t.Errorf("refreshCatalog()DlcsFetchedAt = %v, want %v", *details.Game.DlcsFetchedAt, refreshTime)
			}
		})
	}
}

// TestRefreshCatalogSkipsDLCLists checks that the refresh requests the DLC of a base game, but not of a DLC.
func TestRefreshCatalogSkipsDLCLists(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addStaleTestGame(t, server)
	fake.games = []igdb.Game{loadIGDBGame(t, "game_by_id.json"), loadIGDBGame(t, "game_by_id_dlc.json")}

	if err := server.refreshCatalog(t.Context()); err != nil {
		t.Fatalf("refreshCatalog()failed: %v", err)
	}

	if len(fake.dlcsParentIDs) != 1 || fake.dlcsParentIDs[0] != 1942 {
		t.Errorf("refreshCatalog()DLCs parent IDs = %v, want %v", fake.dlcsParentIDs, []int64{1942})
	}
}

// TestRefreshCatalogMissingGame checks that a game that IGDB does not return keeps its stored data.
func TestRefreshCatalogMissingGame(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addStaleTestGame(t, server)
	fake.games = nil

	if err := server.refreshCatalog(t.Context()); err != nil {
		t.Fatalf("refreshCatalog()failed: %v", err)
	}

	if title := getTestGame(t, server).Game.Title; title != "Old title" {
		t.Errorf("refreshCatalog()title = %v, want %v", title, "Old title")
	}
	if len(fake.dlcsParentIDs) != 0 {
		t.Errorf("refreshCatalog()DLCs parent IDs = %v, want none", fake.dlcsParentIDs)
	}
}

func TestRefreshCatalogErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		withGame  bool
		gamesErr  error
		dlcsErr   error
		wantTitle string
	}{
		{"games fail", false, errors.New("down"), nil, "Old title"},
		{"DLC fail", true, nil, errors.New("down"), "The Witcher 3: Wild Hunt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			fake := addStaleTestGame(t, server)
			if tt.withGame {
				fake.games = []igdb.Game{loadIGDBGame(t, "game_by_id.json")}
			}
			fake.gamesErr = tt.gamesErr
			fake.dlcsErr = tt.dlcsErr

			if err := server.refreshCatalog(t.Context()); err == nil {
				t.Error("refreshCatalog()error = nil, want an error")
			}

			if title := getTestGame(t, server).Game.Title; title != tt.wantTitle {
				t.Errorf("refreshCatalog()title = %v, want %v", title, tt.wantTitle)
			}
		})
	}
}

func TestRefreshCatalogEmpty(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := &fakeIGDB{}
	server.igdbClient = fake

	if err := server.refreshCatalog(t.Context()); err != nil {
		t.Fatalf("refreshCatalog()failed: %v", err)
	}

	if len(fake.gamesIDs) != 0 {
		t.Errorf("refreshCatalog()GamesByIDs IDs = %v, want none", fake.gamesIDs)
	}
}

func TestRefreshCatalogItems(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = newCatalogItemsIGDB()
	server.now = func() time.Time { return refreshTime }

	if err := server.refreshCatalogItems(t.Context()); err != nil {
		t.Fatalf("refreshCatalogItems()failed: %v", err)
	}

	genres := listGenres(t, server)
	var names []string
	for _, genre := range genres {
		names = append(names, genre.Name)
		if !genre.FetchedAt.Equal(refreshTime) {
			t.Errorf("refreshCatalogItems()FetchedAt of %q = %v, want %v", genre.Name, genre.FetchedAt, refreshTime)
		}
	}
	wantNames := []string{"Adventure", "Role-playing (RPG)"}
	if !slices.Equal(names, wantNames) {
		t.Errorf("refreshCatalogItems()genres = %v, want %v", names, wantNames)
	}
}

// newCatalogItemsIGDB returns a fake IGDB client with two genres, one theme, one game mode and one platform.
func newCatalogItemsIGDB() *fakeIGDB {
	return &fakeIGDB{itemLists: igdb.ItemLists{
		Genres:    []igdb.NamedItem{{ID: 12, Name: "Role-playing (RPG)"}, {ID: 31, Name: "Adventure"}},
		Themes:    []igdb.NamedItem{{ID: 1, Name: "Action"}},
		GameModes: []igdb.NamedItem{{ID: 1, Name: "Single player"}},
		Platforms: []igdb.NamedItem{{ID: 6, Name: "PC (Microsoft Windows)"}},
	}}
}

// listGenres returns the genres in the catalog of server. It fails the test if ListGenres returns an error.
func listGenres(t *testing.T, server *Server) []dbgen.Genre {
	t.Helper()
	genres, err := server.store.ListGenres(t.Context())
	if err != nil {
		t.Fatalf("ListGenres() failed: %v", err)
	}
	return genres
}

// TestRefreshCatalogItemsKinds checks that each IGDB list goes to the table of its kind. The store has no method that
// lists the themes, game modes or platforms, so the test reads the new names from a game that has one item of each.
func TestRefreshCatalogItemsKinds(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := newTestServer(t)
	server.igdbClient = newCatalogItemsIGDB()

	game := igdb.Game{
		ID:        1942,
		Name:      "The Witcher 3: Wild Hunt",
		Genres:    []igdb.NamedItem{{ID: 12, Name: "Old genre"}},
		Themes:    []igdb.NamedItem{{ID: 1, Name: "Old theme"}},
		GameModes: []igdb.NamedItem{{ID: 1, Name: "Old game mode"}},
		Platforms: []igdb.NamedItem{{ID: 6, Name: "Old platform"}},
	}
	if err := server.store.SaveGame(ctx, catalogGameFromIGDB(game), refreshTime); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	if err := server.refreshCatalogItems(ctx); err != nil {
		t.Fatalf("refreshCatalogItems()failed: %v", err)
	}

	details, err := server.store.GetGame(ctx, testUserID, 1942)
	if err != nil {
		t.Fatalf("GetGame() failed: %v", err)
	}
	if len(details.Genres) != 1 || len(details.Themes) != 1 || len(details.GameModes) != 1 || len(details.Platforms) != 1 {
		t.Fatalf("GetGame() = %+v, want one genre, theme, game mode and platform", details)
	}
	tests := []struct {
		kind string
		got  string
		want string
	}{
		{"genre", details.Genres[0].Name, "Role-playing (RPG)"},
		{"theme", details.Themes[0].Name, "Action"},
		{"game mode", details.GameModes[0].Name, "Single player"},
		{"platform", details.Platforms[0].Name, "PC (Microsoft Windows)"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("refreshCatalogItems()%s = %q, want %q", tt.kind, tt.got, tt.want)
		}
	}
}

// TestRefreshCatalogItemsErrors checks that a failure returns an error, and that a failed IGDB request saves nothing.
func TestRefreshCatalogItemsErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		setup         func(t *testing.T, server *Server, fake *fakeIGDB)
		checkNoGenres bool
	}{
		{
			name: "IGDB fails",
			setup: func(_ *testing.T, _ *Server, fake *fakeIGDB) {
				fake.itemListsErr = errors.New("down")
			},
			checkNoGenres: true,
		},
		{
			name: "database fails",
			setup: func(_ *testing.T, server *Server, _ *fakeIGDB) {
				_ = server.store.Close()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			fake := newCatalogItemsIGDB()
			server.igdbClient = fake
			tt.setup(t, server, fake)

			if err := server.refreshCatalogItems(t.Context()); err == nil {
				t.Error("refreshCatalogItems()error = nil, want an error")
			}
			if tt.checkNoGenres {
				if genres := listGenres(t, server); len(genres) != 0 {
					t.Errorf("refreshCatalogItems()saved %d genres, want 0", len(genres))
				}
			}
		})
	}
}

func TestCatalogGameFromIGDBFields(t *testing.T) {
	t.Parallel()
	releasedAt := time.Date(2001, time.November, 15, 0, 0, 0, 0, time.UTC)

	game := igdb.Game{
		ID:               740,
		ParentGameID:     456,
		Name:             "Halo: Combat Evolved",
		GameType:         igdb.GameTypeRemaster,
		Cover:            igdb.Cover{URL: "//images.igdb.com/igdb/image/upload/t_thumb/co2r2r.jpg"},
		FirstReleaseDate: releasedAt.Unix(),
		Summary:          "The first game in the Halo series.",
	}

	got := catalogGameFromIGDB(game)

	if got.IGDBID != 740 {
		t.Errorf("IGDBID = %d, want %d", got.IGDBID, 740)
	}
	if got.Title != "Halo: Combat Evolved" {
		t.Errorf("Title = %q, want %q", got.Title, "Halo: Combat Evolved")
	}
	if got.GameType != igdb.GameTypeRemaster {
		t.Errorf("GameType = %v, want %v", got.GameType, igdb.GameTypeRemaster)
	}

	if got.ParentIGDBID == nil || *got.ParentIGDBID != 456 {
		t.Errorf("ParentIGDBID = %v, want 456", derefOrNil(got.ParentIGDBID))
	}
	if got.Summary == nil || *got.Summary != "The first game in the Halo series." {
		t.Errorf("Summary = %v, want %q", derefOrNil(got.Summary), "The first game in the Halo series.")
	}

	wantCover := "https://images.igdb.com/igdb/image/upload/t_cover_big/co2r2r.jpg"
	if got.CoverURL == nil || *got.CoverURL != wantCover {
		t.Errorf("CoverURL = %v, want %q", derefOrNil(got.CoverURL), wantCover)
	}
	if got.ReleasedAt == nil || !got.ReleasedAt.Equal(releasedAt) || got.ReleasedAt.Location() != time.UTC {
		t.Errorf("ReleasedAt = %v, want %v", derefOrNil(got.ReleasedAt), releasedAt)
	}
}

func TestCatalogGameFromIGDBMissingFields(t *testing.T) {
	t.Parallel()
	// Only the fields IGDB always returns. Everything else is its zero value.
	game := igdb.Game{
		ID:       740,
		Name:     "Halo: Combat Evolved",
		GameType: igdb.GameTypeMain,
	}

	got := catalogGameFromIGDB(game)

	if got.ParentIGDBID != nil {
		t.Errorf("ParentIGDBID = %d, want nil", *got.ParentIGDBID)
	}
	if got.Summary != nil {
		t.Errorf("Summary = %q, want nil", *got.Summary)
	}
	if got.CoverURL != nil {
		t.Errorf("CoverURL = %q, want nil", *got.CoverURL)
	}
	if got.ReleasedAt != nil {
		t.Errorf("ReleasedAt = %v, want nil", *got.ReleasedAt)
	}
}

func TestCatalogGameFromIGDB(t *testing.T) {
	t.Parallel()
	game := igdb.Game{
		ID:         1942,
		Name:       "The Witcher 3: Wild Hunt",
		Platforms:  []igdb.NamedItem{{ID: 6, Name: "PC (Microsoft Windows)"}},
		Genres:     []igdb.NamedItem{{ID: 12, Name: "Role-playing (RPG)"}},
		Themes:     []igdb.NamedItem{{ID: 17, Name: "Fantasy"}},
		GameModes:  []igdb.NamedItem{{ID: 1, Name: "Single player"}},
		Series:     []igdb.NamedItem{{ID: 62, Name: "The Witcher"}},
		Franchises: []igdb.NamedItem{{ID: 452, Name: "The Witcher"}},
	}

	got := catalogGameFromIGDB(game)

	if got.IGDBID != 1942 {
		t.Errorf("IGDBID = %d, want %d", got.IGDBID, 1942)
	}
	wantPlatforms := []database.CatalogPlatform{
		{IGDBID: 6, Name: "PC (Microsoft Windows)"},
	}
	if !slices.Equal(got.Platforms, wantPlatforms) {
		t.Errorf("Platforms = %v, want %v", got.Platforms, wantPlatforms)
	}
	wantGenres := []database.CatalogItem{{IGDBID: 12, Name: "Role-playing (RPG)"}}
	if !slices.Equal(got.Genres, wantGenres) {
		t.Errorf("Genres = %v, want %v", got.Genres, wantGenres)
	}
	wantThemes := []database.CatalogItem{{IGDBID: 17, Name: "Fantasy"}}
	if !slices.Equal(got.Themes, wantThemes) {
		t.Errorf("Themes = %v, want %v", got.Themes, wantThemes)
	}
	wantModes := []database.CatalogItem{{IGDBID: 1, Name: "Single player"}}
	if !slices.Equal(got.GameModes, wantModes) {
		t.Errorf("GameModes = %v, want %v", got.GameModes, wantModes)
	}
	wantSeries := []database.CatalogItem{{IGDBID: 62, Name: "The Witcher"}}
	if !slices.Equal(got.Series, wantSeries) {
		t.Errorf("Series = %v, want %v", got.Series, wantSeries)
	}
	wantFranchises := []database.CatalogItem{{IGDBID: 452, Name: "The Witcher"}}
	if !slices.Equal(got.Franchises, wantFranchises) {
		t.Errorf("Franchises = %v, want %v", got.Franchises, wantFranchises)
	}
}

// TestCatalogPlatformsFromIGDB checks the release of a platform for each kind of IGDB release date.
func TestCatalogPlatformsFromIGDB(t *testing.T) {
	t.Parallel()
	entry := func(date int64, format, status string) igdb.ReleaseDate {
		e := igdb.ReleaseDate{Platform: 6, Date: date}
		e.DateFormat.Format = format
		e.Status.Name = status
		return e
	}
	tests := []struct {
		name            string
		releaseDates    []igdb.ReleaseDate
		wantReleasedAt  any
		wantDateFormat  any
		wantEarlyAccess bool
	}{
		{
			"full release",
			[]igdb.ReleaseDate{entry(1431993600, "YYYYMMDD", "Full Release")},
			time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC), "YYYYMMDD", false,
		},
		{
			"early access",
			[]igdb.ReleaseDate{entry(1431993600, "YYYYMM", "Early Access")},
			time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC), "YYYYMM", true,
		},
		{"unknown date", []igdb.ReleaseDate{entry(0, "TBD", "")}, nil, "TBD", false},
		{"platform without a release", nil, nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := catalogPlatformsFromIGDB(igdb.Game{
				Platforms:    []igdb.NamedItem{{ID: 6, Name: "PC"}},
				ReleaseDates: tt.releaseDates,
			})

			if len(got) != 1 {
				t.Fatalf("len(catalogPlatformsFromIGDB()) = %d, want 1", len(got))
			}
			if want := (database.CatalogItem{IGDBID: 6, Name: "PC"}); got[0].CatalogItem != want {
				t.Errorf("CatalogItem = %v, want %v", got[0].CatalogItem, want)
			}
			release := got[0].Release
			if releasedAt := derefOrNil(release.ReleasedAt); releasedAt != tt.wantReleasedAt {
				t.Errorf("ReleasedAt = %v, want %v", releasedAt, tt.wantReleasedAt)
			}
			if dateFormat := derefOrNil(release.DateFormat); dateFormat != tt.wantDateFormat {
				t.Errorf("DateFormat = %v, want %v", dateFormat, tt.wantDateFormat)
			}
			if release.EarlyAccess != tt.wantEarlyAccess {
				t.Errorf("EarlyAccess = %v, want %v", release.EarlyAccess, tt.wantEarlyAccess)
			}
		})
	}
}

// TestCatalogPlatformsFromIGDBFixture checks that each platform of The Witcher 3 gets its own release, and that the
// platform without a release stays in the result.
func TestCatalogPlatformsFromIGDBFixture(t *testing.T) {
	t.Parallel()
	game := loadIGDBGame(t, "game_by_id.json")

	got := catalogPlatformsFromIGDB(game)

	if len(got) != 7 {
		t.Errorf("len(catalogPlatformsFromIGDB()) = %d, want %d", len(got), 7)
	}
	tests := []struct {
		platform int64
		want     any
	}{
		{6, time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)},
		{130, time.Date(2021, 1, 28, 0, 0, 0, 0, time.UTC)},
		{169, time.Date(2022, 12, 14, 0, 0, 0, 0, time.UTC)},
		{508, nil},
	}
	for _, tt := range tests {
		i := slices.IndexFunc(got, func(p database.CatalogPlatform) bool { return p.IGDBID == tt.platform })
		if i == -1 {
			t.Errorf("platform %d is missing, want it in the result", tt.platform)
			continue
		}
		if releasedAt := derefOrNil(got[i].Release.ReleasedAt); releasedAt != tt.want {
			t.Errorf("platform %d ReleasedAt = %v, want %v", tt.platform, releasedAt, tt.want)
		}
	}
}

func TestCompaniesFromIGDB(t *testing.T) {
	t.Parallel()
	involved := func(id int64, name string, developer, publisher bool) igdb.InvolvedCompany {
		return igdb.InvolvedCompany{Company: igdb.NamedItem{ID: id, Name: name}, Developer: developer, Publisher: publisher}
	}
	catalog := func(id int64, name string, developer, publisher bool) database.CatalogCompany {
		return database.CatalogCompany{
			IGDBID:    id,
			Name:      name,
			Developer: developer,
			Publisher: publisher,
		}
	}
	tests := []struct {
		name     string
		involved []igdb.InvolvedCompany
		want     []database.CatalogCompany
	}{
		{"none", nil, []database.CatalogCompany{}},
		{
			"roles kept",
			[]igdb.InvolvedCompany{involved(908, "CD Projekt RED", true, false), involved(4291, "CD Projekt", false, true)},
			[]database.CatalogCompany{catalog(908, "CD Projekt RED", true, false), catalog(4291, "CD Projekt", false, true)},
		},
		{
			"no role skipped",
			[]igdb.InvolvedCompany{involved(946, "Saber Interactive", false, false)},
			[]database.CatalogCompany{},
		},
		{
			"roles merged",
			[]igdb.InvolvedCompany{
				involved(908, "CD Projekt RED", true, false),
				involved(4291, "CD Projekt", false, true),
				involved(908, "CD Projekt RED", false, true),
			},
			[]database.CatalogCompany{catalog(908, "CD Projekt RED", true, true), catalog(4291, "CD Projekt", false, true)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := companiesFromIGDB(tt.involved)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("companiesFromIGDB() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCatalogItemsFromIGDB(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		items []igdb.NamedItem
		want  []database.CatalogItem
	}{
		{
			"two items",
			[]igdb.NamedItem{{ID: 12, Name: "Role-playing (RPG)"}, {ID: 31, Name: "Adventure"}},
			[]database.CatalogItem{{IGDBID: 12, Name: "Role-playing (RPG)"}, {IGDBID: 31, Name: "Adventure"}},
		},
		{"no items", nil, []database.CatalogItem{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := catalogItemsFromIGDB(tt.items)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("catalogItemsFromIGDB() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
