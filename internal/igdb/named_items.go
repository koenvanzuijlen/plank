package igdb

import (
	"context"
	"fmt"
)

// The endpoints of the IGDB lists that NamedItems fetches.
const (
	GenresEndpoint    = "/genres"
	ThemesEndpoint    = "/themes"
	GameModesEndpoint = "/game_modes"
	PlatformsEndpoint = "/platforms"
)

// NamedItems returns every item of the IGDB endpoint endpoint, such as GenresEndpoint, with its ID and name. It pages
// through the items in pages of batchSize, sorted by ID. Returns an error if a request fails.
func (c *Client) NamedItems(ctx context.Context, endpoint string) ([]NamedItem, error) {
	items, err := queryAll[NamedItem](ctx, c, endpoint, "fields name;")
	if err != nil {
		return nil, fmt.Errorf("query %s: %w", endpoint, err)
	}
	return items, nil
}
