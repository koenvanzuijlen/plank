package server

import (
	"slices"
	"strconv"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// parseGenreID returns the genre IGDB ID in value, the query value genre. An empty value gives 0, which means all
// genres. ok is false if value is not empty and not a positive integer.
func parseGenreID(value string) (int64, bool) {
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// knownGenre reports whether igdbID is 0 (all genres) or the IGDB ID of one of genres.
func knownGenre(genres []dbgen.Genre, igdbID int64) bool {
	if igdbID == 0 {
		return true
	}
	return slices.ContainsFunc(genres, func(g dbgen.Genre) bool {
		return g.IgdbID == igdbID
	})
}

// filterByGenre returns the entries whose game ID is in gameIDs, the set from Store.ListGameIDsWithGenre. gameID
// returns the internal game ID of an entry. It modifies entries in place.
func filterByGenre[T any](entries []T, gameID func(T) int64, gameIDs map[int64]bool) []T {
	return slices.DeleteFunc(entries, func(e T) bool {
		return !gameIDs[gameID(e)]
	})
}

// libraryGenreURL returns the library page URL that shows the games with the genre with the given IGDB ID, with the
// default sort and order.
func libraryGenreURL(genreIGDBID int64) string {
	query := libraryQuery{
		Genre: genreIGDBID,
		Sort:  librarySortTitle,
		Order: librarySortTitle.DefaultOrder(),
	}
	return query.URL()
}
