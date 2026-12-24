package server

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// yearReviewPage represents the data needed to render the year in review. PreviousURL and NextURL link to the
// neighbouring years; an empty URL means no link. Empty reports whether the year has no played playthrough and no added
// game. CompletionsChart is the chart of completed playthroughs per year; it has no bars when the user has no
// completion up to Year. TopRated holds the highest rated games of the year, best first. Timeline is the chart of the
// playthroughs of the year; TimelineOutcomes are the outcomes in its legend. FinishTimes holds the time to finish of
// the year when HasFinishTimes is true. MonthsChart shows the completions per month when HasCompletions is true;
// OutcomesChart shows the outcomes when HasPlaythroughs is true. PlatformsChart and GenresChart show the playthroughs
// per platform and per genre when HasPlaythroughs is true.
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
	FinishTimes      finishTimes
	HasFinishTimes   bool
	MonthsChart      columnChartLayout
	HasCompletions   bool
	OutcomesChart    barChartLayout
	PlatformsChart   barChartLayout
	GenresChart      barChartLayout
	HasPlaythroughs  bool
}

// handleYearReview renders the year in review of the signed-in user: the key numbers of the year, the chart of
// completions per year, the highest rated games, the timeline, the time to finish, the completions per month, the
// outcomes, the platforms, the genres, and links to the previous and the next year. It reads path value year. It
// answers 400 for a year that parseYear rejects and 404 for a year after the current year. A past year without data
// shows a message.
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

	dates, err := server.store.ListCompletionDates(r.Context(), user.ID)
	if err != nil {
		server.logger.Error("failed to list completion dates", "error", err)
		server.renderServerError(w, r)
		return
	}

	gameIDs := make([]int64, 0, len(playthroughs))
	for _, p := range playthroughs {
		gameIDs = append(gameIDs, p.Game.ID)
	}
	slices.Sort(gameIDs)
	gameIDs = slices.Compact(gameIDs)
	genresByGame, err := server.store.ListGenresOfGames(r.Context(), gameIDs)
	if err != nil {
		server.logger.Error("failed to list genres of games", "error", err)
		server.renderServerError(w, r)
		return
	}

	years := completionsPerYear(dates, year)
	var completedChange *statChange
	if len(years) >= 2 {
		completedChange = new(completionChange(years[len(years)-1].Count, years[len(years)-2].Count, years[len(years)-2].Year))
	}

	now := server.userNow(r)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	items := timelineItems(playthroughs, today)
	var todayLine *time.Time
	if year == currentYear(r) {
		todayLine = &today
	}

	finish, hasFinish := yearFinishTimes(playthroughs, year)
	completed := countCompleted(playthroughs, year)

	platforms, unknownPlatforms := platformCounts(playthroughs)
	genres, noGenre := genreCounts(playthroughs, genresByGame)

	page := yearReviewPage{
		Year:             year,
		Empty:            len(playthroughs) == 0 && added == 0,
		Numbers:          yearReviewNumbers(completed, len(playthroughs), added, completedChange),
		CompletionsChart: newColumnChart("Playthroughs completed per year", completionChartItems(years, year)),
		TopRated:         topRatedGames(playthroughs, year),
		Timeline:         newTimelineChart("Timeline of playthroughs in "+strconv.Itoa(year), year, items, todayLine),
		TimelineOutcomes: timelineOutcomes(items),
		FinishTimes:      finish,
		HasFinishTimes:   hasFinish,
		MonthsChart: newColumnChart("Completions per month in "+strconv.Itoa(year),
			monthChartItems(monthCounts(playthroughs, year), year),
		),
		HasCompletions: completed > 0,
		OutcomesChart: newBarChart("Outcomes in "+strconv.Itoa(year),
			outcomeChartItems(outcomeCounts(playthroughs, year)),
		),
		HasPlaythroughs: len(playthroughs) > 0,
		PlatformsChart: newBarChart("Platforms in "+strconv.Itoa(year),
			splitChartItems(platforms, unknownPlatforms, "Unknown platform", "more platform", "more platforms"),
		),
		GenresChart: newBarChart("Genres in "+strconv.Itoa(year),
			splitChartItems(genres, noGenre, "No genre", "more genre", "more genres"),
		),
	}
	if year < currentYear(r) {
		page.NextURL = yearReviewURL(year + 1)
	}
	if year > firstReviewYear {
		page.PreviousURL = yearReviewURL(year - 1)
	}

	server.renderComponent(w, r, http.StatusOK, yearReviewView(page))
}
