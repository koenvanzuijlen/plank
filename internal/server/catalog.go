package server

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// refreshCatalog deletes the unused games from the catalog, then refreshes every other game from IGDB, with its
// platforms, and the DLC list of every base game. A game that IGDB doesn't return keeps its cached data. The first
// error stops the refresh; the games saved before it keep their new data. Returns an error if the unused games can't
// be deleted, the catalog can't be read, an IGDB request fails or a game can't be saved.
func (server *Server) refreshCatalog(ctx context.Context) error {
	started := time.Now()
	fetchedAt := server.now().UTC()

	deleted, err := server.store.DeleteUnusedGames(ctx)
	if err != nil {
		return fmt.Errorf("delete unused games: %w", err)
	}

	catalogIDs, err := server.store.ListCatalogIGDBIDs(ctx)
	if err != nil {
		return fmt.Errorf("list catalog: %w", err)
	}

	games, err := server.igdbClient.GamesByIDs(ctx, catalogIDs)
	if err != nil {
		return fmt.Errorf("fetch games: %w", err)
	}

	var parentIDs []int64
	for _, game := range games {
		err := server.store.SaveGame(ctx, catalogGameFromIGDB(game), fetchedAt)
		if err != nil {
			return fmt.Errorf("save game %d: %w", game.ID, err)
		}

		if !game.GameType.DLC() {
			parentIDs = append(parentIDs, game.ID)
		}
	}

	dlcs, err := server.igdbClient.DLCs(ctx, parentIDs)
	if err != nil {
		return fmt.Errorf("fetch DLCs: %w", err)
	}

	dlcsByParent := make(map[int64][]database.CatalogGame, len(parentIDs))
	for _, dlc := range dlcs {
		dlcsByParent[dlc.ParentGameID] = append(dlcsByParent[dlc.ParentGameID], catalogGameFromIGDB(dlc))
	}

	for _, parentID := range parentIDs {
		err := server.store.SaveDLCs(ctx, parentID, dlcsByParent[parentID], fetchedAt)
		if err != nil {
			return fmt.Errorf("save DLCs of %d: %w", parentID, err)
		}
	}

	server.logger.Info(
		"Refreshed game data",
		"deleted",
		deleted,
		"games",
		len(games),
		"missing",
		len(catalogIDs)-len(games),
		"dlc_lists",
		len(parentIDs),
		"dlcs",
		len(dlcs),
		"duration",
		time.Since(started),
	)

	return nil
}

// refreshCatalogItems fetches the full lists of genres, themes, game modes and platforms from IGDB and saves them in
// the catalog. A failed request saves nothing. Returns an error if an IGDB request fails or the items can't be saved.
func (server *Server) refreshCatalogItems(ctx context.Context) error {
	started := time.Now()
	fetchedAt := server.now().UTC()

	lists, err := server.igdbClient.ItemLists(ctx)
	if err != nil {
		return fmt.Errorf("fetch item lists: %w", err)
	}

	catalogItems := database.CatalogItems{
		Genres:    catalogItemsFromIGDB(lists.Genres),
		Themes:    catalogItemsFromIGDB(lists.Themes),
		GameModes: catalogItemsFromIGDB(lists.GameModes),
		Platforms: catalogItemsFromIGDB(lists.Platforms),
	}
	err = server.store.SaveCatalogItems(ctx, catalogItems, fetchedAt)
	if err != nil {
		return fmt.Errorf("save catalog items: %w", err)
	}

	server.logger.Info(
		"Refreshed genres, themes, game modes and platforms",
		"genres",
		len(catalogItems.Genres),
		"themes",
		len(catalogItems.Themes),
		"game_modes",
		len(catalogItems.GameModes),
		"platforms",
		len(catalogItems.Platforms),
		"duration",
		time.Since(started),
	)
	return nil
}

// igdbPageTimeout is the longest time that a page waits for one IGDB request. It is shorter than the limit of the
// IGDB client, because the user sees no page during the wait.
const igdbPageTimeout = 3 * time.Second

// fetchGame fetches a game from IGDB, caches it in the catalog with its platforms, and returns it. Only the IGDB call
// is limited to igdbPageTimeout. Errors wrap the IGDB error, so callers can check for igdb.ErrGameNotFound.
func (server *Server) fetchGame(ctx context.Context, igdbID int64) (igdb.Game, error) {
	now := server.now().UTC()

	igdbCtx, cancel := context.WithTimeout(ctx, igdbPageTimeout)
	defer cancel()
	game, err := server.igdbClient.GameByID(igdbCtx, igdbID)
	if err != nil {
		return igdb.Game{}, fmt.Errorf("fetch from igdb: %w", err)
	}

	err = server.store.SaveGame(ctx, catalogGameFromIGDB(game), now)
	if err != nil {
		return igdb.Game{}, fmt.Errorf("save game: %w", err)
	}
	return game, nil
}

// fetchDLCs fetches the DLC of a game from IGDB and caches them in the database. Only the IGDB call is limited to
// igdbPageTimeout.
func (server *Server) fetchDLCs(ctx context.Context, igdbID int64) error {
	now := server.now().UTC()

	igdbCtx, cancel := context.WithTimeout(ctx, igdbPageTimeout)
	defer cancel()
	dlcs, err := server.igdbClient.DLCs(igdbCtx, []int64{igdbID})
	if err != nil {
		return fmt.Errorf("fetch from igdb: %w", err)
	}

	dlcsToSave := make([]database.CatalogGame, len(dlcs))
	for i, dlc := range dlcs {
		dlcsToSave[i] = catalogGameFromIGDB(dlc)
	}

	err = server.store.SaveDLCs(ctx, igdbID, dlcsToSave, now)
	if err != nil {
		return fmt.Errorf("save dlcs: %w", err)
	}
	return nil
}

// catalogGameFromIGDB converts an IGDB game to the catalog game that a catalog write saves. A value that IGDB does
// not have becomes nil.
func catalogGameFromIGDB(game igdb.Game) database.CatalogGame {
	return database.CatalogGame{
		IGDBID:       game.ID,
		ParentIGDBID: ptrIfNonZero(game.ParentGameID),
		Title:        game.Name,
		GameType:     game.GameType,
		CoverURL:     ptrIfNonZero(game.CoverURL()),
		ReleasedAt:   ptrIfNonZero(game.ReleasedAt()),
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

// catalogPlatformsFromIGDB returns the platforms of game, each with the release that Plank shows (see
// igdb.Game.PlatformReleases). A platform without a release has the zero release.
func catalogPlatformsFromIGDB(game igdb.Game) []database.CatalogPlatform {
	releases := game.PlatformReleases()
	platforms := make([]database.CatalogPlatform, len(game.Platforms))
	for i, platform := range game.Platforms {
		release := releases[platform.ID]
		platforms[i] = database.CatalogPlatform{
			IGDBID: platform.ID,
			Name:   platform.Name,
			Release: database.PlatformRelease{
				ReleasedAt:  ptrIfNonZero(release.ReleasedAt),
				DateFormat:  ptrIfNonZero(release.DateFormat),
				EarlyAccess: release.EarlyAccess,
			},
		}
	}
	return platforms
}

// companiesFromIGDB returns the developers and the publishers of a game as catalog companies, each company once with
// all its roles, in the order of their first appearance. It skips a company without the role developer or publisher.
func companiesFromIGDB(involved []igdb.InvolvedCompany) []database.CatalogCompany {
	companies := []database.CatalogCompany{}
	index := make(map[int64]int)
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
			IGDBID:    company.Company.ID,
			Name:      company.Company.Name,
			Developer: company.Developer,
			Publisher: company.Publisher,
		})
		index[company.Company.ID] = len(companies) - 1
	}
	return companies
}

// catalogItemsFromIGDB converts IGDB items to catalog items, in the same order.
func catalogItemsFromIGDB(items []igdb.NamedItem) []database.CatalogItem {
	result := make([]database.CatalogItem, len(items))
	for i, item := range items {
		result[i] = database.CatalogItem{
			IGDBID: item.ID,
			Name:   item.Name,
		}
	}
	return result
}
