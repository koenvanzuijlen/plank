package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// exportFormatVersion is the version of the export file format. It changes when a change to the format can break a
// reader of older files.
const exportFormatVersion = 1

// handleSettingsExport renders the settings page with the download of the export of the user. It reads no input.
func (server *Server) handleSettingsExport(w http.ResponseWriter, r *http.Request) {
	server.renderComponent(w, r, http.StatusOK, settingsExportView())
}

// handleExportJSON sends the library, the wishlist and the lists of the user as a JSON file download. The file name
// holds the date of the export in the time zone of the user. It reads no input.
func (server *Server) handleExportJSON(w http.ResponseWriter, r *http.Request) {
	data, err := server.store.GetExportData(r.Context(), currentUser(r).ID)
	if err != nil {
		server.renderFailure(w, r, "export", err)
		return
	}
	exportedAt := server.userNow(r)

	body, err := marshalExportJSON(newExportFile(data, server.version, exportedAt))
	if err != nil {
		server.renderFailure(w, r, "encode export", err)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": exportFilename(exportedAt)}))
	_, _ = w.Write(body)
}

// handleAdminExport renders the admin page with the download of the export of all users. It reads no input.
func (server *Server) handleAdminExport(w http.ResponseWriter, r *http.Request) {
	server.renderComponent(w, r, http.StatusOK, adminExportView())
}

// handleExportAllJSON sends the library, the wishlist and the lists of every user as a JSON file download. The file
// name holds the date of the export in the time zone of the user. It reads no input.
func (server *Server) handleExportAllJSON(w http.ResponseWriter, r *http.Request) {
	users, err := server.store.ListExportData(r.Context())
	if err != nil {
		server.renderFailure(w, r, "export all users", err)
		return
	}
	exportedAt := server.userNow(r)

	body, err := marshalExportJSON(newExportAllFile(users, server.version, exportedAt))
	if err != nil {
		server.renderFailure(w, r, "encode export", err)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": exportAllFilename(exportedAt)}))
	_, _ = w.Write(body)
}

// exportFile is the content of the JSON export file.
type exportFile struct {
	FormatVersion int                  `json:"format_version"`
	AppVersion    string               `json:"plank_version"`
	ExportedAt    time.Time            `json:"exported_at"`
	Library       []exportLibraryGame  `json:"library"`
	Wishlist      []exportWishlistGame `json:"wishlist"`
	Lists         []exportGameList     `json:"lists"`
}

// exportAllFile is the content of the JSON export file of all users.
type exportAllFile struct {
	FormatVersion int          `json:"format_version"`
	AppVersion    string       `json:"plank_version"`
	ExportedAt    time.Time    `json:"exported_at"`
	Users         []exportUser `json:"users"`
}

// exportUser is one user in the export of all users, with the library, the wishlist and the lists. It holds no
// password hash.
type exportUser struct {
	Username string               `json:"username"`
	Role     string               `json:"role"`
	Library  []exportLibraryGame  `json:"library"`
	Wishlist []exportWishlistGame `json:"wishlist"`
	Lists    []exportGameList     `json:"lists"`
}

// exportGame holds the catalog fields of a game in the export. The library and wishlist types embed it, so its fields
// appear at their level.
type exportGame struct {
	IGDBID       int64   `json:"igdb_id"`
	Title        string  `json:"title"`
	ReleasedOn   *string `json:"released_on"`
	ParentIGDBID *int64  `json:"parent_igdb_id"`
}

// exportLibraryGame is a library game or library DLC in the export.
type exportLibraryGame struct {
	exportGame
	Status       string              `json:"status"`
	Rating       *int64              `json:"rating"`
	Notes        *string             `json:"notes"`
	AddedAt      time.Time           `json:"added_at"`
	Copies       []exportCopy        `json:"copies"`
	Playthroughs []exportPlaythrough `json:"playthroughs"`
}

// exportWishlistGame is a wishlisted game in the export.
type exportWishlistGame struct {
	exportGame
	AddedAt time.Time `json:"added_at"`
}

// exportGameList is a list in the export, with its games.
type exportGameList struct {
	Name        string               `json:"name"`
	Description *string              `json:"description"`
	Games       []exportGameListGame `json:"games"`
}

// exportGameListGame is a game in a list in the export, with the date it was added to the list.
type exportGameListGame struct {
	exportGame
	AddedAt time.Time `json:"added_at"`
}

// exportPlatform is a platform in the export.
type exportPlatform struct {
	IGDBID int64  `json:"igdb_id"`
	Name   string `json:"name"`
}

// exportCopy is an owned copy in the export, with the DLC owned on it.
type exportCopy struct {
	Platform exportPlatform `json:"platform"`
	OwnedDLC []exportDLC    `json:"owned_dlc"`
}

// exportDLC is a DLC owned on a copy in the export.
type exportDLC struct {
	IGDBID int64  `json:"igdb_id"`
	Title  string `json:"title"`
}

// exportPlaythrough is a playthrough in the export.
type exportPlaythrough struct {
	Name       *string         `json:"name"`
	Platform   *exportPlatform `json:"platform"`
	Outcome    string          `json:"outcome"`
	StartedOn  *string         `json:"started_on"`
	FinishedOn *string         `json:"finished_on"`
}

// newExportFile converts the user data of the store into the export file format. ExportedAt is exportedAt in UTC,
// truncated to whole seconds. Every list in the result is non-nil, so it encodes as [] when it is empty.
func newExportFile(data database.ExportData, version string, exportedAt time.Time) exportFile {
	library, wishlist := newExportLists(data)

	return exportFile{
		FormatVersion: exportFormatVersion,
		AppVersion:    version,
		ExportedAt:    exportedAt.UTC().Truncate(time.Second),
		Library:       library,
		Wishlist:      wishlist,
		Lists:         newExportGameLists(data.Lists),
	}
}

// newExportAllFile converts the data of all users into the export file format. ExportedAt is exportedAt in UTC,
// truncated to whole seconds. Users is non-nil.
func newExportAllFile(users []database.UserExportData, version string, exportedAt time.Time) exportAllFile {
	exportedUsers := make([]exportUser, 0, len(users))
	for _, u := range users {
		library, wishlist := newExportLists(u.Data)
		exportedUsers = append(exportedUsers, exportUser{
			Username: u.User.Username,
			Role:     string(u.User.Role),
			Library:  library,
			Wishlist: wishlist,
			Lists:    newExportGameLists(u.Data.Lists),
		})
	}

	return exportAllFile{
		FormatVersion: exportFormatVersion,
		AppVersion:    version,
		ExportedAt:    exportedAt.UTC().Truncate(time.Second),
		Users:         exportedUsers,
	}
}

// newExportLists converts the library and the wishlist of one user for the export. Both lists are non-nil, so they
// encode as [] when they are empty.
func newExportLists(data database.ExportData) ([]exportLibraryGame, []exportWishlistGame) {
	library := make([]exportLibraryGame, 0, len(data.Library))
	for _, entry := range data.Library {
		library = append(library, newExportLibraryGame(entry))
	}

	wishlist := make([]exportWishlistGame, 0, len(data.Wishlist))
	for _, entry := range data.Wishlist {
		wishlist = append(wishlist, newExportWishlistGame(entry))
	}

	return library, wishlist
}

// newExportLibraryGame converts a library entry for the export.
func newExportLibraryGame(entry database.ExportGame) exportLibraryGame {
	copies := make([]exportCopy, 0, len(entry.Copies))
	for _, item := range entry.Copies {
		dlc := make([]exportDLC, 0, len(item.OwnedDLC))
		for _, d := range item.OwnedDLC {
			dlc = append(dlc, exportDLC{
				IGDBID: d.IgdbID,
				Title:  d.Title,
			})
		}
		copies = append(copies, exportCopy{
			Platform: exportPlatform{
				IGDBID: item.Platform.IgdbID,
				Name:   item.Platform.Name,
			},
			OwnedDLC: dlc,
		})
	}

	playthroughs := make([]exportPlaythrough, 0, len(entry.Playthroughs))
	for _, pt := range entry.Playthroughs {
		playthroughs = append(playthroughs, newExportPlaythrough(pt))
	}

	return exportLibraryGame{
		exportGame:   newExportGame(entry.Game),
		Status:       derefOrZero(entry.UserGame.Status),
		Rating:       entry.UserGame.Rating,
		Notes:        entry.UserGame.Notes,
		AddedAt:      entry.UserGame.AddedAt,
		Copies:       copies,
		Playthroughs: playthroughs,
	}
}

// newExportWishlistGame converts a wishlist entry for the export.
func newExportWishlistGame(entry database.ExportGame) exportWishlistGame {
	return exportWishlistGame{
		exportGame: newExportGame(entry.Game),
		AddedAt:    entry.UserGame.AddedAt,
	}
}

// newExportGame returns the catalog fields of game for the export.
func newExportGame(game dbgen.Game) exportGame {
	return exportGame{
		IGDBID:       game.IgdbID,
		Title:        game.Title,
		ReleasedOn:   exportDate(game.ReleasedAt),
		ParentIGDBID: game.ParentIgdbID,
	}
}

// newExportPlaythrough converts a playthrough for the export. Platform is nil for a playthrough without a platform.
func newExportPlaythrough(entry database.PlaythroughEntry) exportPlaythrough {
	var platform *exportPlatform
	if entry.PlatformIgdbID != nil {
		platform = &exportPlatform{IGDBID: *entry.PlatformIgdbID, Name: derefOrZero(entry.PlatformName)}
	}

	return exportPlaythrough{
		Name:       entry.Playthrough.Name,
		Platform:   platform,
		Outcome:    entry.Playthrough.Outcome,
		StartedOn:  exportDate(entry.Playthrough.StartedAt),
		FinishedOn: exportDate(entry.Playthrough.FinishedAt),
	}
}

// newExportGameLists converts the lists of one user for the export. The result and the games of each list are
// non-nil, so they encode as [] when they are empty.
func newExportGameLists(lists []database.ExportGameList) []exportGameList {
	result := make([]exportGameList, 0, len(lists))
	for _, list := range lists {
		games := make([]exportGameListGame, 0, len(list.Games))
		for _, item := range list.Games {
			games = append(games, exportGameListGame{
				exportGame: newExportGame(item.Game),
				AddedAt:    item.AddedAt,
			})
		}
		result = append(result, exportGameList{
			Name:        list.List.Name,
			Description: list.List.Description,
			Games:       games,
		})
	}
	return result
}

// exportDate formats a calendar date as YYYY-MM-DD in UTC, the time zone in which the database stores dates.
// Returns nil if t is nil.
func exportDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.DateOnly)
	return &s
}

// marshalExportJSON encodes v as JSON with an indent of two spaces and a final newline. It does not escape HTML
// characters, because the export is not HTML.
func marshalExportJSON(v any) ([]byte, error) {
	buf := &bytes.Buffer{}
	enc := json.NewEncoder(buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	if err != nil {
		return nil, fmt.Errorf("encode export: %w", err)
	}
	return buf.Bytes(), nil
}

// exportFilename returns the name of the export file, with the date of exportedAt in its own time zone:
// plank-2026-11-15.json.
func exportFilename(exportedAt time.Time) string {
	return "plank-" + exportedAt.Format(time.DateOnly) + ".json"
}

// exportAllFilename returns the name of the export file of all users, with the date of exportedAt in its own time
// zone: plank-all-users-2026-11-15.json.
func exportAllFilename(exportedAt time.Time) string {
	return "plank-all-users-" + exportedAt.Format(time.DateOnly) + ".json"
}
