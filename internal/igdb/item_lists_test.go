package igdb

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestItemLists checks that each list holds the items of its own endpoint.
func TestItemLists(t *testing.T) {
	responses := map[string]string{
		"/genres":     `[{"id":12,"name":"Role-playing (RPG)"}]`,
		"/themes":     `[{"id":17,"name":"Fantasy"}]`,
		"/game_modes": `[{"id":1,"name":"Single player"}]`,
		"/platforms":  `[{"id":6,"name":"PC (Microsoft Windows)"}]`,
	}
	var paths, bodies []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		paths = append(paths, r.URL.Path)
		bodies = append(bodies, string(b))
		_, _ = w.Write([]byte(responses[r.URL.Path]))
	})

	lists, err := client.ItemLists(t.Context())
	if err != nil {
		t.Fatalf("ItemLists() failed: %v", err)
	}

	wantPaths := []string{"/genres", "/themes", "/game_modes", "/platforms"}
	if !slices.Equal(paths, wantPaths) {
		t.Errorf("ItemLists() request paths = %v, want %v", paths, wantPaths)
	}
	for _, body := range bodies {
		for _, want := range []string{"fields name;", "sort id asc;", "limit 500;", "offset 0;"} {
			if !strings.Contains(body, want) {
				t.Errorf("ItemLists() request body = %v, want it to contain %q", body, want)
			}
		}
	}

	tests := []struct {
		list string
		got  []NamedItem
		want []NamedItem
	}{
		{"Genres", lists.Genres, []NamedItem{{ID: 12, Name: "Role-playing (RPG)"}}},
		{"Themes", lists.Themes, []NamedItem{{ID: 17, Name: "Fantasy"}}},
		{"GameModes", lists.GameModes, []NamedItem{{ID: 1, Name: "Single player"}}},
		{"Platforms", lists.Platforms, []NamedItem{{ID: 6, Name: "PC (Microsoft Windows)"}}},
	}
	for _, tt := range tests {
		if !slices.Equal(tt.got, tt.want) {
			t.Errorf("ItemLists() %s = %v, want %v", tt.list, tt.got, tt.want)
		}
	}
}

func TestItemListsError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	if _, err := client.ItemLists(t.Context()); err == nil {
		t.Error("ItemLists() error = nil, want an error")
	}
}
