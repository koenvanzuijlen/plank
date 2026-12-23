package server

import (
	"context"
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// RefreshCatalogItems fetches the full lists of genres, themes, game modes and platforms from IGDB and saves them in
// the catalog. A failed request saves nothing. Returns an error if an IGDB request fails or the items can't be saved.
func (server *Server) RefreshCatalogItems(ctx context.Context) error {
	started := time.Now()
	fetchedAt := server.now().UTC()

	lists := make(map[string][]igdb.NamedItem)
	endpoints := []string{
		igdb.GenresEndpoint,
		igdb.ThemesEndpoint,
		igdb.GameModesEndpoint,
		igdb.PlatformsEndpoint,
	}
	for _, endpoint := range endpoints {
		items, err := server.igdbClient.NamedItems(ctx, endpoint)
		if err != nil {
			return fmt.Errorf("fetch %s: %w", endpoint, err)
		}
		lists[endpoint] = items
	}

	catalogItems := database.CatalogItems{
		Genres:    catalogItemsFromIGDB(lists[igdb.GenresEndpoint]),
		Themes:    catalogItemsFromIGDB(lists[igdb.ThemesEndpoint]),
		GameModes: catalogItemsFromIGDB(lists[igdb.GameModesEndpoint]),
		Platforms: catalogItemsFromIGDB(lists[igdb.PlatformsEndpoint]),
	}
	err := server.store.SaveCatalogItems(ctx, catalogItems, fetchedAt)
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
