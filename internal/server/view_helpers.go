package server

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// gameURL returns the path of the game page for the game with the given IGDB ID.
func gameURL(igdbID int64) string {
	return fmt.Sprintf("/games/%d", igdbID)
}

// searchResultID returns the id of the search result of the game with igdbID, for example "result-1942". The add
// forms of the result return to it.
func searchResultID(igdbID int64) string {
	return "result-" + strconv.FormatInt(igdbID, 10)
}

// searchPanelID returns the id of a popover of a search result: panel, a dash and the IGDB ID, for example
// "library-1942".
func searchPanelID(panel string, igdbID int64) string {
	return fmt.Sprintf("%s-%d", panel, igdbID)
}

// gameListURL returns the path of the page of the list with the given ID.
func gameListURL(listID int64) string {
	return fmt.Sprintf("/lists/%d", listID)
}

// yearReviewURL returns the path of the year in review of year.
func yearReviewURL(year int) string {
	return fmt.Sprintf("/stats/%d", year)
}

// gameCountLabel returns the number of games in a list as text: "1 game" or "<n> games".
func gameCountLabel(count int) string {
	if count == 1 {
		return "1 game"
	}
	return fmt.Sprintf("%d games", count)
}

// ratingScore returns the rating as a number of stars from 0.5 to 5, without trailing zeros ("4.5", "5").
func ratingScore(rating int64) string {
	starCount := float64(rating) / 2
	return fmt.Sprintf("%g", starCount)
}

// ratingLabel converts a numeric rating into an accessible textual representation.
func ratingLabel(rating int64) string {
	return ratingScore(rating) + " out of 5"
}

// dlcTitle returns the title of a DLC without the title of its parent game and the separator after it, for example
// "Hearts of Stone" for "The Witcher 3: Wild Hunt - Hearts of Stone". It returns the full title if the title does not
// start with the parent title and a separator, or if nothing is left after them.
func dlcTitle(parentTitle, title string) string {
	rest, ok := strings.CutPrefix(title, parentTitle)
	if !ok {
		return title
	}
	trimmed := strings.TrimLeft(rest, " -–:")
	if trimmed == rest || trimmed == "" {
		return title
	}
	return trimmed
}

// copySummary returns the title of a copy row: the platform name, followed by the number of owned DLC if the user owns
// at least one DLC on the copy, for example "PC (1 DLC owned)".
func copySummary(platformName string, dlcs []database.CopyDLC) string {
	ownedCount := 0
	for _, dlc := range dlcs {
		if dlc.Owned {
			ownedCount++
		}
	}
	if ownedCount == 0 {
		return platformName
	}
	return fmt.Sprintf("%s (%d DLC owned)", platformName, ownedCount)
}

// outcomeLabel returns the badge text for a playthrough outcome: the label of the game status with the same value. The
// stored value "playing" reads oddly as an outcome, so it is shown as "In progress".
func outcomeLabel(outcome string) string {
	if outcome == string(database.PlaythroughOutcomePlaying) {
		return "In progress"
	}
	return gameStatusLabel(database.GameStatus(outcome))
}

// playthroughPlatformOptions returns the platforms for the platform select of the playthrough in entry: the owned
// platforms, followed by the platform of the playthrough if it is not owned. The platform of the playthrough must be
// in the list, because the browser selects the first option when no option matches, and saving would then clear the
// platform. The result never shares its backing array with owned.
func playthroughPlatformOptions(owned []dbgen.Platform, entry database.PlaythroughEntry) []dbgen.Platform {
	if entry.Playthrough.PlatformID == nil || entry.PlatformName == nil || entry.PlatformIgdbID == nil {
		return owned
	}
	if slices.ContainsFunc(owned, func(p dbgen.Platform) bool {
		return p.ID == *entry.Playthrough.PlatformID
	}) {
		return owned
	}

	return append(slices.Clip(owned), dbgen.Platform{
		ID:     *entry.Playthrough.PlatformID,
		Name:   *entry.PlatformName,
		IgdbID: *entry.PlatformIgdbID,
	})
}

// dateInputValue returns the date as the value of a date input (2006-01-02). It returns an empty string if the date is
// nil, so that the input is empty.
func dateInputValue(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// dateTimeLabel returns t as a date and a time of day, such as "2 December 2026, 04:00". The caller converts t to the
// time zone of the reader first.
func dateTimeLabel(t time.Time) string {
	return t.Format("2 January 2006, 15:04")
}

// playthroughAnchor returns the HTML id of the card of a playthrough, for example "playthrough-7". The redirects of the
// playthrough handlers use the id as the URL fragment.
func playthroughAnchor(id int64) string {
	return "playthrough-" + strconv.FormatInt(id, 10)
}

// layoutTheme returns the theme of the signed-in user in ctx. It returns ThemeSystem if ctx has no user, or if the
// theme of the user is not valid.
func layoutTheme(ctx context.Context) database.Theme {
	user, ok := userFromContext(ctx)
	if !ok || !user.Theme.Valid() {
		return database.ThemeSystem
	}
	return user.Theme
}

// themeLabel returns the text of theme in the theme setting.
func themeLabel(theme database.Theme) string {
	switch theme {
	case database.ThemeLight:
		return "Light"
	case database.ThemeDark:
		return "Dark"
	default:
		return "Follow system"
	}
}
