package igdb

import (
	"context"
	"fmt"
)

// ItemLists holds the full IGDB lists of genres, themes, game modes and platforms.
type ItemLists struct {
	Genres    []NamedItem
	Themes    []NamedItem
	GameModes []NamedItem
	Platforms []NamedItem
}

// ItemLists fetches the full lists of genres, themes, game modes and platforms, one after another. Returns an error if
// a request fails.
func (c *Client) ItemLists(ctx context.Context) (ItemLists, error) {
	var lists ItemLists
	requests := []struct {
		endpoint string
		items    *[]NamedItem
	}{
		{endpoint: "/genres", items: &lists.Genres},
		{endpoint: "/themes", items: &lists.Themes},
		{endpoint: "/game_modes", items: &lists.GameModes},
		{endpoint: "/platforms", items: &lists.Platforms},
	}

	for _, request := range requests {
		items, err := queryAll[NamedItem](ctx, c, request.endpoint, "fields name;")
		if err != nil {
			return ItemLists{}, fmt.Errorf("query %s: %w", request.endpoint, err)
		}
		*request.items = items
	}
	return lists, nil
}
