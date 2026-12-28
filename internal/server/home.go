package server

import (
	"math/rand/v2"
	"net/http"
	"slices"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// homeSampleSize is the number of random games shown in the backlog and wishlist sections of the home page. It
// fills two rows of 7 cards at the full page width.
const homeSampleSize = 14

// homePage represents the data needed to render the home page: all playing games, a random sample of the backlog and
// the wishlist, and the total size of both.
type homePage struct {
	PlayingGames  []database.LibraryEntry
	BacklogGames  []database.LibraryEntry
	BacklogCount  int
	WishlistGames []database.WishlistEntry
	WishlistCount int
}

// handleHome renders the home page: playing games by last started, and a random sample of the backlog and wishlist.
func (server *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := currentUser(r).ID
	games, err := server.store.ListLibrary(ctx, userID)
	if err != nil {
		server.renderFailure(w, r, "list library", err)
		return
	}
	wishlistedGames, err := server.store.ListWishlist(ctx, userID)
	if err != nil {
		server.renderFailure(w, r, "list wishlisted games", err)
		return
	}

	playing := librarySorts.Sort(
		filterLibrary(slices.Clone(games), []database.GameStatus{database.GameStatusPlaying}),
		sortSelection{Field: "started", Order: sortOrderDesc},
	)

	backlog := filterLibrary(slices.Clone(games), []database.GameStatus{database.GameStatusBacklog})
	backlogCount := len(backlog)
	backlog = randomSample(backlog, homeSampleSize)

	wishlistCount := len(wishlistedGames)
	wishlistedGames = randomSample(wishlistedGames, homeSampleSize)

	server.renderComponent(w, r, http.StatusOK, homeView(homePage{
		PlayingGames:  playing,
		BacklogGames:  backlog,
		BacklogCount:  backlogCount,
		WishlistGames: wishlistedGames,
		WishlistCount: wishlistCount,
	}))
}

// randomSample returns a random sample of n entries from the given slice. If n is greater than or equal to the number
// of entries, it returns all entries. The original slice is shuffled in place.
func randomSample[T any](entries []T, n int) []T {
	rand.Shuffle(len(entries), func(i, j int) {
		entries[i], entries[j] = entries[j], entries[i]
	})
	if n >= len(entries) {
		return entries
	}
	return entries[:n]
}
