package server

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// RefreshCatalogItems fetches the full lists of genres, themes, game modes and platforms from IGDB and saves them in
// the catalog. A failed request saves nothing. Returns an error if an IGDB request fails or the items can't be saved.
func (server *Server) RefreshCatalogItems(ctx context.Context) error {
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
