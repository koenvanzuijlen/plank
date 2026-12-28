package server

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// maxNotesLength defines the maximum allowed length for game notes.
const maxNotesLength = 10_000

// handleUpdateGameDetails updates the status, rating and notes of a library game. It reads path value igdbID and form
// values status, rating (optional) and notes (optional), and redirects to the game page.
func (server *Server) handleUpdateGameDetails(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	status := database.GameStatus(r.PostFormValue("status"))
	if !status.Valid() {
		server.renderError(w, r, http.StatusBadRequest, "Invalid game status")
		return
	}

	rating, ok := formOptionalPositiveInt(r, "rating")
	if !ok || (rating != nil && *rating > 10) {
		server.renderError(w, r, http.StatusBadRequest, "Invalid rating")
		return
	}

	notes := strings.TrimSpace(r.PostFormValue("notes"))
	if utf8.RuneCountInString(notes) > maxNotesLength {
		server.renderError(w, r, http.StatusBadRequest, "Notes too long")
		return
	}

	err := server.store.UpdateGameDetails(r.Context(), currentUser(r).ID, igdbID, database.GameDetails{
		Status: status,
		Rating: rating,
		Notes:  ptrIfNonZero(notes),
	})
	if err != nil {
		server.renderFailure(w, r, "update game details", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID), http.StatusSeeOther)
}

// handleAddOwnedCopy adds a copy of a library game on another platform. It reads path value igdbID and form value
// platform_id (required; a platform the game is released on), and redirects to the game page. A copy that is already
// owned counts as success.
func (server *Server) handleAddOwnedCopy(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	platformIGDBID, ok := formOptionalPositiveInt(r, "platform_id")
	if !ok || platformIGDBID == nil {
		server.renderError(w, r, http.StatusBadRequest, "Invalid platform")
		return
	}

	err := server.store.AddOwnedCopy(r.Context(), currentUser(r).ID, igdbID, *platformIGDBID)
	if err != nil {
		server.renderFailure(w, r, "add owned copy", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID), http.StatusSeeOther)
}

// handleRemoveOwnedCopy removes the copy of a game on one platform; the game stays in the library. It reads path values
// igdbID and platformIGDBID, and redirects to the game page. A copy that is already gone counts as success.
func (server *Server) handleRemoveOwnedCopy(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	platformIGDBID, ok := server.pathID(w, r, "platformIGDBID")
	if !ok {
		return
	}

	err := server.store.RemoveOwnedCopy(r.Context(), currentUser(r).ID, igdbID, platformIGDBID)
	if err != nil {
		server.renderFailure(w, r, "remove owned copy", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID), http.StatusSeeOther)
}

// handleSetDLCOwned marks a DLC as owned or not owned on one copy of its parent game. It reads path values igdbID,
// platformIGDBID and dlcIGDBID and form value owned ("true" or "false"), and redirects to the game page.
func (server *Server) handleSetDLCOwned(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	platformIGDBID, ok := server.pathID(w, r, "platformIGDBID")
	if !ok {
		return
	}

	dlcIGDBID, ok := server.pathID(w, r, "dlcIGDBID")
	if !ok {
		return
	}

	value := r.PostFormValue("owned")
	if value != "true" && value != "false" {
		server.renderError(w, r, http.StatusBadRequest, "Invalid owned value")
		return
	}
	owned := value == "true"

	err := server.store.SetDLCOwned(r.Context(), currentUser(r).ID, igdbID, platformIGDBID, dlcIGDBID, owned)
	if err != nil {
		server.renderFailure(w, r, "set dlc owned status", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID), http.StatusSeeOther)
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

// handleStartPlaythrough starts a playthrough of a library game. It reads path value igdbID and form values name and
// platform (both optional), and redirects to the new playthrough on the game page.
func (server *Server) handleStartPlaythrough(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	platformIGDBID, ok := formOptionalPositiveInt(r, "platform")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid platform")
		return
	}

	name := ptrIfNonZero(strings.TrimSpace(r.PostFormValue("name")))

	playthrough, err := server.store.StartPlaythrough(r.Context(), currentUser(r).ID, igdbID, platformIGDBID, name, server.userNow(r))
	if err != nil {
		server.renderFailure(w, r, "start playthrough", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID)+"#"+playthroughAnchor(playthrough.ID), http.StatusSeeOther)
}

// handleUpdatePlaythrough updates the name, platform and dates of a playthrough. It reads path values igdbID and
// playthroughID and form values name, platform, started_at and finished_at (all optional; empty clears the field), and
// redirects to the playthrough on the game page.
func (server *Server) handleUpdatePlaythrough(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	playthroughID, ok := server.pathID(w, r, "playthroughID")
	if !ok {
		return
	}

	platformIGDBID, ok := formOptionalPositiveInt(r, "platform")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid platform")
		return
	}

	name := ptrIfNonZero(strings.TrimSpace(r.PostFormValue("name")))

	startedAt, ok := formOptionalDate(r, "started_at")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid start date")
		return
	}
	finishedAt, ok := formOptionalDate(r, "finished_at")
	if !ok {
		server.renderError(w, r, http.StatusBadRequest, "Invalid finish date")
		return
	}

	err := server.store.UpdatePlaythroughDetails(r.Context(), currentUser(r).ID, igdbID, playthroughID, database.PlaythroughDetails{
		PlatformIGDBID: platformIGDBID,
		Name:           name,
		StartedAt:      startedAt,
		FinishedAt:     finishedAt,
	})
	if err != nil {
		server.renderFailure(w, r, "update playthrough", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID)+"#"+playthroughAnchor(playthroughID), http.StatusSeeOther)
}

// handleSetPlaythroughOutcome sets the outcome of a playthrough. It reads path values igdbID and playthroughID and form
// value outcome, and redirects to the playthrough on the game page.
func (server *Server) handleSetPlaythroughOutcome(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	playthroughID, ok := server.pathID(w, r, "playthroughID")
	if !ok {
		return
	}

	outcome := database.PlaythroughOutcome(r.PostFormValue("outcome"))

	err := server.store.SetPlaythroughOutcome(r.Context(), currentUser(r).ID, igdbID, playthroughID, outcome, server.userNow(r))
	if err != nil {
		server.renderFailure(w, r, "set playthrough outcome", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID)+"#"+playthroughAnchor(playthroughID), http.StatusSeeOther)
}

// handleDeletePlaythrough deletes a playthrough. It reads path values igdbID and playthroughID, and redirects to the
// playthroughs section of the game page. A playthrough that is already gone counts as success.
func (server *Server) handleDeletePlaythrough(w http.ResponseWriter, r *http.Request) {
	igdbID, ok := server.pathID(w, r, "igdbID")
	if !ok {
		return
	}

	playthroughID, ok := server.pathID(w, r, "playthroughID")
	if !ok {
		return
	}

	err := server.store.DeletePlaythrough(r.Context(), currentUser(r).ID, igdbID, playthroughID)
	if err != nil {
		server.renderFailure(w, r, "delete playthrough", err)
		return
	}

	http.Redirect(w, r, gameURL(igdbID)+"#playthroughs", http.StatusSeeOther)
}

// playthroughAnchor returns the HTML id of the card of a playthrough, for example "playthrough-7". The redirects of the
// playthrough handlers use the id as the URL fragment.
func playthroughAnchor(id int64) string {
	return "playthrough-" + strconv.FormatInt(id, 10)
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

// outcomeOption is a playthrough outcome as offered on the game page.
type outcomeOption struct {
	Value string
	Label string
}

// outcomeOptions returns all playthrough outcomes in display order with their labels, for the outcome buttons.
func outcomeOptions() []outcomeOption {
	options := make([]outcomeOption, 0, len(database.PlaythroughOutcomes))
	for _, outcome := range database.PlaythroughOutcomes {
		options = append(options, outcomeOption{
			Value: string(outcome),
			Label: outcomeLabel(string(outcome)),
		})
	}
	return options
}

// outcomeLabel returns the badge text for a playthrough outcome: the label of the game status with the same value. The
// stored value "playing" reads oddly as an outcome, so it is shown as "In progress".
func outcomeLabel(outcome string) string {
	if outcome == string(database.PlaythroughOutcomePlaying) {
		return "In progress"
	}
	return gameStatusLabel(database.GameStatus(outcome))
}
