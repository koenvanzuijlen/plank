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
