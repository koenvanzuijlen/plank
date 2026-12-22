package database

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

func TestGameIDsWithGenre(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	rpg := newGenreParams(12, "Role-playing (RPG)")
	games := []CatalogGame{
		{Game: newGameParams(100, "Game A"), Genres: []dbgen.UpsertGenreParams{newGenreParams(31, "Adventure"), rpg}},
		{Game: newGameParams(101, "Game B"), Genres: []dbgen.UpsertGenreParams{rpg}},
	}
	for _, game := range games {
		if err := store.SaveGame(ctx, game); err != nil {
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
			got, err := store.GameIDsWithGenre(ctx, tt.genreIGDBID)
			if err != nil {
				t.Fatalf("GameIDsWithGenre(%d) error = %v", tt.genreIGDBID, err)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("GameIDsWithGenre(%d) = %v, want %v", tt.genreIGDBID, got, tt.want)
			}
		})
	}
}

func TestGenresOfGames(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	// The genres of game 100 are not in name order, so the test fails when the names come back in insertion order.
	games := []CatalogGame{
		{Game: newGameParams(100, "Game A"), Genres: []dbgen.UpsertGenreParams{
			newGenreParams(12, "Role-playing (RPG)"),
			newGenreParams(31, "Adventure"),
		}},
		{Game: newGameParams(101, "Game B"), Genres: []dbgen.UpsertGenreParams{newGenreParams(9, "Puzzle")}},
		{Game: newGameParams(102, "Game C")},
	}
	for _, game := range games {
		if err := store.AddToLibrary(ctx, game, nil, 1, time.Now().UTC()); err != nil {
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
			got, err := store.GenresOfGames(ctx, tt.gameIDs)
			if err != nil {
				t.Fatalf("GenresOfGames(%v) error = %v", tt.gameIDs, err)
			}
			if !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Errorf("GenresOfGames(%v) = %v, want %v", tt.gameIDs, got, tt.want)
			}
		})
	}
}
