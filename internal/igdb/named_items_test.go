package igdb

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestNamedItems(t *testing.T) {
	var paths, bodies []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		paths = append(paths, r.URL.Path)
		bodies = append(bodies, string(b))
		_, _ = w.Write(readFixture(t, "genres.json"))
	})

	items, err := client.NamedItems(t.Context(), GenresEndpoint)
	if err != nil {
		t.Fatalf("NamedItems() failed: %v", err)
	}
	if len(paths) != 1 {
		t.Fatalf("NamedItems() requests = %v, want %v", len(paths), 1)
	}
	if paths[0] != "/genres" {
		t.Errorf("NamedItems() request path = %v, want %v", paths[0], "/genres")
	}
	for _, want := range []string{"fields name;", "sort id asc;", "limit 500;", "offset 0;"} {
		if !strings.Contains(bodies[0], want) {
			t.Errorf("NamedItems() request body = %v, want it to contain %q", bodies[0], want)
		}
	}
	if len(items) != 23 {
		t.Fatalf("NamedItems() returned %d items, want %d", len(items), 23)
	}
	if got, want := items[0], (NamedItem{ID: 2, Name: "Point-and-click"}); got != want {
		t.Errorf("NamedItems() first item = %v, want %v", got, want)
	}
	if got, want := items[22], (NamedItem{ID: 36, Name: "MOBA"}); got != want {
		t.Errorf("NamedItems() last item = %v, want %v", got, want)
	}
}

func TestNamedItemsPages(t *testing.T) {
	fullPage := make([]NamedItem, 500)
	for i := range fullPage {
		fullPage[i] = NamedItem{ID: int64(i + 1), Name: "Item"}
	}
	first, err := json.Marshal(fullPage)
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}
	client, bodies := newRecordingClient(t, first, []byte("[]"))

	items, err := client.NamedItems(t.Context(), PlatformsEndpoint)
	if err != nil {
		t.Fatalf("NamedItems() failed: %v", err)
	}
	if len(*bodies) != 2 {
		t.Fatalf("NamedItems() requests = %v, want %v", len(*bodies), 2)
	}
	if !strings.Contains((*bodies)[1], "offset 500") {
		t.Errorf("NamedItems() second request body = %v, want it to contain %q", (*bodies)[1], "offset 500")
	}
	if len(items) != 500 {
		t.Errorf("NamedItems() returned %d items, want %d", len(items), 500)
	}
}

func TestNamedItemsError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	if _, err := client.NamedItems(t.Context(), GenresEndpoint); err == nil {
		t.Error("NamedItems() error = nil, want an error")
	}
}
