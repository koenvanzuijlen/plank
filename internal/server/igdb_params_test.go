package server

import (
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

func TestCatalogGameFromIGDBFields(t *testing.T) {
	t.Parallel()
	releasedAt := time.Date(2001, time.November, 15, 0, 0, 0, 0, time.UTC)

	game := igdb.Game{
		ID:               740,
		ParentGameID:     456,
		Name:             "Halo: Combat Evolved",
		GameType:         igdb.GameTypeRemaster,
		Cover:            igdb.Cover{URL: "//images.igdb.com/igdb/image/upload/t_thumb/co2r2r.jpg"},
		FirstReleaseDate: int(releasedAt.Unix()),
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
	involved := func(id int, name string, developer, publisher bool) igdb.InvolvedCompany {
		return igdb.InvolvedCompany{Company: igdb.NamedItem{ID: id, Name: name}, Developer: developer, Publisher: publisher}
	}
	catalog := func(id int64, name string, developer, publisher bool) database.CatalogCompany {
		return database.CatalogCompany{
			CatalogItem: database.CatalogItem{IGDBID: id, Name: name},
			Developer:   developer,
			Publisher:   publisher,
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
		{CatalogItem: database.CatalogItem{IGDBID: 6, Name: "PC (Microsoft Windows)"}},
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
	entry := func(date int, format, status string) igdb.ReleaseDate {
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
