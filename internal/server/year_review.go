package server

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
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

// firstReviewYear is the earliest year that has a year in review. A year has four digits, so the pager has no link
// before this year.
const firstReviewYear = 1000

// parseYear returns value as a year. ok is false unless value is four digits that do not start with a zero, so a year
// is from 1000 to 9999 and has one spelling.
func parseYear(value string) (int, bool) {
	if len(value) != 4 {
		return 0, false
	}

	for i := 0; i < len(value); i++ {
		if i == 0 && value[i] == '0' {
			return 0, false
		}
		if value[i] < '0' || value[i] > '9' {
			return 0, false
		}
	}

	year, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}

	return year, true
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

// completedIn returns the playthroughs of rows that were completed in year, in the same order: the outcome is completed
// and the finish date is in year.
func completedIn(rows []database.YearPlaythrough, year int) []database.YearPlaythrough {
	var completed []database.YearPlaythrough
	for _, row := range rows {
		if row.Playthrough.Outcome == string(database.PlaythroughOutcomeCompleted) &&
			row.Playthrough.FinishedAt != nil &&
			row.Playthrough.FinishedAt.Year() == year {
			completed = append(completed, row)
		}
	}
	return completed
}

// yearReviewNumber is one stat tile of the year in review: a number and its label. Change is an optional third line
// with the change from an earlier period; nil means none.
type yearReviewNumber struct {
	Value  int64
	Label  string
	Change *statChange
}

// yearReviewNumbers returns the key numbers of a year in review: the playthroughs completed, the playthroughs played
// and the games added to the library or the wishlist, each with a singular or plural label. The completed tile has
// completedChange as its change.
func yearReviewNumbers(completed, played int, added int64, completedChange *statChange) []yearReviewNumber {
	return []yearReviewNumber{
		{
			Value:  int64(completed),
			Label:  countNoun(completed, "Playthrough completed", "Playthroughs completed"),
			Change: completedChange,
		},
		{
			Value: int64(played),
			Label: countNoun(played, "Total playthrough", "Total playthroughs"),
		},
		{
			Value: added,
			Label: countNoun(int(added), "Game added to your library or wishlist", "Games added to your library or wishlist"),
		},
	}
}

// statChange is the change of a number from an earlier period: Diff is the new value minus the earlier value, and
// Previous is the name of the earlier period, such as "2025".
type statChange struct {
	Diff     int
	Previous string
}

// Direction returns "up" for an increase, "down" for a decrease and "" for no change. The value is also the name of the
// trend icon (trending-<direction>) and the CSS modifier stat-change--<direction>.
func (c statChange) Direction() string {
	if c.Diff > 0 {
		return "up"
	}
	if c.Diff < 0 {
		return "down"
	}
	return ""
}

// Amount returns the size of the change without its sign.
func (c statChange) Amount() int {
	return max(c.Diff, -c.Diff)
}

// Label returns the change as words for screen readers and descriptions, such as "Up 5 from 2024", "Down 3 from 2024"
// or "Same as 2024".
func (c statChange) Label() string {
	if c.Diff > 0 {
		return fmt.Sprintf("Up %d from %s", c.Amount(), c.Previous)
	}
	if c.Diff < 0 {
		return fmt.Sprintf("Down %d from %s", c.Amount(), c.Previous)
	}
	return "Same as " + c.Previous
}

// completionChange returns the change in completed playthroughs of years[i] from the year before it, or nil for the
// first year and for an empty list.
func completionChange(years []yearCount, i int) *statChange {
	if i < 1 {
		return nil
	}
	return &statChange{
		Diff:     years[i].Count - years[i-1].Count,
		Previous: strconv.Itoa(years[i-1].Year),
	}
}

// topRatedLimit is the number of games in the section "Highest rated".
const topRatedLimit = 3

// topRatedGame is one game of the section "Highest rated": its rank from 1, the game, its rating, and the latest finish
// date of its playthroughs in the year, or nil if none finished in the year.
type topRatedGame struct {
	Rank           int
	Game           dbgen.Game
	Rating         int64
	LastFinishedAt *time.Time
}

// topRatedGames returns up to topRatedLimit rated games with a playthrough in rows, highest rating first. A game with
// several playthroughs counts once. Games with the same rating are ordered by their latest finish date in year, latest
// first, with games without one after them, then by title and IGDB ID. A game without a rating is left out.
func topRatedGames(rows []database.YearPlaythrough, year int) []topRatedGame {
	mapped := make(map[int64]*topRatedGame)

	for _, row := range rows {
		if row.Rating == nil {
			continue
		}

		entry, exists := mapped[row.Game.ID]
		if !exists {
			entry = &topRatedGame{
				Game:   row.Game,
				Rating: *row.Rating,
			}
			mapped[row.Game.ID] = entry
		}

		if row.Playthrough.FinishedAt != nil && row.Playthrough.FinishedAt.Year() == year {
			if entry.LastFinishedAt == nil || entry.LastFinishedAt.Before(*row.Playthrough.FinishedAt) {
				entry.LastFinishedAt = row.Playthrough.FinishedAt
			}
		}
	}

	var games []topRatedGame
	for _, g := range mapped {
		games = append(games, *g)
	}

	slices.SortFunc(games, func(a, b topRatedGame) int {
		return cmp.Or(
			cmp.Compare(b.Rating, a.Rating),
			compareNilLast(a.LastFinishedAt, b.LastFinishedAt, time.Time.Compare, sortOrderDesc),
			cmp.Compare(a.Game.Title, b.Game.Title),
			cmp.Compare(a.Game.IgdbID, b.Game.IgdbID),
		)
	})

	top := games[:min(len(games), topRatedLimit)]
	for i := range top {
		top[i].Rank = i + 1
	}
	return top
}

// finishTime is the time to finish of one completed playthrough: the days from start to finish, both included, the
// playthrough label, the IGDB ID of its game for the link, and its finish date for ties.
type finishTime struct {
	Days       int
	Label      string
	IgdbID     int64
	FinishedAt time.Time
}

// finishTimes holds the time to finish of the completed playthroughs of a year: the average in whole days, and the
// longest and the shortest playthrough.
type finishTimes struct {
	AverageDays       int
	Longest, Shortest finishTime
}

// yearFinishTimes returns the time to finish of the playthroughs of completed that have a start date. Returns nil when
// there are none. completed comes from completedIn, so every row has a finish date. Among playthroughs with the same
// number of days, the one that finished first is the longest or the shortest, then the one with the first label.
func yearFinishTimes(completed []database.YearPlaythrough) *finishTimes {
	var times []finishTime
	sumDays := 0
	for _, row := range completed {
		if row.Playthrough.StartedAt == nil {
			continue
		}

		days := daysInclusive(*row.Playthrough.StartedAt, *row.Playthrough.FinishedAt)
		sumDays += days
		times = append(times, finishTime{
			Days:       days,
			Label:      playthroughLabel(row.Game.Title, row.Playthrough.Name),
			IgdbID:     row.Game.IgdbID,
			FinishedAt: *row.Playthrough.FinishedAt,
		})
	}

	if len(times) == 0 {
		return nil
	}

	averageDays := int(math.Round(float64(sumDays) / float64(len(times))))

	longest := slices.MaxFunc(times, func(a, b finishTime) int {
		return cmp.Or(
			cmp.Compare(a.Days, b.Days),
			b.FinishedAt.Compare(a.FinishedAt),
			cmp.Compare(b.Label, a.Label),
		)
	})
	shortest := slices.MinFunc(times, func(a, b finishTime) int {
		return cmp.Or(
			cmp.Compare(a.Days, b.Days),
			a.FinishedAt.Compare(b.FinishedAt),
			cmp.Compare(a.Label, b.Label),
		)
	})

	return &finishTimes{
		AverageDays: averageDays,
		Longest:     longest,
		Shortest:    shortest,
	}
}

// daysInclusive returns the number of calendar days from start to end, both included, so a playthrough that starts and
// ends on one day lasts 1 day. start and end are calendar dates at midnight UTC.
func daysInclusive(start, end time.Time) int {
	return int(end.Sub(start).Hours()/24) + 1
}

// playthroughLabel returns the label of a playthrough: the game title, followed by the playthrough name in brackets when
// it has one.
func playthroughLabel(title string, name *string) string {
	if name == nil {
		return title
	}
	return fmt.Sprintf("%s (%s)", title, *name)
}

// yearReviewURL returns the path of the year in review of year.
func yearReviewURL(year int) string {
	return fmt.Sprintf("/stats/%d", year)
}
