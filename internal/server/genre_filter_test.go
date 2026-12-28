package server

import (
	"slices"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

func TestParseGenreID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value  string
		wantID int64
		wantOK bool
	}{
		{"", 0, true},
		{"12", 12, true},
		{"0", 0, false},
		{"-3", 0, false},
		{"abc", 0, false},
		{"12.5", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			id, ok := parseGenreID(tt.value)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("parseGenreID(%q) = %d, %v, want %d, %v", tt.value, id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

// TestKnownGenre checks which genre IDs are known. The ID 0 stands for all genres, so it is known too.
func TestKnownGenre(t *testing.T) {
	t.Parallel()
	genres := []dbgen.Genre{{IgdbID: 12}, {IgdbID: 31}}

	tests := []struct {
		igdbID int64
		want   bool
	}{
		{0, true},
		{31, true},
		{99, false},
	}

	for _, tt := range tests {
		if got := knownGenre(genres, tt.igdbID); got != tt.want {
			t.Errorf("knownGenre(%d) = %v, want %v", tt.igdbID, got, tt.want)
		}
	}
}

func TestLibraryGenreURL(t *testing.T) {
	t.Parallel()
	want := "/library?genre=12&order=asc&sort=title"
	if got := libraryGenreURL(12); got != want {
		t.Errorf("libraryGenreURL(12) = %q, want %q", got, want)
	}
}

func TestFilterByGenre(t *testing.T) {
	t.Parallel()
	identity := func(id int64) int64 { return id }

	tests := []struct {
		name    string
		gameIDs map[int64]bool
		want    []int64
	}{
		{"some games", map[int64]bool{1: true, 3: true}, []int64{1, 3}},
		{"no games", map[int64]bool{}, []int64{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterByGenre([]int64{1, 2, 3}, identity, tt.gameIDs)
			if !slices.Equal(got, tt.want) {
				t.Errorf("filterByGenre() = %v, want %v", got, tt.want)
			}
		})
	}
}
