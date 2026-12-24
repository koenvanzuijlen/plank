package database

import (
	"maps"
	"slices"
	"testing"
	"time"
)

func TestListGameIDsWithGenre(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	rpg := CatalogItem{IGDBID: 12, Name: "Role-playing (RPG)"}
	games := []CatalogGame{
		{IGDBID: 100, Title: "Game A", Genres: []CatalogItem{{IGDBID: 31, Name: "Adventure"}, rpg}},
		{IGDBID: 101, Title: "Game B", Genres: []CatalogItem{rpg}},
	}
	for _, game := range games {
		if err := store.SaveGame(ctx, game, time.Now().UTC()); err != nil {
			t.Fatalf("SaveGame() failed: %v", err)
		}
	}
	gameA := getGame(t, store, 100).Game.ID
	gameB := getGame(t, store, 101).Game.ID

	tests := []struct {
		name        string
		genreIGDBID int64
		want        map[int64]bool
	}{
		{"two games", 12, map[int64]bool{gameA: true, gameB: true}},
		{"one game", 31, map[int64]bool{gameA: true}},
		{"unknown genre", 99, map[int64]bool{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.ListGameIDsWithGenre(ctx, tt.genreIGDBID)
			if err != nil {
				t.Fatalf("ListGameIDsWithGenre(%d) error = %v", tt.genreIGDBID, err)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("ListGameIDsWithGenre(%d) = %v, want %v", tt.genreIGDBID, got, tt.want)
			}
		})
	}
}

func TestListGenresOfGames(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	// The genres of game 100 are not in name order, so the test fails when the names come back in insertion order.
	games := []CatalogGame{
		{IGDBID: 100, Title: "Game A", Genres: []CatalogItem{
			{IGDBID: 12, Name: "Role-playing (RPG)"},
			{IGDBID: 31, Name: "Adventure"},
		}},
		{IGDBID: 101, Title: "Game B", Genres: []CatalogItem{{IGDBID: 9, Name: "Puzzle"}}},
		{IGDBID: 102, Title: "Game C"},
	}
	for _, game := range games {
		if err := store.AddToLibrary(ctx, 1, game, nil, time.Now().UTC()); err != nil {
			t.Fatalf("AddToLibrary() failed: %v", err)
		}
	}
	gameA := getGame(t, store, 100).Game.ID
	gameB := getGame(t, store, 101).Game.ID
	gameC := getGame(t, store, 102).Game.ID

	tests := []struct {
		name    string
		gameIDs []int64
		want    map[int64][]string
	}{
		{
			"several games",
			[]int64{gameA, gameB, gameC},
			map[int64][]string{gameA: {"Adventure", "Role-playing (RPG)"}, gameB: {"Puzzle"}},
		},
		{"one of the games", []int64{gameB}, map[int64][]string{gameB: {"Puzzle"}}},
		{"no IDs", nil, map[int64][]string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.ListGenresOfGames(ctx, tt.gameIDs)
			if err != nil {
				t.Fatalf("ListGenresOfGames(%v) error = %v", tt.gameIDs, err)
			}
			if !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Errorf("ListGenresOfGames(%v) = %v, want %v", tt.gameIDs, got, tt.want)
			}
		})
	}
}
