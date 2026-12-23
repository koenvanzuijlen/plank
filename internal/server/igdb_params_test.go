package server

import (
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

func TestUpsertGameParamsFromIGDB(t *testing.T) {
	t.Parallel()
	releasedAt := time.Date(2001, time.November, 15, 0, 0, 0, 0, time.UTC)
	fetchedAt := time.Date(2026, time.October, 6, 12, 0, 0, 0, time.UTC)

	game := igdb.Game{
		ID:               740,
		ParentGameID:     456,
		Name:             "Halo: Combat Evolved",
		GameType:         igdb.GameTypeMain,
		Cover:            igdb.Cover{URL: "//images.igdb.com/igdb/image/upload/t_thumb/co2r2r.jpg"},
		FirstReleaseDate: int(releasedAt.Unix()),
		Summary:          "The first game in the Halo series.",
	}

	params := upsertGameParamsFromIGDB(game, fetchedAt)

	if params.IgdbID != 740 {
		t.Errorf("IgdbID = %d, want %d", params.IgdbID, 740)
	}
	if params.Title != "Halo: Combat Evolved" {
		t.Errorf("Title = %q, want %q", params.Title, "Halo: Combat Evolved")
	}
	if params.GameType != int64(igdb.GameTypeMain) {
		t.Errorf("GameType = %d, want %d", params.GameType, igdb.GameTypeMain)
	}
	if !params.FetchedAt.Equal(fetchedAt) {
		t.Errorf("FetchedAt = %v, want %v", params.FetchedAt, fetchedAt)
	}

	if params.ParentIgdbID == nil || *params.ParentIgdbID != 456 {
		t.Errorf("ParentIgdbID = %v, want 456", derefOrNil(params.ParentIgdbID))
	}
	if params.Summary == nil || *params.Summary != "The first game in the Halo series." {
		t.Errorf("Summary = %v, want %q", derefOrNil(params.Summary), "The first game in the Halo series.")
	}

	wantCover := "https://images.igdb.com/igdb/image/upload/t_cover_big/co2r2r.jpg"
	if params.CoverUrl == nil || *params.CoverUrl != wantCover {
		t.Errorf("CoverUrl = %v, want %q", derefOrNil(params.CoverUrl), wantCover)
	}
	if params.ReleasedAt == nil || !params.ReleasedAt.Equal(releasedAt) {
		t.Errorf("ReleasedAt = %v, want %v", derefOrNil(params.ReleasedAt), releasedAt)
	}
}

func TestUpsertGameParamsFromIGDBMissingFields(t *testing.T) {
	t.Parallel()
	// Only the fields IGDB always returns. Everything else is its zero value.
	game := igdb.Game{
		ID:       740,
		Name:     "Halo: Combat Evolved",
		GameType: igdb.GameTypeMain,
	}

	params := upsertGameParamsFromIGDB(game, time.Date(2026, time.October, 6, 12, 0, 0, 0, time.UTC))

	if params.ParentIgdbID != nil {
		t.Errorf("ParentIgdbID = %d, want nil", *params.ParentIgdbID)
	}
	if params.Summary != nil {
		t.Errorf("Summary = %q, want nil", *params.Summary)
	}
	if params.CoverUrl != nil {
		t.Errorf("CoverUrl = %q, want nil", *params.CoverUrl)
	}
	if params.ReleasedAt != nil {
		t.Errorf("ReleasedAt = %v, want nil", *params.ReleasedAt)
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

func TestNamedItemParam(t *testing.T) {
	t.Parallel()
	item := igdb.NamedItem{ID: 11, Name: "Xbox"}
	fetchedAt := time.Date(2026, time.October, 6, 12, 0, 0, 0, time.UTC)

	got := namedItemParam[dbgen.UpsertPlatformParams](item, fetchedAt)

	want := dbgen.UpsertPlatformParams{IgdbID: 11, FetchedAt: fetchedAt, Name: "Xbox"}
	if got != want {
		t.Errorf("namedItemParam() = %v, want %v", got, want)
	}
}

func TestCompaniesFromIGDB(t *testing.T) {
	t.Parallel()
	fetchedAt := time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)
	involved := func(id int, name string, developer, publisher bool) igdb.InvolvedCompany {
		return igdb.InvolvedCompany{Company: igdb.NamedItem{ID: id, Name: name}, Developer: developer, Publisher: publisher}
	}
	catalog := func(id int64, name string, developer, publisher bool) database.CatalogCompany {
		return database.CatalogCompany{
			Company:   dbgen.UpsertCompanyParams{IgdbID: id, FetchedAt: fetchedAt, Name: name},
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
			got := companiesFromIGDB(tt.involved, fetchedAt)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("companiesFromIGDB() = %v, want %v", got, tt.want)
			}
		})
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
	fetchedAt := time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)

	got := catalogGameFromIGDB(game, fetchedAt)

	if got.Game.IgdbID != 1942 {
		t.Errorf("Game.IgdbID = %d, want %d", got.Game.IgdbID, 1942)
	}
	wantPlatforms := []dbgen.UpsertPlatformParams{{IgdbID: 6, FetchedAt: fetchedAt, Name: "PC (Microsoft Windows)"}}
	if !slices.Equal(got.Platforms, wantPlatforms) {
		t.Errorf("Platforms = %v, want %v", got.Platforms, wantPlatforms)
	}
	wantGenres := []dbgen.UpsertGenreParams{{IgdbID: 12, FetchedAt: fetchedAt, Name: "Role-playing (RPG)"}}
	if !slices.Equal(got.Genres, wantGenres) {
		t.Errorf("Genres = %v, want %v", got.Genres, wantGenres)
	}
	wantThemes := []dbgen.UpsertThemeParams{{IgdbID: 17, FetchedAt: fetchedAt, Name: "Fantasy"}}
	if !slices.Equal(got.Themes, wantThemes) {
		t.Errorf("Themes = %v, want %v", got.Themes, wantThemes)
	}
	wantModes := []dbgen.UpsertGameModeParams{{IgdbID: 1, FetchedAt: fetchedAt, Name: "Single player"}}
	if !slices.Equal(got.GameModes, wantModes) {
		t.Errorf("GameModes = %v, want %v", got.GameModes, wantModes)
	}
	wantSeries := []dbgen.UpsertSeriesParams{{IgdbID: 62, FetchedAt: fetchedAt, Name: "The Witcher"}}
	if !slices.Equal(got.Series, wantSeries) {
		t.Errorf("Series = %v, want %v", got.Series, wantSeries)
	}
	wantFranchises := []dbgen.UpsertFranchiseParams{{IgdbID: 452, FetchedAt: fetchedAt, Name: "The Witcher"}}
	if !slices.Equal(got.Franchises, wantFranchises) {
		t.Errorf("Franchises = %v, want %v", got.Franchises, wantFranchises)
	}
}

func TestNamedItemParamsEmpty(t *testing.T) {
	t.Parallel()
	fetchedAt := time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)

	got := namedItemParams[dbgen.UpsertGenreParams](nil, fetchedAt)

	if len(got) != 0 {
		t.Errorf("namedItemParams(nil) = %v, want an empty slice", got)
	}
}

func TestReleasesFromIGDB(t *testing.T) {
	t.Parallel()
	game := loadIGDBGame(t, "game_by_id.json")

	got := releasesFromIGDB(game)

	if len(got) != 6 {
		t.Errorf("releasesFromIGDB() has %d platforms, want %d", len(got), 6)
	}
	tests := []struct {
		platform int64
		want     time.Time
	}{
		{6, time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)},
		{130, time.Date(2021, 1, 28, 0, 0, 0, 0, time.UTC)},
		{169, time.Date(2022, 12, 14, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		release, ok := got[tt.platform]
		if !ok {
			t.Errorf("releasesFromIGDB()[%d] is missing, want a release", tt.platform)
			continue
		}
		if release.ReleasedAt == nil || !release.ReleasedAt.Equal(tt.want) || release.ReleasedAt.Location() != time.UTC {
			t.Errorf("releasesFromIGDB()[%d].ReleasedAt = %v, want %v", tt.platform, release.ReleasedAt, tt.want)
		}
		if release.DateFormat == nil || *release.DateFormat != igdb.DateFormatDay {
			t.Errorf("releasesFromIGDB()[%d].DateFormat = %v, want %q", tt.platform, release.DateFormat, igdb.DateFormatDay)
		}
		if release.EarlyAccess {
			t.Errorf("releasesFromIGDB()[%d].EarlyAccess = true, want false", tt.platform)
		}
	}
	if release, ok := got[508]; ok {
		t.Errorf("releasesFromIGDB()[508] = %v, want no release", release)
	}
}

func TestReleasesFromIGDBUnknownDate(t *testing.T) {
	t.Parallel()
	entry := igdb.ReleaseDate{Platform: 6}
	entry.DateFormat.Format = igdb.DateFormatTBD

	got := releasesFromIGDB(igdb.Game{ReleaseDates: []igdb.ReleaseDate{entry}})

	release := got[6]
	if release.ReleasedAt != nil {
		t.Errorf("releasesFromIGDB()[6].ReleasedAt = %v, want nil", *release.ReleasedAt)
	}
	if release.DateFormat == nil || *release.DateFormat != igdb.DateFormatTBD {
		t.Errorf("releasesFromIGDB()[6].DateFormat = %v, want %q", release.DateFormat, igdb.DateFormatTBD)
	}
}
