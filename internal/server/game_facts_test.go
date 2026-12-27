package server

import (
	"reflect"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestGameFacts checks which rows the fact list has, and their order.
func TestGameFacts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		overview database.GameOverview
		want     []gameFact
	}{
		{"none", database.GameOverview{}, []gameFact{}},
		{
			"genres and platforms",
			database.GameOverview{
				Genres:    []dbgen.Genre{{IgdbID: 31, Name: "Adventure"}, {IgdbID: 12, Name: "Role-playing (RPG)"}},
				Platforms: []dbgen.Platform{{Name: "PC (Microsoft Windows)"}},
			},
			[]gameFact{
				{Term: "Genres", Values: []gameFactValue{
					{Text: "Adventure", Href: "/library?genre=31&order=asc&sort=title"},
					{Text: "Role-playing (RPG)", Href: "/library?genre=12&order=asc&sort=title"},
				}},
			},
		},
		{
			"platforms only",
			database.GameOverview{Platforms: []dbgen.Platform{{Name: "Nintendo Switch"}}},
			[]gameFact{},
		},
		{
			"all kinds",
			database.GameOverview{
				Platforms:  []dbgen.Platform{{Name: "PC (Microsoft Windows)"}},
				Genres:     []dbgen.Genre{{IgdbID: 12, Name: "Role-playing (RPG)"}},
				Themes:     []dbgen.Theme{{IgdbID: 1, Name: "Fantasy"}},
				GameModes:  []dbgen.GameMode{{IgdbID: 1, Name: "Single player"}},
				Developers: []dbgen.Company{{IgdbID: 908, Name: "CD Projekt RED"}},
				Publishers: []dbgen.Company{{IgdbID: 1, Name: "WB Games"}},
				Series:     []dbgen.Series{{IgdbID: 1, Name: "The Witcher"}},
				Franchises: []dbgen.Franchise{{IgdbID: 1, Name: "The Witcher"}},
			},
			[]gameFact{
				{Term: "Genres", Values: []gameFactValue{
					{Text: "Role-playing (RPG)", Href: "/library?genre=12&order=asc&sort=title"},
				}},
				{Term: "Themes", Values: []gameFactValue{{Text: "Fantasy"}}},
				{Term: "Game modes", Values: []gameFactValue{{Text: "Single player"}}},
				{Term: "Developers", Values: []gameFactValue{{Text: "CD Projekt RED"}}},
				{Term: "Publishers", Values: []gameFactValue{{Text: "WB Games"}}},
				{Term: "Series", Values: []gameFactValue{{Text: "The Witcher"}}},
				{Term: "Franchises", Values: []gameFactValue{{Text: "The Witcher"}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gameFacts(tt.overview); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("gameFacts() = %v, want %v", got, tt.want)
			}
		})
	}
}
