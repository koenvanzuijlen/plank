package server

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// newCatalogItemsIGDB returns a fake IGDB client with two genres, one theme, one game mode and one platform.
func newCatalogItemsIGDB() *fakeIGDB {
	return &fakeIGDB{namedItems: map[string][]igdb.NamedItem{
		igdb.GenresEndpoint:    {{ID: 12, Name: "Role-playing (RPG)"}, {ID: 31, Name: "Adventure"}},
		igdb.ThemesEndpoint:    {{ID: 1, Name: "Action"}},
		igdb.GameModesEndpoint: {{ID: 1, Name: "Single player"}},
		igdb.PlatformsEndpoint: {{ID: 6, Name: "PC (Microsoft Windows)"}},
	}}
}

// listGenres returns the genres in the catalog of server. It fails the test if ListGenres returns an error.
func listGenres(t *testing.T, server *Server) []dbgen.Genre {
	t.Helper()
	genres, err := server.store.ListGenres(t.Context())
	if err != nil {
		t.Fatalf("ListGenres() failed: %v", err)
	}
	return genres
}

func TestRefreshCatalogItems(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := newCatalogItemsIGDB()
	server.igdbClient = fake
	server.now = func() time.Time { return refreshTime }

	if err := server.RefreshCatalogItems(t.Context()); err != nil {
		t.Fatalf("RefreshCatalogItems() failed: %v", err)
	}

	wantEndpoints := []string{"/genres", "/themes", "/game_modes", "/platforms"}
	if !slices.Equal(fake.namedItemsEndpoints, wantEndpoints) {
		t.Errorf("RefreshCatalogItems() endpoints = %v, want %v", fake.namedItemsEndpoints, wantEndpoints)
	}
	genres := listGenres(t, server)
	var names []string
	for _, genre := range genres {
		names = append(names, genre.Name)
		if !genre.FetchedAt.Equal(refreshTime) {
			t.Errorf("RefreshCatalogItems() FetchedAt of %q = %v, want %v", genre.Name, genre.FetchedAt, refreshTime)
		}
	}
	wantNames := []string{"Adventure", "Role-playing (RPG)"}
	if !slices.Equal(names, wantNames) {
		t.Errorf("RefreshCatalogItems() genres = %v, want %v", names, wantNames)
	}
}

// TestRefreshCatalogItemsKinds checks that each IGDB list goes to the table of its kind. The store has no method that
// lists the themes, game modes or platforms, so the test reads the new names from a game that has one item of each.
func TestRefreshCatalogItemsKinds(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := newTestServer(t)
	server.igdbClient = newCatalogItemsIGDB()

	game := igdb.Game{
		ID:        1942,
		Name:      "The Witcher 3: Wild Hunt",
		Genres:    []igdb.NamedItem{{ID: 12, Name: "Old genre"}},
		Themes:    []igdb.NamedItem{{ID: 1, Name: "Old theme"}},
		GameModes: []igdb.NamedItem{{ID: 1, Name: "Old game mode"}},
		Platforms: []igdb.NamedItem{{ID: 6, Name: "Old platform"}},
	}
	if err := server.store.SaveGame(ctx, catalogGameFromIGDB(game, refreshTime)); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}

	if err := server.RefreshCatalogItems(ctx); err != nil {
		t.Fatalf("RefreshCatalogItems() failed: %v", err)
	}

	details, err := server.store.GetGame(ctx, testUserID, 1942)
	if err != nil {
		t.Fatalf("GetGame() failed: %v", err)
	}
	if len(details.Genres) != 1 || len(details.Themes) != 1 || len(details.GameModes) != 1 || len(details.Platforms) != 1 {
		t.Fatalf("GetGame() = %+v, want one genre, theme, game mode and platform", details)
	}
	tests := []struct {
		kind string
		got  string
		want string
	}{
		{"genre", details.Genres[0].Name, "Role-playing (RPG)"},
		{"theme", details.Themes[0].Name, "Action"},
		{"game mode", details.GameModes[0].Name, "Single player"},
		{"platform", details.Platforms[0].Name, "PC (Microsoft Windows)"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("RefreshCatalogItems() %s = %q, want %q", tt.kind, tt.got, tt.want)
		}
	}
}

// TestRefreshCatalogItemsErrors checks that a failure returns an error, and that a failed IGDB request saves nothing.
func TestRefreshCatalogItemsErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		setup         func(t *testing.T, server *Server, fake *fakeIGDB)
		checkNoGenres bool
	}{
		{
			name: "IGDB fails",
			setup: func(_ *testing.T, _ *Server, fake *fakeIGDB) {
				fake.namedItemsErr = errors.New("down")
			},
			checkNoGenres: true,
		},
		{
			name: "database fails",
			setup: func(_ *testing.T, server *Server, _ *fakeIGDB) {
				_ = server.store.Close()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			fake := newCatalogItemsIGDB()
			server.igdbClient = fake
			tt.setup(t, server, fake)

			if err := server.RefreshCatalogItems(t.Context()); err == nil {
				t.Error("RefreshCatalogItems() error = nil, want an error")
			}
			if tt.checkNoGenres {
				if genres := listGenres(t, server); len(genres) != 0 {
					t.Errorf("RefreshCatalogItems() saved %d genres, want 0", len(genres))
				}
			}
		})
	}
}
