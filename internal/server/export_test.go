package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestHandleExportJSON checks that the download contains the library, the wishlist and the lists of the user.
func TestHandleExportJSON(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	server.igdbClient = &fakeIGDB{game: loadIGDBGames(t, "games_search.json")[0]}
	w := postForm(t, server, "/games/194662/wishlist", "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("wishlist status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	addTestGame(t, server)
	addToTestGameList(t, server, createTestGameList(t, server, "RPGs"))

	w = getPage(t, server, "/settings/export.json")

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json; charset=utf-8")
	}
	disposition := w.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disposition, "attachment; filename=plank-") || !strings.HasSuffix(disposition, ".json") {
		t.Errorf("Content-Disposition = %q, want prefix %q and suffix %q",
			disposition, "attachment; filename=plank-", ".json")
	}

	var file exportFile
	err := json.Unmarshal(w.Body.Bytes(), &file)
	if err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if len(file.Library) != 1 {
		t.Fatalf("len(Library) = %d, want %d", len(file.Library), 1)
	}
	if len(file.Wishlist) != 1 {
		t.Fatalf("len(Wishlist) = %d, want %d", len(file.Wishlist), 1)
	}
	if len(file.Library[0].Copies) != 1 {
		t.Fatalf("len(Library[0].Copies) = %d, want %d", len(file.Library[0].Copies), 1)
	}

	if file.FormatVersion != 1 {
		t.Errorf("FormatVersion = %d, want %d", file.FormatVersion, 1)
	}
	if file.AppVersion != testVersion {
		t.Errorf("AppVersion = %q, want %q", file.AppVersion, testVersion)
	}
	if file.Library[0].IGDBID != 1942 {
		t.Errorf("Library[0].IGDBID = %d, want %d", file.Library[0].IGDBID, 1942)
	}
	if file.Library[0].Status != "backlog" {
		t.Errorf("Library[0].Status = %q, want %q", file.Library[0].Status, "backlog")
	}
	if file.Library[0].Copies[0].Platform.IGDBID != 6 {
		t.Errorf("Library[0].Copies[0].Platform.IGDBID = %d, want %d", file.Library[0].Copies[0].Platform.IGDBID, 6)
	}
	if file.Wishlist[0].IGDBID != 194662 {
		t.Errorf("Wishlist[0].IGDBID = %d, want %d", file.Wishlist[0].IGDBID, 194662)
	}

	if len(file.Lists) != 1 {
		t.Fatalf("len(Lists) = %d, want %d", len(file.Lists), 1)
	}
	if file.Lists[0].Name != "RPGs" {
		t.Errorf("Lists[0].Name = %q, want %q", file.Lists[0].Name, "RPGs")
	}
	if len(file.Lists[0].Games) != 1 {
		t.Fatalf("len(Lists[0].Games) = %d, want %d", len(file.Lists[0].Games), 1)
	}
	if file.Lists[0].Games[0].IGDBID != 1942 {
		t.Errorf("Lists[0].Games[0].IGDBID = %d, want %d", file.Lists[0].Games[0].IGDBID, 1942)
	}
}

func TestHandleExportJSONDatabaseError(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	// Simulate a database failure by closing the database connection.
	_ = server.store.Close()

	w := sendRequest(t, server, http.MethodGet, "/settings/export.json", "")

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

// TestHandleExportAllJSON checks that the download of all users holds every user with the own data, and no password
// hash.
func TestHandleExportAllJSON(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	addSignedInUser(t, server, "anna")

	w := getPage(t, server, "/admin/export.json")

	disposition := w.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disposition, "attachment; filename=plank-all-users-") {
		t.Errorf("Content-Disposition = %q, want prefix %q", disposition, "attachment; filename=plank-all-users-")
	}
	if strings.Contains(w.Body.String(), "$argon2id$") {
		t.Errorf("export body contains a password hash")
	}
	assertBodyContains(t, w, `"lists": []`)

	var file exportAllFile
	if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if len(file.Users) != 2 {
		t.Fatalf("len(Users) = %d, want %d", len(file.Users), 2)
	}

	wants := []struct {
		username    string
		role        string
		libraryLen  int
		wishlistLen int
	}{
		{"admin", "admin", 1, 0},
		{"anna", "user", 0, 0},
	}
	for i, want := range wants {
		got := file.Users[i]
		if got.Username != want.username {
			t.Errorf("Users[%d].Username = %q, want %q", i, got.Username, want.username)
		}
		if got.Role != want.role {
			t.Errorf("Users[%d].Role = %q, want %q", i, got.Role, want.role)
		}
		if len(got.Library) != want.libraryLen {
			t.Errorf("len(Users[%d].Library) = %d, want %d", i, len(got.Library), want.libraryLen)
		}
		if len(got.Wishlist) != want.wishlistLen {
			t.Errorf("len(Users[%d].Wishlist) = %d, want %d", i, len(got.Wishlist), want.wishlistLen)
		}
	}
}

// TestHandleSettingsExport checks that every signed-in user can open the export page of the settings, and that the
// page links to the download of the own export.
func TestHandleSettingsExport(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		asUser     bool
		wantStatus int
	}{
		{"admin", false, http.StatusOK},
		{"user", true, http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			var w *httptest.ResponseRecorder
			if tt.asUser {
				_, cookie := addSignedInUser(t, server, "anna")
				w = sendRequest(t, server, http.MethodGet, "/settings/export", "", cookie)
			} else {
				w = getPage(t, server, "/settings/export")
			}

			if w.Code != tt.wantStatus {
				t.Fatalf("GET /settings/export status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertBodyContains(t, w, `href="/settings/export.json"`)
		})
	}
}

// TestHandleAdminExport checks that the export page links to the download of all users.
func TestHandleAdminExport(t *testing.T) {
	t.Parallel()
	w := getPage(t, newTestServer(t), "/admin/export")

	if w.Code != http.StatusOK {
		t.Fatalf("GET /admin/export status = %d, want %d", w.Code, http.StatusOK)
	}
	assertBodyContains(t, w, `href="/admin/export.json"`)
}

// TestAdminExportForbidden checks that a user who is not an admin gets a 403 on the export routes of the admin.
func TestAdminExportForbidden(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path       string
		wantStatus int
	}{
		{"/admin/export.json", http.StatusForbidden},
		{"/admin/export", http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			server := newTestServer(t)
			_, cookie := addSignedInUser(t, server, "anna")

			w := sendRequest(t, server, http.MethodGet, tt.path, "", cookie)
			if w.Code != tt.wantStatus {
				t.Errorf("GET %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
		})
	}
}

// TestExportJSON checks the exact format of the export file: time zone and truncation, null values, empty lists,
// embedded fields, HTML characters, key names and the lists.
func TestExportJSON(t *testing.T) {
	t.Parallel()
	exportedAt := time.Date(2026, 11, 15, 9, 50, 1, 500_000_000, time.FixedZone("CET", 3600))
	date := func(year int, month time.Month, day int) *time.Time {
		d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
		return &d
	}

	data := database.ExportData{
		Library: []database.ExportGame{
			{
				Game: dbgen.Game{
					IgdbID:     1942,
					Title:      "The Witcher 3: Wild Hunt",
					ReleasedAt: date(2015, time.May, 19),
				},
				UserGame: dbgen.UserGame{
					Status:  new("completed"),
					Rating:  new(int64(9)),
					Notes:   new("Story & side quests"),
					AddedAt: time.Date(2024, 1, 2, 10, 0, 0, 0, time.UTC),
				},
				Copies: []database.ExportCopy{
					{
						Platform: dbgen.Platform{IgdbID: 6, Name: "PC (Microsoft Windows)"},
						OwnedDLC: []dbgen.Game{
							{IgdbID: 12503, Title: "The Witcher 3: Wild Hunt - Blood and Wine"},
						},
					},
					{
						Platform: dbgen.Platform{IgdbID: 48, Name: "PlayStation 4"},
						OwnedDLC: nil,
					},
				},
				Playthroughs: []database.PlaythroughEntry{
					{
						Playthrough: dbgen.Playthrough{
							Outcome: "completed",
							// 2024-01-03 23:00 in UTC. The export converts dates to UTC.
							StartedAt:  new(time.Date(2024, 1, 4, 1, 0, 0, 0, time.FixedZone("CEST", 2*3600))),
							FinishedAt: date(2024, time.March, 1),
						},
						PlatformName:   new("PC (Microsoft Windows)"),
						PlatformIgdbID: new(int64(6)),
					},
				},
			},
			{
				Game: dbgen.Game{
					IgdbID:       12503,
					Title:        "The Witcher 3: Wild Hunt - Blood and Wine",
					ParentIgdbID: new(int64(1942)),
				},
				UserGame: dbgen.UserGame{
					Status:  new("backlog"),
					AddedAt: time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
				},
				Copies: nil,
				Playthroughs: []database.PlaythroughEntry{
					{
						Playthrough: dbgen.Playthrough{Name: new("New Game+"), Outcome: "playing"},
					},
				},
			},
		},
		Wishlist: []database.ExportGame{
			{
				Game: dbgen.Game{
					IgdbID:     194662,
					Title:      "Example Wish Game",
					ReleasedAt: date(2027, time.March, 1),
				},
				UserGame: dbgen.UserGame{
					Wishlisted: true,
					AddedAt:    time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC),
				},
			},
		},
		Lists: []database.ExportGameList{
			{
				List: dbgen.GameList{Name: "Co-op & friends"},
				Games: []database.ExportGameListGame{
					{
						AddedAt: time.Date(2024, 6, 1, 8, 0, 0, 0, time.UTC),
						Game:    dbgen.Game{IgdbID: 1942, Title: "The Witcher 3: Wild Hunt", ReleasedAt: date(2015, time.May, 19)},
					},
				},
			},
			{List: dbgen.GameList{Name: "Short games", Description: new("Under 10 hours")}},
		},
	}

	want := `{
  "format_version": 1,
  "plank_version": "1.1.0",
  "exported_at": "2026-11-15T08:50:01Z",
  "library": [
    {
      "igdb_id": 1942,
      "title": "The Witcher 3: Wild Hunt",
      "released_on": "2015-05-19",
      "parent_igdb_id": null,
      "status": "completed",
      "rating": 9,
      "notes": "Story & side quests",
      "added_at": "2024-01-02T10:00:00Z",
      "copies": [
        {
          "platform": {
            "igdb_id": 6,
            "name": "PC (Microsoft Windows)"
          },
          "owned_dlc": [
            {
              "igdb_id": 12503,
              "title": "The Witcher 3: Wild Hunt - Blood and Wine"
            }
          ]
        },
        {
          "platform": {
            "igdb_id": 48,
            "name": "PlayStation 4"
          },
          "owned_dlc": []
        }
      ],
      "playthroughs": [
        {
          "name": null,
          "platform": {
            "igdb_id": 6,
            "name": "PC (Microsoft Windows)"
          },
          "outcome": "completed",
          "started_on": "2024-01-03",
          "finished_on": "2024-03-01"
        }
      ]
    },
    {
      "igdb_id": 12503,
      "title": "The Witcher 3: Wild Hunt - Blood and Wine",
      "released_on": null,
      "parent_igdb_id": 1942,
      "status": "backlog",
      "rating": null,
      "notes": null,
      "added_at": "2024-02-01T00:00:00Z",
      "copies": [],
      "playthroughs": [
        {
          "name": "New Game+",
          "platform": null,
          "outcome": "playing",
          "started_on": null,
          "finished_on": null
        }
      ]
    }
  ],
  "wishlist": [
    {
      "igdb_id": 194662,
      "title": "Example Wish Game",
      "released_on": "2027-03-01",
      "parent_igdb_id": null,
      "added_at": "2024-05-01T12:00:00Z"
    }
  ],
  "lists": [
    {
      "name": "Co-op & friends",
      "description": null,
      "games": [
        {
          "igdb_id": 1942,
          "title": "The Witcher 3: Wild Hunt",
          "released_on": "2015-05-19",
          "parent_igdb_id": null,
          "added_at": "2024-06-01T08:00:00Z"
        }
      ]
    },
    {
      "name": "Short games",
      "description": "Under 10 hours",
      "games": []
    }
  ]
}
`

	got, err := marshalExportJSON(newExportFile(data, "1.1.0", exportedAt))
	if err != nil {
		t.Fatalf("marshalExportJSON() failed: %v", err)
	}
	if string(got) != want {
		t.Errorf("marshalExportJSON() = %s, want %s", got, want)
	}
}

// TestNewExportListsEmpty checks that a user without games gets empty lists, not nil lists, so the export file holds []
// and not null.
func TestNewExportListsEmpty(t *testing.T) {
	t.Parallel()
	library, wishlist := newExportLists(database.ExportData{})

	if library == nil || len(library) != 0 {
		t.Errorf("newExportLists() library = %#v, want empty and non-nil", library)
	}
	if wishlist == nil || len(wishlist) != 0 {
		t.Errorf("newExportLists() wishlist = %#v, want empty and non-nil", wishlist)
	}
}

// TestNewExportGameListsEmpty checks that a user without lists gets an empty list, not a nil list, so the export file
// holds [] and not null.
func TestNewExportGameListsEmpty(t *testing.T) {
	t.Parallel()
	got := newExportGameLists(nil)

	if got == nil || len(got) != 0 {
		t.Errorf("newExportGameLists(nil) = %#v, want empty and non-nil", got)
	}
}

// TestExportFilename checks that the file name uses the date in the time zone of the export time.
func TestExportFilename(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		exportedAt time.Time
		want       string
	}{
		{"zone ahead of UTC", time.Date(2026, 11, 15, 0, 30, 0, 0, time.FixedZone("CET", 3600)), "plank-2026-11-15.json"},
		{"UTC", time.Date(2026, 1, 2, 23, 59, 0, 0, time.UTC), "plank-2026-01-02.json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exportFilename(tt.exportedAt)
			if got != tt.want {
				t.Errorf("exportFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestExportAllFilename checks that the file name of the export of all users uses the date in the time zone of the
// export time, not the date in UTC.
func TestExportAllFilename(t *testing.T) {
	t.Parallel()
	cet := time.FixedZone("CET", 3600)
	tests := []struct {
		name       string
		exportedAt time.Time
		want       string
	}{
		{"late in the day", time.Date(2026, 11, 15, 23, 30, 0, 0, cet), "plank-all-users-2026-11-15.json"},
		{"next day in CET, previous day in UTC", time.Date(2026, 11, 16, 0, 30, 0, 0, cet), "plank-all-users-2026-11-16.json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exportAllFilename(tt.exportedAt)
			if got != tt.want {
				t.Errorf("exportAllFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}
