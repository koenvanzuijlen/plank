package server

import (
	"net/http"
	"time"
)

// yearReviewPage represents the data needed to render the year in review. PreviousURL and NextURL link to the
// neighbouring years; an empty URL means no link. Empty reports whether the year has no played playthrough and no added
// game.
type yearReviewPage struct {
	Year        int
	PreviousURL string
	NextURL     string
	Empty       bool
	Numbers     []yearReviewNumber
}

// handleYearReview renders the year in review of the signed-in user: the key numbers of the year, and links to the
// previous and the next year. It reads path value year. It answers 400 for a year that parseYear rejects and 404 for a
// year after the current year. A past year without data shows a message.
func (server *Server) handleYearReview(w http.ResponseWriter, r *http.Request) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid year")
		return
	}

	if year > currentYear(r) {
		server.renderError(w, r, http.StatusNotFound, "No review for a future year")
		return
	}

	user := currentUser(r)
	playthroughs, err := server.store.ListPlaythroughsInYear(r.Context(), user.ID, year)
	if err != nil {
		server.logger.Error("failed to list playthroughs in year", "error", err)
		server.renderServerError(w, r)
		return
	}

	from := time.Date(year, time.January, 1, 0, 0, 0, 0, userLocation(user))
	to := from.AddDate(1, 0, 0)
	added, err := server.store.CountGamesAdded(r.Context(), user.ID, from, to)
	if err != nil {
		server.logger.Error("failed to count added games", "error", err)
		server.renderServerError(w, r)
		return
	}

	page := yearReviewPage{
		Year:    year,
		Empty:   len(playthroughs) == 0 && added == 0,
		Numbers: yearReviewNumbers(countCompleted(playthroughs, year), len(playthroughs), added),
	}
	if year < currentYear(r) {
		page.NextURL = yearReviewURL(year + 1)
	}
	if year > firstReviewYear {
		page.PreviousURL = yearReviewURL(year - 1)
	}

	server.renderComponent(w, r, http.StatusOK, yearReviewView(page))
}
