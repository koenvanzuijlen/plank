package database

import (
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// catalogItemNames returns the names of the rows of the catalog table table, by IGDB ID. table is a table name that
// the test writes as a literal.
func catalogItemNames(t *testing.T, store *Store, table string) []string {
	t.Helper()
	rows, err := store.db.QueryContext(t.Context(), "SELECT name FROM "+table+" ORDER BY igdb_id")
	if err != nil {
		t.Fatalf("select %s failed: %v", table, err)
	}
	defer func() { _ = rows.Close() }()

	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan %s failed: %v", table, err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read %s failed: %v", table, err)
	}
	return names
}

func TestSaveCatalogItems(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	items := CatalogItems{
		Genres:    []CatalogItem{{IGDBID: 31, Name: "Adventure"}, {IGDBID: 12, Name: "Role-playing (RPG)"}},
		Themes:    []CatalogItem{{IGDBID: 1, Name: "Action"}},
		GameModes: []CatalogItem{{IGDBID: 1, Name: "Single player"}},
		Platforms: []CatalogItem{{IGDBID: 48, Name: "PlayStation 4"}, {IGDBID: 6, Name: "PC (Microsoft Windows)"}},
	}
	if err := store.SaveCatalogItems(t.Context(), items, time.Now().UTC()); err != nil {
		t.Fatalf("SaveCatalogItems() failed: %v", err)
	}

	tests := []struct {
		table string
		want  []string
	}{
		{"genres", []string{"Role-playing (RPG)", "Adventure"}},
		{"themes", []string{"Action"}},
		{"game_modes", []string{"Single player"}},
		{"platforms", []string{"PC (Microsoft Windows)", "PlayStation 4"}},
	}
	for _, tt := range tests {
		t.Run(tt.table, func(t *testing.T) {
			if got := catalogItemNames(t, store, tt.table); !slices.Equal(got, tt.want) {
				t.Errorf("%s names = %v, want %v", tt.table, got, tt.want)
			}
		})
	}
}

func TestSaveCatalogItemsTwice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		first  []CatalogItem
		second []CatalogItem
		want   []string
	}{
		{
			"renamed by IGDB",
			[]CatalogItem{{IGDBID: 12, Name: "RPG"}},
			[]CatalogItem{{IGDBID: 12, Name: "Role-playing (RPG)"}},
			[]string{"Role-playing (RPG)"},
		},
		{
			"left out by IGDB",
			[]CatalogItem{{IGDBID: 12, Name: "Role-playing (RPG)"}, {IGDBID: 31, Name: "Adventure"}},
			[]CatalogItem{{IGDBID: 31, Name: "Adventure"}},
			[]string{"Role-playing (RPG)", "Adventure"},
		},
		{
			"same list",
			[]CatalogItem{{IGDBID: 31, Name: "Adventure"}},
			[]CatalogItem{{IGDBID: 31, Name: "Adventure"}},
			[]string{"Adventure"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := newTestStore(t)

			if err := store.SaveCatalogItems(ctx, CatalogItems{Genres: tt.first}, time.Now().UTC()); err != nil {
				t.Fatalf("SaveCatalogItems() first call failed: %v", err)
			}
			if err := store.SaveCatalogItems(ctx, CatalogItems{Genres: tt.second}, time.Now().UTC()); err != nil {
				t.Fatalf("SaveCatalogItems() second call failed: %v", err)
			}

			if got := catalogItemNames(t, store, "genres"); !slices.Equal(got, tt.want) {
				t.Errorf("genres names = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSaveCatalogItemsKeepsGameLinks(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	game := CatalogGame{
		Game:   newGameParams(100, "Test Game"),
		Genres: []dbgen.UpsertGenreParams{newGenreParams(12, "RPG")},
	}
	if err := store.SaveGame(ctx, game); err != nil {
		t.Fatalf("SaveGame() failed: %v", err)
	}
	items := CatalogItems{Genres: []CatalogItem{{IGDBID: 12, Name: "Role-playing (RPG)"}}}
	if err := store.SaveCatalogItems(ctx, items, time.Now().UTC()); err != nil {
		t.Fatalf("SaveCatalogItems() failed: %v", err)
	}

	got := itemNames(getGame(t, store, 100).Genres, func(g dbgen.Genre) string { return g.Name })
	want := []string{"Role-playing (RPG)"}
	if !slices.Equal(got, want) {
		t.Errorf("Genres = %v, want %v", got, want)
	}
}

func TestSaveCatalogItemsEmpty(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)

	if err := store.SaveCatalogItems(t.Context(), CatalogItems{}, time.Now().UTC()); err != nil {
		t.Fatalf("SaveCatalogItems() = %v, want nil", err)
	}
	if got := catalogItemNames(t, store, "genres"); len(got) != 0 {
		t.Errorf("genres names = %v, want []", got)
	}
}

func TestListGenres(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	games := []CatalogGame{
		{
			Game: newGameParams(100, "First Game"),
			Genres: []dbgen.UpsertGenreParams{
				newGenreParams(31, "Adventure"),
				newGenreParams(12, "Role-playing (RPG)"),
			},
		},
		{
			Game:   newGameParams(101, "Second Game"),
			Genres: []dbgen.UpsertGenreParams{newGenreParams(12, "Role-playing (RPG)")},
		},
	}
	for _, game := range games {
		if err := store.SaveGame(ctx, game); err != nil {
			t.Fatalf("SaveGame() failed: %v", err)
		}
	}

	genres, err := store.ListGenres(ctx)
	if err != nil {
		t.Fatalf("ListGenres() failed: %v", err)
	}
	got := itemNames(genres, func(g dbgen.Genre) string { return g.Name })
	want := []string{"Adventure", "Role-playing (RPG)"}
	if !slices.Equal(got, want) {
		t.Errorf("ListGenres() = %v, want %v", got, want)
	}
}
