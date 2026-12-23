package server

import (
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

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

// companiesFromIGDB returns the developers and the publishers of a game as catalog companies, each company once with
// all its roles, in the order of their first appearance. It skips a company without the role developer or publisher.
func companiesFromIGDB(involved []igdb.InvolvedCompany) []database.CatalogCompany {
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
			CatalogItem: database.CatalogItem{IGDBID: int64(company.Company.ID), Name: company.Company.Name},
			Developer:   company.Developer,
			Publisher:   company.Publisher,
		})
		index[company.Company.ID] = len(companies) - 1
	}
	return companies
}

// catalogPlatformsFromIGDB returns the platforms of game, each with the release that Plank shows (see
// igdb.Game.PlatformReleases). A platform without a release has the zero release.
func catalogPlatformsFromIGDB(game igdb.Game) []database.CatalogPlatform {
	releases := game.PlatformReleases()
	platforms := make([]database.CatalogPlatform, len(game.Platforms))
	for i, platform := range game.Platforms {
		release := releases[platform.ID]
		var releasedAt *time.Time
		if release.Date != 0 {
			t := time.Unix(int64(release.Date), 0).UTC()
			releasedAt = &t
		}
		platforms[i] = database.CatalogPlatform{
			CatalogItem: database.CatalogItem{IGDBID: int64(platform.ID), Name: platform.Name},
			Release: database.PlatformRelease{
				ReleasedAt:  releasedAt,
				DateFormat:  ptrIfNonZero(release.DateFormat),
				EarlyAccess: release.EarlyAccess,
			},
		}
	}
	return platforms
}

// catalogGameFromIGDB converts an IGDB game to the catalog game that a catalog write saves. A value that IGDB does
// not have becomes nil.
func catalogGameFromIGDB(game igdb.Game) database.CatalogGame {
	releasedAt := time.Time{}
	if game.FirstReleaseDate != 0 {
		releasedAt = time.Unix(int64(game.FirstReleaseDate), 0).UTC()
	}
	return database.CatalogGame{
		IGDBID:       int64(game.ID),
		ParentIGDBID: ptrIfNonZero(int64(game.ParentGameID)),
		Title:        game.Name,
		GameType:     game.GameType,
		CoverURL:     ptrIfNonZero(game.CoverURL()),
		ReleasedAt:   ptrIfNonZero(releasedAt),
		Summary:      ptrIfNonZero(game.Summary),
		Platforms:    catalogPlatformsFromIGDB(game),
		Genres:       catalogItemsFromIGDB(game.Genres),
		Themes:       catalogItemsFromIGDB(game.Themes),
		GameModes:    catalogItemsFromIGDB(game.GameModes),
		Companies:    companiesFromIGDB(game.InvolvedCompanies),
		Series:       catalogItemsFromIGDB(game.Series),
		Franchises:   catalogItemsFromIGDB(game.Franchises),
	}
}
