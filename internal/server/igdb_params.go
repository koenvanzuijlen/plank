package server

import (
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// upsertGameParamsFromIGDB converts an IGDB game to UpsertGame parameters.
func upsertGameParamsFromIGDB(game igdb.Game, fetchedAt time.Time) dbgen.UpsertGameParams {
	releasedAt := time.Time{}
	if game.FirstReleaseDate != 0 {
		releasedAt = time.Unix(int64(game.FirstReleaseDate), 0).UTC()
	}
	return dbgen.UpsertGameParams{
		IgdbID:       int64(game.ID),
		FetchedAt:    fetchedAt,
		ParentIgdbID: ptrIfNonZero(int64(game.ParentGameID)),
		Title:        game.Name,
		GameType:     int64(game.GameType),
		CoverUrl:     ptrIfNonZero(game.CoverURL()),
		ReleasedAt:   ptrIfNonZero(releasedAt),
		Summary:      ptrIfNonZero(game.Summary),
	}
}

// catalogItemParams is the type set of the sqlc parameters that upsert a named IGDB item, such as
// dbgen.UpsertPlatformParams and dbgen.UpsertGenreParams. sqlc generates one struct per table, and these structs have
// the same fields.
type catalogItemParams interface {
	~struct {
		IgdbID    int64
		FetchedAt time.Time
		Name      string
	}
}

// catalogItemsFromIGDB converts IGDB items to catalog items, in the same order.
func catalogItemsFromIGDB(items []igdb.NamedItem) []database.CatalogItem {
	result := make([]database.CatalogItem, len(items))
	for i, item := range items {
		result[i] = database.CatalogItem{
			IGDBID: int64(item.ID),
			Name:   item.Name,
		}
	}
	return result
}

// namedItemParam converts an IGDB item to the upsert parameters P of its table, with fetchedAt.
func namedItemParam[P catalogItemParams](item igdb.NamedItem, fetchedAt time.Time) P {
	return P{
		IgdbID:    int64(item.ID),
		FetchedAt: fetchedAt,
		Name:      item.Name,
	}
}

// namedItemParams converts IGDB items to the upsert parameters P of their table, all with fetchedAt.
func namedItemParams[P catalogItemParams](items []igdb.NamedItem, fetchedAt time.Time) []P {
	result := make([]P, len(items))
	for i, item := range items {
		result[i] = namedItemParam[P](item, fetchedAt)
	}
	return result
}

// companiesFromIGDB returns the developers and the publishers of a game as catalog companies, each company once with
// all its roles, in the order of their first appearance. It skips a company without the role developer or publisher.
func companiesFromIGDB(involved []igdb.InvolvedCompany, fetchedAt time.Time) []database.CatalogCompany {
	companies := []database.CatalogCompany{}
	index := make(map[int]int)
	for _, company := range involved {
		if !company.Developer && !company.Publisher {
			continue
		}
		idx, ok := index[company.Company.ID]
		if ok {
			companies[idx].Developer = companies[idx].Developer || company.Developer
			companies[idx].Publisher = companies[idx].Publisher || company.Publisher
			continue
		}
		companies = append(companies, database.CatalogCompany{
			Company:   namedItemParam[dbgen.UpsertCompanyParams](company.Company, fetchedAt),
			Developer: company.Developer,
			Publisher: company.Publisher,
		})
		index[company.Company.ID] = len(companies) - 1
	}
	return companies
}

// releasesFromIGDB returns the release of each platform of game (see igdb.Game.PlatformReleases) as catalog releases,
// by platform IGDB ID.
func releasesFromIGDB(game igdb.Game) map[int64]database.PlatformRelease {
	releases := make(map[int64]database.PlatformRelease)
	for platformID, release := range game.PlatformReleases() {
		var releasedAt *time.Time
		if release.Date != 0 {
			t := time.Unix(int64(release.Date), 0).UTC()
			releasedAt = &t
		}

		releases[int64(platformID)] = database.PlatformRelease{
			ReleasedAt:  releasedAt,
			DateFormat:  ptrIfNonZero(release.DateFormat),
			EarlyAccess: release.EarlyAccess,
		}
	}
	return releases
}

// catalogGameFromIGDB converts an IGDB game to the catalog game that a catalog write saves.
func catalogGameFromIGDB(game igdb.Game, fetchedAt time.Time) database.CatalogGame {
	return database.CatalogGame{
		Game:       upsertGameParamsFromIGDB(game, fetchedAt),
		Platforms:  namedItemParams[dbgen.UpsertPlatformParams](game.Platforms, fetchedAt),
		Genres:     namedItemParams[dbgen.UpsertGenreParams](game.Genres, fetchedAt),
		Themes:     namedItemParams[dbgen.UpsertThemeParams](game.Themes, fetchedAt),
		GameModes:  namedItemParams[dbgen.UpsertGameModeParams](game.GameModes, fetchedAt),
		Companies:  companiesFromIGDB(game.InvolvedCompanies, fetchedAt),
		Series:     namedItemParams[dbgen.UpsertSeriesParams](game.Series, fetchedAt),
		Franchises: namedItemParams[dbgen.UpsertFranchiseParams](game.Franchises, fetchedAt),
		Releases:   releasesFromIGDB(game),
	}
}
