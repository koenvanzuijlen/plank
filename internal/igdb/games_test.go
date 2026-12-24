package igdb

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGameCoverURL(t *testing.T) {
	tests := []struct {
		name         string
		retrievedURL string
		want         string
	}{
		{"empty", "", ""},
		{"filled", "//images.igdb.com/t_thumb/cover.jpg", "https://images.igdb.com/t_cover_big/cover.jpg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := Game{Cover: Cover{URL: tt.retrievedURL}}
			got := game.CoverURL()
			if got != tt.want {
				t.Errorf("CoverURL() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGameReleasedAt(t *testing.T) {
	tests := []struct {
		name         string
		firstRelease int64
		want         time.Time
	}{
		{"unknown", 0, time.Time{}},
		{"known", 1431993600, time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := Game{FirstReleaseDate: tt.firstRelease}
			// The comparison with == also checks that the time is in UTC.
			if got := game.ReleasedAt(); got != tt.want {
				t.Errorf("ReleasedAt() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGameReleaseYear(t *testing.T) {
	tests := []struct {
		name         string
		firstRelease int64
		want         int
	}{
		{"unknown", 0, 0},
		{"known", 915148800, 1999},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := Game{FirstReleaseDate: tt.firstRelease}
			got := game.ReleaseYear()
			if got != tt.want {
				t.Errorf("ReleaseYear() = %v, want %v", got, tt.want)
			}
		})
	}
}

// readSearchFixture returns the IGDB text search response for "witcher".
func readSearchFixture(t *testing.T) []byte {
	t.Helper()
	search, err := os.ReadFile("testdata/games_search.json")
	if err != nil {
		t.Fatalf("os.ReadFile() failed: %v", err)
	}
	return search
}

// gameIDs returns the IGDB IDs of games, in order.
func gameIDs(games []Game) []int64 {
	ids := make([]int64, len(games))
	for i, g := range games {
		ids[i] = g.ID
	}
	return ids
}

func TestSearchGames(t *testing.T) {
	search := readSearchFixture(t)
	var requests int
	var body string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests++
		body = string(b)
		_, _ = w.Write(search)
	})

	games, err := client.SearchGames(t.Context(), "witcher")
	if err != nil {
		t.Fatalf("SearchGames() failed: %v", err)
	}

	if requests != 1 {
		t.Errorf("SearchGames() requests = %v, want %v", requests, 1)
	}
	for _, want := range []string{
		`search "witcher"`, "platforms != null", "game_type = (0,4,8,9,10,11,12)", "limit 500", "total_rating_count",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SearchGames() request body = %v, want it to contain %q", body, want)
		}
	}
	// IGDB answers 406 for a request with both search and sort. The search never saves a game, so it needs no genres.
	for _, notWant := range []string{"sort", "genres"} {
		if strings.Contains(body, notWant) {
			t.Errorf("SearchGames() request body = %v, want it not to contain %q", body, notWant)
		}
	}

	// Rated games come first, most rated first. Unrated games follow in the order of the text search.
	wantIDs := []int64{
		1942, 478, 80, 20275, 20740, 107300, 19474, 27832, 8765, 9689, 137125, 16209, 387351, 22319, 23473,
		194662, 220277, 198179, 187249, 128295, 80342, 357524, 44549, 372654,
	}
	if got := gameIDs(games); !slices.Equal(got, wantIDs) {
		t.Errorf("SearchGames() IDs = %v, want %v", got, wantIDs)
	}

	const wantName = "The Witcher 3: Wild Hunt"
	i := slices.IndexFunc(games, func(g Game) bool { return g.Name == wantName })
	if i == -1 {
		t.Fatalf("SearchGames() = %v, want it to contain %q", games, wantName)
	}
	if games[i].Cover.URL == "" {
		t.Errorf("SearchGames() %q cover URL = %v, want it to be non-empty", wantName, games[i].Cover.URL)
	}
}

func TestSearchGamesEscapes(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"quotes", `say "hi"`, `search "say \"hi\"";`},
		{"backslash", `\`, `search "\\";`},
		{"backslash before a quote", `\"`, `search "\\\"";`},
		{"no special characters", `witcher`, `search "witcher";`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body string
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				body = string(b)
				_, _ = w.Write([]byte(`[]`))
			})

			if _, err := client.SearchGames(t.Context(), tt.query); err != nil {
				t.Fatalf("SearchGames(%v) failed: %v", tt.query, err)
			}

			if !strings.Contains(body, tt.want) {
				t.Errorf("SearchGames(%v) request body = %v, want it to contain %v", tt.query, body, tt.want)
			}
		})
	}
}

func TestSearchGamesQueryError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	if _, err := client.SearchGames(t.Context(), "witcher"); err == nil {
		t.Error("SearchGames() error = nil, want an error")
	}
}

func TestGameByID(t *testing.T) {
	gameByIDResponseFixture, err := os.ReadFile("testdata/game_by_id.json")
	if err != nil {
		t.Fatalf("os.ReadFile() failed: %v", err)
	}
	var gotBody string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write(gameByIDResponseFixture)
	})

	game, err := client.GameByID(t.Context(), 1942)
	if err != nil {
		t.Fatalf("GameByID() failed: %v", err)
	}
	for _, want := range []string{
		"where id = 1942", "genres.name", "themes.name", "game_modes.name", "involved_companies.company.name",
		"involved_companies.developer", "involved_companies.publisher", "collections.name", "franchises.name",
		"release_dates.platform", "release_dates.date", "release_dates.date_format.format", "release_dates.status.name",
	} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("GameByID() request body = %v, want it to contain %q", gotBody, want)
		}
	}
	if game.Name != "The Witcher 3: Wild Hunt" {
		t.Errorf("GameByID() = %v, want %v", game.Name, "The Witcher 3: Wild Hunt")
	}
	if game.Cover.URL == "" {
		t.Errorf("GameByID() cover URL = %v, want it to be non-empty", game.Cover.URL)
	}
	if !slices.Contains(game.Platforms, NamedItem{ID: 6, Name: "PC (Microsoft Windows)"}) {
		t.Errorf("GameByID() platforms = %v, want it to contain %v", game.Platforms, NamedItem{ID: 6, Name: "PC (Microsoft Windows)"})
	}
	if !slices.Contains(game.Genres, NamedItem{ID: 12, Name: "Role-playing (RPG)"}) {
		t.Errorf("GameByID() genres = %v, want it to contain %v", game.Genres, NamedItem{ID: 12, Name: "Role-playing (RPG)"})
	}
	if !slices.Contains(game.Themes, NamedItem{ID: 17, Name: "Fantasy"}) {
		t.Errorf("GameByID() themes = %v, want it to contain %v", game.Themes, NamedItem{ID: 17, Name: "Fantasy"})
	}
	wantModes := []NamedItem{{ID: 1, Name: "Single player"}}
	if !slices.Equal(game.GameModes, wantModes) {
		t.Errorf("GameByID() game modes = %v, want %v", game.GameModes, wantModes)
	}
	if len(game.InvolvedCompanies) != 7 {
		t.Errorf("GameByID() involved companies = %d, want %d", len(game.InvolvedCompanies), 7)
	}
	wantCompany := InvolvedCompany{Company: NamedItem{ID: 908, Name: "CD Projekt RED"}, Developer: true}
	if !slices.Contains(game.InvolvedCompanies, wantCompany) {
		t.Errorf("GameByID() involved companies = %v, want it to contain %v", game.InvolvedCompanies, wantCompany)
	}
	wantSeries := []NamedItem{{ID: 62, Name: "The Witcher"}}
	if !slices.Equal(game.Series, wantSeries) {
		t.Errorf("GameByID() series = %v, want %v", game.Series, wantSeries)
	}
	wantFranchises := []NamedItem{{ID: 452, Name: "The Witcher"}}
	if !slices.Equal(game.Franchises, wantFranchises) {
		t.Errorf("GameByID() franchises = %v, want %v", game.Franchises, wantFranchises)
	}
	if len(game.ReleaseDates) != 6 {
		t.Errorf("GameByID() release dates = %d, want %d", len(game.ReleaseDates), 6)
	}
	wantRelease := releaseDate(6, 1431993600, "YYYYMMDD", "Full Release")
	if !slices.Contains(game.ReleaseDates, wantRelease) {
		t.Errorf("GameByID() release dates = %v, want it to contain %v", game.ReleaseDates, wantRelease)
	}
}

func TestGameByIDEmpty(t *testing.T) {
	emptyResponseFixture, err := os.ReadFile("testdata/empty.json")
	if err != nil {
		t.Fatalf("os.ReadFile() failed: %v", err)
	}
	var gotBody string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write(emptyResponseFixture)
	})

	_, err = client.GameByID(t.Context(), 1942)
	if !errors.Is(err, ErrGameNotFound) {
		t.Errorf("GameByID() error = %v, want %v", err, ErrGameNotFound)
	}
	if !strings.Contains(gotBody, "where id = 1942") {
		t.Errorf("GameByID() request body = %v, want it to contain %q", gotBody, "where id = 1942")
	}
}

func TestDLCs(t *testing.T) {
	client, bodies := newRecordingClient(t, readFixture(t, "dlcs.json"))

	dlcs, err := client.DLCs(t.Context(), []int64{1942, 1000})
	if err != nil {
		t.Fatalf("DLCs() failed: %v", err)
	}
	if len(*bodies) != 1 {
		t.Fatalf("DLCs() requests = %v, want %v", len(*bodies), 1)
	}
	body := (*bodies)[0]
	for _, want := range []string{"where parent_game = (1942,1000)", "game_type = (1,2,6)", "sort id asc", "offset 0"} {
		if !strings.Contains(body, want) {
			t.Errorf("DLCs() request body = %v, want it to contain %q", body, want)
		}
	}
	if len(dlcs) != 8 {
		t.Fatalf("DLCs() returned %d DLCs, want %d", len(dlcs), 8)
	}
	const wantName = "The Witcher 3: Wild Hunt - Blood and Wine"
	i := slices.IndexFunc(dlcs, func(g Game) bool { return g.Name == wantName })
	if i == -1 {
		t.Fatalf("DLCs() = %v, want it to contain %q", dlcs, wantName)
	}
	if dlcs[i].ParentGameID != 1942 {
		t.Errorf("DLCs() %q ParentGameID = %v, want %v", wantName, dlcs[i].ParentGameID, 1942)
	}
}

func TestDLCsEmpty(t *testing.T) {
	tests := []struct {
		name         string
		parentIDs    []int64
		wantRequests int
	}{
		{"game without DLC", []int64{1942}, 1},
		{"no games", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, bodies := newRecordingClient(t, readFixture(t, "empty.json"))

			dlcs, err := client.DLCs(t.Context(), tt.parentIDs)
			if err != nil {
				t.Fatalf("DLCs() failed: %v", err)
			}
			if len(dlcs) != 0 {
				t.Errorf("DLCs() returned %d DLCs, want 0", len(dlcs))
			}
			if len(*bodies) != tt.wantRequests {
				t.Errorf("DLCs() requests = %v, want %v", len(*bodies), tt.wantRequests)
			}
		})
	}
}

// readFixture returns the content of the file name in testdata.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("os.ReadFile() failed: %v", err)
	}
	return b
}

// newRecordingClient returns a Client whose IGDB API endpoint answers each request with the next element of
// responses, and the last element after that. The returned slice pointer holds the body of each request, in order.
func newRecordingClient(t *testing.T, responses ...[]byte) (*Client, *[]string) {
	t.Helper()
	var bodies []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		_, _ = w.Write(responses[min(len(bodies), len(responses))-1])
	})
	return client, &bodies
}

// numbers returns the integers 1 to n, in order.
func numbers(n int) []int64 {
	ids := make([]int64, n)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	return ids
}

func TestGamesByIDs(t *testing.T) {
	tests := []struct {
		name         string
		ids          []int64
		response     string
		wantRequests int
		wantLastBody []string
		wantGames    int
	}{
		{"one request", []int64{1942, 13166}, "game_by_id.json", 1, []string{"where id = (1942,13166)", "limit 500;"}, 1},
		{"no IDs", nil, "game_by_id.json", 0, nil, 0},
		{"two requests", numbers(501), "empty.json", 2, []string{"where id = (501)"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, bodies := newRecordingClient(t, readFixture(t, tt.response))

			games, err := client.GamesByIDs(t.Context(), tt.ids)
			if err != nil {
				t.Fatalf("GamesByIDs() failed: %v", err)
			}
			if len(*bodies) != tt.wantRequests {
				t.Fatalf("GamesByIDs() requests = %v, want %v", len(*bodies), tt.wantRequests)
			}
			for _, want := range tt.wantLastBody {
				last := (*bodies)[len(*bodies)-1]
				if !strings.Contains(last, want) {
					t.Errorf("GamesByIDs() last request body = %v, want it to contain %q", last, want)
				}
			}
			if len(games) != tt.wantGames {
				t.Errorf("GamesByIDs() returned %d games, want %d", len(games), tt.wantGames)
			}
		})
	}
}

func TestGamesByIDsError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	if _, err := client.GamesByIDs(t.Context(), []int64{1942}); err == nil {
		t.Error("GamesByIDs() error = nil, want an error")
	}
}

func TestDLCsPages(t *testing.T) {
	fullPage := make([]Game, 500)
	for i := range fullPage {
		fullPage[i] = Game{ID: int64(i + 1), ParentGameID: 1942}
	}
	first, err := json.Marshal(fullPage)
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}
	client, bodies := newRecordingClient(t, first, []byte("[]"))

	dlcs, err := client.DLCs(t.Context(), []int64{1942})
	if err != nil {
		t.Fatalf("DLCs() failed: %v", err)
	}
	if len(*bodies) != 2 {
		t.Fatalf("DLCs() requests = %v, want %v", len(*bodies), 2)
	}
	if !strings.Contains((*bodies)[1], "offset 500") {
		t.Errorf("DLCs() second request body = %v, want it to contain %q", (*bodies)[1], "offset 500")
	}
	if len(dlcs) != 500 {
		t.Errorf("DLCs() returned %d DLCs, want %d", len(dlcs), 500)
	}
}

// TestDLCsManyParents checks that the result has the DLC of every request when the parents do not fit in one request.
func TestDLCsManyParents(t *testing.T) {
	client, bodies := newRecordingClient(t,
		[]byte(`[{"id":1,"parent_game":1}]`),
		[]byte(`[{"id":2,"parent_game":501}]`),
	)

	dlcs, err := client.DLCs(t.Context(), numbers(501))
	if err != nil {
		t.Fatalf("DLCs() failed: %v", err)
	}
	if len(*bodies) != 2 {
		t.Fatalf("DLCs() requests = %v, want %v", len(*bodies), 2)
	}
	if !strings.Contains((*bodies)[1], "where parent_game = (501)") {
		t.Errorf("DLCs() second request body = %v, want it to contain %q", (*bodies)[1], "where parent_game = (501)")
	}
	if got, want := gameIDs(dlcs), []int64{1, 2}; !slices.Equal(got, want) {
		t.Errorf("DLCs() IDs = %v, want %v", got, want)
	}
}

func TestDLCsError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	if _, err := client.DLCs(t.Context(), []int64{1942}); err == nil {
		t.Error("DLCs() error = nil, want an error")
	}
}
