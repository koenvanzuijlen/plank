package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestHandleExportJSON checks that the download contains the library, the wishlist and the lists of the user, and that
// its file name has the date in the time zone of the user.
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
	setExportTime(t, server)

	w = getPage(t, server, "/settings/export.json")

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json; charset=utf-8")
	}
	disposition := w.Header().Get("Content-Disposition")
	if want := "attachment; filename=plank-2026-12-03.json"; disposition != want {
		t.Errorf("Content-Disposition = %q, want %q", disposition, want)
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

// setExportTime sets the clock of server to 23:30 UTC on 2 December 2026, and the time zone of the test user to
// Europe/Amsterdam. The date of the user is then 3 December.
func setExportTime(t *testing.T, server *Server) {
	t.Helper()
	if err := server.store.SetUserTimeZone(t.Context(), testUserID, new("Europe/Amsterdam")); err != nil {
		t.Fatalf("SetUserTimeZone() failed: %v", err)
	}
	server.now = func() time.Time { return time.Date(2026, 12, 2, 23, 30, 0, 0, time.UTC) }
}

// TestHandleExportAllJSON checks that the download of all users holds every user with the own data, and no password
// hash. A user without data has empty lists, not null. The file name has the date in the time zone of the admin.
func TestHandleExportAllJSON(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	addSignedInUser(t, server, "anna")
	setExportTime(t, server)

	w := getPage(t, server, "/admin/export.json")

	disposition := w.Header().Get("Content-Disposition")
	if want := "attachment; filename=plank-all-users-2026-12-03.json"; disposition != want {
		t.Errorf("Content-Disposition = %q, want %q", disposition, want)
	}
	if strings.Contains(w.Body.String(), "$argon2id$") {
		t.Errorf("export body contains a password hash")
	}
	assertBodyContains(t, w, `"format_version": 1, "plank_version": "0.0.0-test"`)
	assertBodyContains(t, w, `"library": []`)
	assertBodyContains(t, w, `"wishlist": []`)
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
