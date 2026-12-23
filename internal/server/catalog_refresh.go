package server

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// RefreshCatalog deletes the unused games from the catalog, then refreshes every other game from IGDB, with its
// platforms, and the DLC list of every base game. A game that IGDB doesn't return keeps its cached data. The first
// error stops the refresh; the games saved before it keep their new data. Returns an error if the unused games can't
// be deleted, the catalog can't be read, an IGDB request fails or a game can't be saved.
func (server *Server) RefreshCatalog(ctx context.Context) error {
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
	igdbIDs := make([]int, len(catalogIDs))
	for i, id := range catalogIDs {
		igdbIDs[i] = int(id)
	}

	games, err := server.igdbClient.GamesByIDs(ctx, igdbIDs)
	if err != nil {
		return fmt.Errorf("fetch games: %w", err)
	}

	var parentIDs []int
	for _, game := range games {
		err := server.store.SaveGame(ctx, catalogGameFromIGDB(game), fetchedAt)
		if err != nil {
			return fmt.Errorf("save game %d: %w", game.ID, err)
		}

		if !game.GameType.DLC() {
			parentIDs = append(parentIDs, game.ID)
		}
	}

	dlcs, err := server.igdbClient.DLCsOfGames(ctx, parentIDs)
	if err != nil {
		return fmt.Errorf("fetch DLCs: %w", err)
	}

	dlcsByParent := make(map[int][]database.CatalogGame, len(parentIDs))
	for _, dlc := range dlcs {
		dlcsByParent[dlc.ParentGameID] = append(dlcsByParent[dlc.ParentGameID], catalogGameFromIGDB(dlc))
	}

	for _, parentID := range parentIDs {
		err := server.store.SaveDLCs(ctx, int64(parentID), dlcsByParent[parentID], fetchedAt)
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
