package database

import (
	"slices"
	"testing"
	"time"
)

// setupExport extends setupLibraryDLCs with two playthroughs of game 100, a wishlisted game 500 for user 1, and a
// library game 600 for user 2.
func setupExport(t *testing.T, store *Store) {
	t.Helper()
	ctx := t.Context()
	// User 2 adds game 300 first, so the user game IDs of user 1 differ from the game IDs.
	if _, err := store.db.ExecContext(ctx, "INSERT INTO users(id, username, password_hash) VALUES (2, 'other', '!')"); err != nil {
		t.Fatalf("insert user failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, 2, newCatalogGame(300, "Test Game"), nil, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary(300, user 2) failed: %v", err)
	}
	setupLibraryDLCs(t, store)

	pc := int64(6)
	if _, err := store.StartPlaythrough(ctx, 1, 100, &pc, nil, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("StartPlaythrough(platform) failed: %v", err)
	}
	second := "Second"
	if _, err := store.StartPlaythrough(ctx, 1, 100, nil, &second, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("StartPlaythrough(name) failed: %v", err)
	}

	if err := store.AddToWishlist(ctx, 1, newCatalogGame(500, "Wish Game"), time.Now().UTC()); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}

	otherUserGame := newCatalogGame(600, "Other User Game", newCatalogPlatform(6, "PC"))
	if err := store.AddToLibrary(ctx, 2, otherUserGame, &pc, time.Now().UTC()); err != nil {
		t.Fatalf("AddToLibrary(600) failed: %v", err)
	}
}

// exportIGDBIDs returns the IGDB IDs of games, in order.
func exportIGDBIDs(games []ExportGame) []int64 {
	ids := make([]int64, 0, len(games))
	for _, g := range games {
		ids = append(ids, g.Game.IgdbID)
	}
	return ids
}

// findExportGame returns the game with the given IGDB ID from games, failing the test if it is missing.
func findExportGame(t *testing.T, games []ExportGame, igdbID int64) ExportGame {
	t.Helper()
	i := slices.IndexFunc(games, func(g ExportGame) bool { return g.Game.IgdbID == igdbID })
	if i == -1 {
		t.Fatalf("game %d not found in export", igdbID)
	}
	return games[i]
}

func TestGetExportDataLists(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupExport(t, store)

	data, err := store.GetExportData(t.Context(), 1)
	if err != nil {
		t.Fatalf("GetExportData() failed: %v", err)
	}

	if got, want := exportIGDBIDs(data.Library), []int64{201, 202, 100, 300}; !slices.Equal(got, want) {
		t.Errorf("GetExportData() library IGDB IDs = %v, want %v", got, want)
	}
	if got, want := exportIGDBIDs(data.Wishlist), []int64{500}; !slices.Equal(got, want) {
		t.Errorf("GetExportData() wishlist IGDB IDs = %v, want %v", got, want)
	}
	if slices.Contains(exportIGDBIDs(data.Library), 600) || slices.Contains(exportIGDBIDs(data.Wishlist), 600) {
		t.Errorf("GetExportData() contains game 600 of user 2, want it missing")
	}
}

func TestGetExportDataCopies(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupExport(t, store)

	data, err := store.GetExportData(t.Context(), 1)
	if err != nil {
		t.Fatalf("GetExportData() failed: %v", err)
	}

	tests := []struct {
		igdbID int64
		want   map[int64][]int64
	}{
		{100, map[int64][]int64{6: {201}, 48: {}}},
		{300, map[int64][]int64{6: {}}},
		{201, map[int64][]int64{}},
		{202, map[int64][]int64{}},
	}
	for _, tt := range tests {
		game := findExportGame(t, data.Library, tt.igdbID)
		got := make(map[int64][]int64)
		for _, c := range game.Copies {
			dlcIDs := []int64{}
			for _, d := range c.OwnedDLC {
				dlcIDs = append(dlcIDs, d.IgdbID)
			}
			got[c.Platform.IgdbID] = dlcIDs
		}
		if len(got) != len(tt.want) {
			t.Errorf("GetExportData() game %d copies = %v, want %v", tt.igdbID, got, tt.want)
			continue
		}
		for platformID, wantDLC := range tt.want {
			if gotDLC, ok := got[platformID]; !ok || !slices.Equal(gotDLC, wantDLC) {
				t.Errorf("GetExportData() game %d platform %d owned DLC IDs = %v, want %v", tt.igdbID, platformID, gotDLC, wantDLC)
			}
		}
	}
}

func TestGetExportDataPlaythroughs(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	setupExport(t, store)

	data, err := store.GetExportData(t.Context(), 1)
	if err != nil {
		t.Fatalf("GetExportData() failed: %v", err)
	}

	game := findExportGame(t, data.Library, 100)
	if len(game.Playthroughs) != 2 {
		t.Fatalf("len(GetExportData() game 100 playthroughs) = %d, want 2", len(game.Playthroughs))
	}

	wants := []struct {
		startedAt time.Time
		name      any
		platform  any
	}{
		{time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), "Second", nil},
		{time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), nil, int64(6)},
	}
	for i, want := range wants {
		got := game.Playthroughs[i]
		if got.Playthrough.StartedAt == nil || !got.Playthrough.StartedAt.Equal(want.startedAt) {
			t.Errorf("GetExportData() playthrough %d StartedAt = %v, want %v", i, derefOrNil(got.Playthrough.StartedAt), want.startedAt)
		}
		if gotName := derefOrNil(got.Playthrough.Name); gotName != want.name {
			t.Errorf("GetExportData() playthrough %d Name = %v, want %v", i, gotName, want.name)
		}
		if gotPlatform := derefOrNil(got.PlatformIgdbID); gotPlatform != want.platform {
			t.Errorf("GetExportData() playthrough %d platform IGDB ID = %v, want %v", i, gotPlatform, want.platform)
		}
	}

	if got := findExportGame(t, data.Library, 300).Playthroughs; len(got) != 0 {
		t.Errorf("len(GetExportData() game 300 playthroughs) = %d, want 0", len(got))
	}
}

// TestGetExportDataGameLists checks that the export holds the lists of the user sorted by name, with the games of each
// list sorted by title and their dates, and without the lists of other users.
func TestGetExportDataGameLists(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()
	t1 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)

	anna, err := store.CreateUser(ctx, "anna", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser() failed: %v", err)
	}
	rpgs := createGameList(t, store, 1, "RPGs")
	if err := store.AddToGameList(ctx, 1, rpgs.ID, newCatalogGame(200, "B"), t1); err != nil {
		t.Fatalf("AddToGameList(200) failed: %v", err)
	}
	if err := store.AddToGameList(ctx, 1, rpgs.ID, newCatalogGame(100, "A"), t2); err != nil {
		t.Fatalf("AddToGameList(100) failed: %v", err)
	}
	createGameList(t, store, 1, "co-op")
	mine := createGameList(t, store, anna.ID, "Mine")
	if err := store.AddToGameList(ctx, anna.ID, mine.ID, newCatalogGame(300, "C"), t1); err != nil {
		t.Fatalf("AddToGameList(300) failed: %v", err)
	}

	data, err := store.GetExportData(ctx, 1)
	if err != nil {
		t.Fatalf("GetExportData() failed: %v", err)
	}
	if len(data.Lists) != 2 {
		t.Fatalf("len(GetExportData() lists) = %d, want 2", len(data.Lists))
	}

	wants := []struct {
		name    string
		igdbIDs []int64
		addedAt []time.Time
	}{
		{"co-op", []int64{}, []time.Time{}},
		{"RPGs", []int64{100, 200}, []time.Time{t2, t1}},
	}
	for i, want := range wants {
		got := data.Lists[i]
		if got.List.Name != want.name {
			t.Errorf("GetExportData() list %d name = %q, want %q", i, got.List.Name, want.name)
		}
		ids := make([]int64, 0, len(got.Games))
		dates := make([]time.Time, 0, len(got.Games))
		for _, item := range got.Games {
			ids = append(ids, item.Game.IgdbID)
			dates = append(dates, item.AddedAt)
		}
		if !slices.Equal(ids, want.igdbIDs) {
			t.Errorf("GetExportData() list %d IGDB IDs = %v, want %v", i, ids, want.igdbIDs)
		}
		if !slices.EqualFunc(dates, want.addedAt, time.Time.Equal) {
			t.Errorf("GetExportData() list %d added at = %v, want %v", i, dates, want.addedAt)
		}
	}
}

// exportTitles returns the titles of games, in order.
func exportTitles(games []ExportGame) []string {
	titles := make([]string, 0, len(games))
	for _, g := range games {
		titles = append(titles, g.Game.Title)
	}
	return titles
}

// TestListExportData checks that each user gets the own library, wishlist and lists, and that the users are sorted by
// username.
func TestListExportData(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	ctx := t.Context()
	now := time.Now().UTC()

	koen, err := store.CompleteSetup(ctx, "koen", "hash")
	if err != nil {
		t.Fatalf("CompleteSetup() failed: %v", err)
	}
	anna, err := store.CreateUser(ctx, "anna", "hash", UserRoleUser)
	if err != nil {
		t.Fatalf("CreateUser() failed: %v", err)
	}
	if err := store.AddToLibrary(ctx, koen.ID, newCatalogGame(100, "Koen Game"), nil, now); err != nil {
		t.Fatalf("AddToLibrary() failed: %v", err)
	}
	if err := store.AddToWishlist(ctx, anna.ID, newCatalogGame(200, "Anna Game"), now); err != nil {
		t.Fatalf("AddToWishlist() failed: %v", err)
	}
	createGameList(t, store, anna.ID, "Mine")

	got, err := store.ListExportData(ctx)
	if err != nil {
		t.Fatalf("ListExportData() failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(ListExportData()) = %d, want %d", len(got), 2)
	}

	wants := []struct {
		username string
		library  []string
		wishlist []string
		lists    []string
	}{
		{"anna", []string{}, []string{"Anna Game"}, []string{"Mine"}},
		{"koen", []string{"Koen Game"}, []string{}, []string{}},
	}
	for i, want := range wants {
		if got[i].User.Username != want.username {
			t.Errorf("ListExportData()[%d] username = %q, want %q", i, got[i].User.Username, want.username)
		}
		if titles := exportTitles(got[i].Data.Library); !slices.Equal(titles, want.library) {
			t.Errorf("ListExportData()[%d] library titles = %v, want %v", i, titles, want.library)
		}
		if titles := exportTitles(got[i].Data.Wishlist); !slices.Equal(titles, want.wishlist) {
			t.Errorf("ListExportData()[%d] wishlist titles = %v, want %v", i, titles, want.wishlist)
		}
		names := make([]string, 0, len(got[i].Data.Lists))
		for _, list := range got[i].Data.Lists {
			names = append(names, list.List.Name)
		}
		if !slices.Equal(names, want.lists) {
			t.Errorf("ListExportData()[%d] list names = %v, want %v", i, names, want.lists)
		}
	}
}
