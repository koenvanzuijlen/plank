package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// yearReviewPage represents the data needed to render the year in review. PreviousURL and NextURL link to the
// neighbouring years; an empty URL means no link. Empty reports whether the year has no played playthrough and no added
// game. CompletionsChart is the chart of completed playthroughs per year; it has no bars when the user has no
// completion up to Year. TopRated holds the highest rated games of the year, best first. Timeline is the chart of the
// playthroughs of the year; TimelineOutcomes are the outcomes in its legend. FinishTimes holds the time to finish of
// the year; it is nil when no completed playthrough of the year has a start date. MonthsChart shows the completions per
// month; it is nil when the year has no completion. OutcomesChart shows the outcomes when HasPlaythroughs is true.
// PlatformsChart and GenresChart show the playthroughs per platform and per genre when HasPlaythroughs is true.
type yearReviewPage struct {
	Year             int
	PreviousURL      string
	NextURL          string
	Empty            bool
	Numbers          []yearReviewNumber
	CompletionsChart columnChartLayout
	TopRated         []topRatedGame
	Timeline         timelineLayout
	TimelineOutcomes []database.PlaythroughOutcome
	FinishTimes      *finishTimes
	MonthsChart      *columnChartLayout
	OutcomesChart    barChartLayout
	PlatformsChart   barChartLayout
	GenresChart      barChartLayout
	HasPlaythroughs  bool
}

// handleYearReview renders the year in review of the signed-in user: the key numbers of the year, the chart of
// completions per year, the highest rated games, the timeline, the time to finish, the completions per month, the
// outcomes, the platforms, the genres, and links to the previous and the next year. It reads path value year. It
// answers 404 for a year that parseYear rejects and for a year after the current year. A past year without data shows
// a message.
func (server *Server) handleYearReview(w http.ResponseWriter, r *http.Request) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		server.handleNotFound(w, r)
		return
	}

	if year > currentYear(r) {
		server.renderError(w, r, http.StatusNotFound, "No review for a future year")
		return
	}

	data, err := server.loadYearReview(r.Context(), currentUser(r), year)
	if err != nil {
		server.renderFailure(w, r, "load the year in review", err)
		return
	}

	now := server.userNow(r)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	server.renderComponent(w, r, http.StatusOK, yearReviewView(newYearReviewPage(data, year, today)))
}

// yearReviewData is what the store knows about one year of a user: the playthroughs of the year, the number of games
// added to the library or the wishlist in the year, the finish dates of all completed playthroughs, and the genre names
// of the played games by internal game ID.
type yearReviewData struct {
	Playthroughs    []database.YearPlaythrough
	GamesAdded      int64
	CompletionDates []time.Time
	GenresByGame    map[int64][]string
}

// loadYearReview returns the data of year for user. The year starts and ends at midnight in the time zone of the user.
// Returns an error if a query fails.
func (server *Server) loadYearReview(ctx context.Context, user database.User, year int) (yearReviewData, error) {
	playthroughs, err := server.store.ListPlaythroughsInYear(ctx, user.ID, year)
	if err != nil {
		return yearReviewData{}, fmt.Errorf("list playthroughs: %w", err)
	}

	from := time.Date(year, time.January, 1, 0, 0, 0, 0, userLocation(user))
	to := from.AddDate(1, 0, 0)
	added, err := server.store.CountGamesAdded(ctx, user.ID, from, to)
	if err != nil {
		return yearReviewData{}, fmt.Errorf("count added games: %w", err)
	}

	dates, err := server.store.ListCompletionDates(ctx, user.ID)
	if err != nil {
		return yearReviewData{}, fmt.Errorf("list completion dates: %w", err)
	}

	gameIDs := make([]int64, 0, len(playthroughs))
	for _, p := range playthroughs {
		gameIDs = append(gameIDs, p.Game.ID)
	}
	genresByGame, err := server.store.ListGenresOfGames(ctx, gameIDs)
	if err != nil {
		return yearReviewData{}, fmt.Errorf("list genres: %w", err)
	}

	return yearReviewData{
		Playthroughs:    playthroughs,
		GamesAdded:      added,
		CompletionDates: dates,
		GenresByGame:    genresByGame,
	}, nil
}

// newYearReviewPage returns the page of year with data. today is the current calendar date of the user at midnight UTC.
// The page links to the next year only when year is before the year of today.
func newYearReviewPage(data yearReviewData, year int, today time.Time) yearReviewPage {
	years := completionsPerYear(data.CompletionDates, year)
	completedChange := completionChange(years, len(years)-1)

	items := timelineItems(data.Playthroughs, today)
	var todayLine *time.Time
	if year == today.Year() {
		todayLine = &today
	}

	completed := completedIn(data.Playthroughs, year)

	platforms, unknownPlatforms := platformCounts(data.Playthroughs)
	genres, noGenre := genreCounts(data.Playthroughs, data.GenresByGame)

	page := yearReviewPage{
		Year:             year,
		Empty:            len(data.Playthroughs) == 0 && data.GamesAdded == 0,
		Numbers:          yearReviewNumbers(len(completed), len(data.Playthroughs), data.GamesAdded, completedChange),
		CompletionsChart: newColumnChart("Playthroughs completed per year", completionChartItems(years, year)),
		TopRated:         topRatedGames(data.Playthroughs, year),
		Timeline:         newTimelineChart("Timeline of playthroughs in "+strconv.Itoa(year), year, items, todayLine),
		TimelineOutcomes: timelineOutcomes(items),
		FinishTimes:      yearFinishTimes(completed),
		OutcomesChart: newBarChart("Outcomes in "+strconv.Itoa(year),
			outcomeChartItems(outcomeCounts(data.Playthroughs, year)),
		),
		HasPlaythroughs: len(data.Playthroughs) > 0,
		PlatformsChart: newBarChart("Platforms in "+strconv.Itoa(year),
			splitChartItems(platforms, unknownPlatforms, "Unknown platform", "more platform", "more platforms"),
		),
		GenresChart: newBarChart("Genres in "+strconv.Itoa(year),
			splitChartItems(genres, noGenre, "No genre", "more genre", "more genres"),
		),
	}
	if len(completed) > 0 {
		page.MonthsChart = new(newColumnChart("Completions per month in "+strconv.Itoa(year),
			monthChartItems(monthCounts(completed), year),
		))
	}
	if year < today.Year() {
		page.NextURL = yearReviewURL(year + 1)
	}
	if year > firstReviewYear {
		page.PreviousURL = yearReviewURL(year - 1)
	}
	return page
}
