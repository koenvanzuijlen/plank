package server

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

func TestHandleUpdateGameValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
	}{
		{"bad id", "/games/abc/details", "status=backlog&rating=10", http.StatusNotFound},
		{"no status", "/games/1942/details", "rating=10", http.StatusBadRequest},
		{"invalid status", "/games/1942/details", "status=invalid&rating=10", http.StatusBadRequest},
		{"low rating", "/games/1942/details", "status=backlog&rating=0", http.StatusBadRequest},
		{"high rating", "/games/1942/details", "status=backlog&rating=11", http.StatusBadRequest},
		{"invalid rating", "/games/1942/details", "status=backlog&rating=abc", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			w := postForm(t, server, tt.path, tt.body)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

func TestHandleUpdateGame(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/details", "status=completed&rating=9")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")
	details := getTestGame(t, server)
	if details.Status != "completed" {
		t.Errorf("status = %q, want %q", details.Status, "completed")
	}
	if details.Rating != 9 {
		t.Errorf("rating = %d, want %d", details.Rating, 9)
	}
}

func TestHandleUpdateGameNoRating(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/details", "status=completed&rating=")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")
	details := getTestGame(t, server)
	if details.Status != "completed" {
		t.Errorf("status = %q, want %q", details.Status, "completed")
	}
	if details.Rating != 0 {
		t.Errorf("rating = %d, want %d", details.Rating, 0)
	}
}

func TestHandleUpdateGameNotes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		notes string
		want  string
	}{
		{"trimmed", "  Buy the GOTY edition  ", "Buy the GOTY edition"},
		{"whitespace only", "   ", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			body := url.Values{"status": {"completed"}, "notes": {tt.notes}}.Encode()
			w := postForm(t, server, "/games/1942/details", body)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("update game status = %d, want %d", w.Code, http.StatusSeeOther)
			}
			if got := getTestGame(t, server).Notes; got != tt.want {
				t.Errorf("notes = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHandleUpdateGameNotesLength(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		notes string
		want  int
	}{
		{"over limit", strings.Repeat("a", maxNotesLength+1), http.StatusBadRequest},
		{"at limit", strings.Repeat("a", maxNotesLength), http.StatusSeeOther},
		{"multibyte at limit", strings.Repeat("é", maxNotesLength), http.StatusSeeOther},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			body := url.Values{"status": {"completed"}, "notes": {tt.notes}}.Encode()
			w := postForm(t, server, "/games/1942/details", body)
			if w.Code != tt.want {
				t.Errorf("update game status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func TestHandleUpdateGameWishlisted(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := postForm(t, server, "/games/1942/details", "status=completed&rating=9")
	if w.Code != http.StatusNotFound {
		t.Fatalf("update game status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

const (
	testRemovePCPath  = "/games/1942/copies/6/remove"
	testRemovePS4Path = "/games/1942/copies/48/remove"
)

func TestHandleAddOwnedCopy(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	getTestGamePage(t, server)

	w := postForm(t, server, "/games/1942/copies", "platform_id=48")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, `action="`+testRemovePCPath+`"`)
	assertBodyContains(t, w, `action="`+testRemovePS4Path+`"`)
}

func TestHandleAddOwnedCopyAlreadyOwned(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	getTestGamePage(t, server)

	w := postForm(t, server, "/games/1942/copies", "platform_id=6")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")
}

func TestHandleAddOwnedCopyValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		body string
		want int
	}{
		{"missing platform", "/games/1942/copies", "", http.StatusBadRequest},
		{"game not in library", "/games/1020/copies", "platform_id=48", http.StatusNotFound},
		{"platform not released for game", "/games/1942/copies", "platform_id=9", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)
			getTestGamePage(t, server)

			w := postForm(t, server, tt.path, tt.body)
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func TestHandleRemoveOwnedCopy(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGamePS4(t, server)

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, `action="`+testRemovePCPath+`"`)

	w = postForm(t, server, testRemovePCPath, "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")

	w = getTestGamePage(t, server)
	assertBodyNotContains(t, w, `action="`+testRemovePCPath+`"`)
	assertBodyContains(t, w, `action="`+testRemovePS4Path+`"`)
}

// TestHandleRemoveOnlyCopy checks that a game stays in the library after its last owned copy is removed.
func TestHandleRemoveOnlyCopy(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	if w := postForm(t, server, testRemovePCPath, ""); w.Code != http.StatusSeeOther {
		t.Fatalf("remove status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w := getPage(t, server, "/")
	assertBodyContains(t, w, `href="/games/1942"`)

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, "Not owned on any platform.")
}

func TestHandleRemoveOwnedCopyTwice(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGamePS4(t, server)

	for i := range 2 {
		w := postForm(t, server, testRemovePCPath, "")
		if w.Code != http.StatusSeeOther {
			t.Errorf("call %d status = %d, want %d", i+1, w.Code, http.StatusSeeOther)
		}
	}
}

func TestHandleRemoveOwnedCopyValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		want int
	}{
		{"non-numeric game id", "/games/abc/copies/6/remove", http.StatusNotFound},
		{"non-numeric platform id", "/games/1942/copies/abc/remove", http.StatusNotFound},
		{"game not in library", "/games/1020/copies/6/remove", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			w := postForm(t, server, tt.path, "")
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

// TestHandleSetDLCOwnedStatus checks that the ownership toggle redirects to the game page, and that the page then shows
// the DLC as owned.
func TestHandleSetDLCOwnedStatus(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGameWithDLCs(t, server)

	w := postForm(t, server, testDLCPath, "owned=true")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")

	w = getTestGamePage(t, server)
	assertBodyContains(t, w, `action="`+testDLCPath+`"`)
	assertBodyContains(t, w, `value="false" aria-pressed="true"`)
	assertBodyContains(t, w, "PC (Microsoft Windows) (1 DLC owned)")
}

func TestHandleSetDLCOwnedValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		body string
		want int
	}{
		{"invalid owned", testDLCPath, "owned=maybe", http.StatusBadRequest},
		{"non-numeric game id", "/games/abc/copies/6/dlcs/12503", "owned=true", http.StatusNotFound},
		{"non-numeric platform id", "/games/1942/copies/abc/dlcs/12503", "owned=true", http.StatusNotFound},
		{"non-numeric dlc id", "/games/1942/copies/6/dlcs/abc", "owned=true", http.StatusNotFound},
		{"unknown dlc", "/games/1942/copies/6/dlcs/999999", "owned=true", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGameWithDLCs(t, server)

			w := postForm(t, server, tt.path, tt.body)
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func TestCopySummary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		dlcs []database.CopyDLC
		want string
	}{
		{"no DLC", nil, "PC"},
		{"none owned", []database.CopyDLC{{Owned: false}, {Owned: false}}, "PC"},
		{"one owned", []database.CopyDLC{{Owned: true}, {Owned: false}}, "PC (1 DLC owned)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := copySummary("PC", tt.dlcs); got != tt.want {
				t.Errorf("copySummary(%q, %v) = %q, want %q", "PC", tt.dlcs, got, tt.want)
			}
		})
	}
}

func TestDLCTitle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		parentTitle string
		title       string
		want        string
	}{
		{"dash", "The Witcher 3: Wild Hunt", "The Witcher 3: Wild Hunt - Hearts of Stone", "Hearts of Stone"},
		{"colon", "Elden Ring", "Elden Ring: Shadow of the Erdtree", "Shadow of the Erdtree"},
		{"en dash", "Hades", "Hades – Bonus", "Bonus"},
		{"no prefix", "The Witcher 3: Wild Hunt", "Thronebreaker", "Thronebreaker"},
		{"same title", "Doom", "Doom", "Doom"},
		{"longer word", "Doom", "Doomsday", "Doomsday"},
		{"separator only", "Doom", "Doom -", "Doom -"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dlcTitle(tt.parentTitle, tt.title); got != tt.want {
				t.Errorf("dlcTitle(%q, %q) = %q, want %q", tt.parentTitle, tt.title, got, tt.want)
			}
		})
	}
}

func TestHandleStartPlaythrough(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/playthroughs", "platform=6&name=First+run")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	details := getTestGame(t, server)
	playthrough := onlyPlaythrough(t, details)
	id := strconv.FormatInt(playthrough.Playthrough.ID, 10)
	assertLocation(t, w, "/games/1942#playthrough-"+id)

	page := getGamePage(t, server, 1942)
	assertBodyContains(t, page, `id="playthrough-`+id+`"`)
	assertBodyContains(t, page, `id="playthroughs"`)

	if playthrough.Playthrough.Name == nil || *playthrough.Playthrough.Name != "First run" {
		t.Errorf("name = %v, want %q", derefOrNil(playthrough.Playthrough.Name), "First run")
	}
	if playthrough.PlatformName == nil || *playthrough.PlatformName != "PC (Microsoft Windows)" {
		t.Errorf("platform name = %v, want %q", derefOrNil(playthrough.PlatformName), "PC (Microsoft Windows)")
	}
	if details.Status != "playing" {
		t.Errorf("status = %q, want %q", details.Status, "playing")
	}
}

// TestHandleStartPlaythroughUserDate checks that the start date is "today" in the time zone of the user. The server
// clock is fixed at 11:30 UTC, so the zones on both sides of the date line get a different date.
func TestHandleStartPlaythroughUserDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		timeZone string
		want     string
	}{
		{timeZone: "Pacific/Kiritimati", want: "2026-11-16"}, // UTC+14
		{timeZone: "Etc/GMT+12", want: "2026-11-14"},         // UTC−12: the sign of the Etc zones is inverted.
		{timeZone: "Europe/Amsterdam", want: "2026-11-15"},   // UTC+1
	}

	for _, tt := range tests {
		t.Run(tt.timeZone, func(t *testing.T) {
			server := newTestServer(t)
			server.now = func() time.Time { return time.Date(2026, 11, 15, 11, 30, 0, 0, time.UTC) }
			if err := server.store.SetUserTimeZone(t.Context(), testUserID, &tt.timeZone); err != nil {
				t.Fatalf("SetUserTimeZone() failed: %v", err)
			}
			addTestGame(t, server)

			w := postForm(t, server, "/games/1942/playthroughs", "platform=6")
			if w.Code != http.StatusSeeOther {
				t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
			}

			startedAt := onlyPlaythrough(t, getTestGame(t, server)).Playthrough.StartedAt
			if startedAt == nil {
				t.Fatal("StartedAt = nil, want a date")
			}
			if got := startedAt.Format(time.DateOnly); got != tt.want {
				t.Errorf("StartedAt = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHandleStartPlaythroughBlankName(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := postForm(t, server, "/games/1942/playthroughs", "name=++")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	details := getTestGame(t, server)
	if name := onlyPlaythrough(t, details).Playthrough.Name; name != nil {
		t.Errorf("name = %v, want %v", derefOrNil(name), nil)
	}
}

func TestHandleStartPlaythroughValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
	}{
		{"non-numeric platform", "platform=abc"},
		{"unknown platform", "platform=9999"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addTestGame(t, server)

			w := postForm(t, server, "/games/1942/playthroughs", tt.body)
			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestHandleStartPlaythroughNotInLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	w := postForm(t, server, "/games/1942/playthroughs", "")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestHandleStartPlaythroughDLC checks that a playthrough of a DLC can use a platform on which the user owns the DLC.
func TestHandleStartPlaythroughDLC(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	fake := addTestGameWithDLCs(t, server)

	if w := postForm(t, server, testDLCPath, "owned=true"); w.Code != http.StatusSeeOther {
		t.Fatalf("own status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	if w := postAddTestDLC(t, server, fake); w.Code != http.StatusSeeOther {
		t.Fatalf("add dlc to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w := postForm(t, server, "/games/12503/playthroughs", "platform=6")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("start playthrough status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	dlc, err := server.store.GetGame(t.Context(), testUserID, 12503)
	if err != nil {
		t.Fatalf("GetGame(12503) failed: %v", err)
	}
	assertLocation(t, w, "/games/12503#playthrough-"+strconv.FormatInt(onlyPlaythrough(t, dlc).Playthrough.ID, 10))

	w = getGamePage(t, server, 12503)
	assertBodyContains(t, w, "<span>PC (Microsoft Windows)</span>")
	assertBodyContains(t, w, `Ownership of this DLC is managed on the page of <a href="/games/1942">`)
	assertBodyNotContains(t, w, "Not owned on any platform.")
}

// TestHandleStartPlaythroughWishlisted checks that a game that is only on the wishlist gets a 404.
func TestHandleStartPlaythroughWishlisted(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := postForm(t, server, "/games/1942/playthroughs", "")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandleUpdatePlaythrough(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	// Finishing a playthrough requires an outcome other than playing.
	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID, 10)
	w := postForm(t, server, path+"/outcome", "outcome=completed")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("set outcome status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	form := url.Values{
		"platform":    {"6"},
		"name":        {"  Second run  "},
		"started_at":  {"2026-01-02"},
		"finished_at": {"2026-03-04"},
	}.Encode()
	w = postForm(t, server, path, form)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942#playthrough-"+strconv.FormatInt(playthroughID, 10))

	details := getTestGame(t, server)
	playthrough := onlyPlaythrough(t, details)
	if playthrough.PlatformName == nil || *playthrough.PlatformName != "PC (Microsoft Windows)" {
		t.Errorf("platform name = %v, want %q", derefOrNil(playthrough.PlatformName), "PC (Microsoft Windows)")
	}
	if playthrough.Playthrough.Name == nil || *playthrough.Playthrough.Name != "Second run" {
		t.Errorf("name = %v, want %q", derefOrNil(playthrough.Playthrough.Name), "Second run")
	}
	wantStarted := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if got := playthrough.Playthrough.StartedAt; got == nil || !got.Equal(wantStarted) {
		t.Errorf("started at = %v, want %v", derefOrNil(got), wantStarted)
	}
	wantFinished := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	if got := playthrough.Playthrough.FinishedAt; got == nil || !got.Equal(wantFinished) {
		t.Errorf("finished at = %v, want %v", derefOrNil(got), wantFinished)
	}
}

func TestHandleUpdatePlaythroughClearsFields(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "First run", "6")

	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID, 10)
	w := postForm(t, server, path, "name=&platform=")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	details := getTestGame(t, server)
	playthrough := onlyPlaythrough(t, details)
	if playthrough.Playthrough.Name != nil {
		t.Errorf("name = %v, want %v", derefOrNil(playthrough.Playthrough.Name), nil)
	}
	if playthrough.Playthrough.PlatformID != nil {
		t.Errorf("platform id = %v, want %v", derefOrNil(playthrough.Playthrough.PlatformID), nil)
	}
	if playthrough.PlatformName != nil {
		t.Errorf("platform name = %v, want %v", derefOrNil(playthrough.PlatformName), nil)
	}
}

func TestHandleUpdatePlaythroughValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
	}{
		{"invalid start date", "started_at=02-01-2026"},
		{"invalid finish date", "finished_at=not-a-date"},
		{"finished on playing playthrough", "started_at=2026-01-02&finished_at=2026-03-04"},
		{"unknown platform", "platform=9999"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			playthroughID := startTestPlaythrough(t, server, "", "")

			path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID, 10)
			w := postForm(t, server, path, tt.body)
			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestHandleUpdatePlaythroughFinishedBeforeStarted(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID, 10)
	w := postForm(t, server, path+"/outcome", "outcome=completed")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("set outcome status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	w = postForm(t, server, path, "started_at=2026-03-04&finished_at=2026-01-02")
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandleUpdatePlaythroughUnknownPlaythrough(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID+1, 10)
	w := postForm(t, server, path, "name=Other")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandleSetPlaythroughOutcome(t *testing.T) {
	t.Parallel()
	tests := []string{"completed", "abandoned", "retired"}

	for _, outcome := range tests {
		t.Run(outcome, func(t *testing.T) {
			server := newTestServer(t)
			playthroughID := startTestPlaythrough(t, server, "", "")

			path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID, 10) + "/outcome"
			w := postForm(t, server, path, "outcome="+outcome)
			if w.Code != http.StatusSeeOther {
				t.Fatalf("set outcome status = %d, want %d", w.Code, http.StatusSeeOther)
			}
			assertLocation(t, w, "/games/1942#playthrough-"+strconv.FormatInt(playthroughID, 10))

			details := getTestGame(t, server)
			if string(details.Status) != outcome {
				t.Errorf("status = %q, want %q", details.Status, outcome)
			}
			if got := onlyPlaythrough(t, details).Playthrough.Outcome; got != outcome {
				t.Errorf("outcome = %q, want %q", got, outcome)
			}
		})
	}
}

func TestHandleSetPlaythroughOutcomeBackToPlaying(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID, 10) + "/outcome"
	for _, outcome := range []string{"completed", "playing"} {
		w := postForm(t, server, path, "outcome="+outcome)
		if w.Code != http.StatusSeeOther {
			t.Fatalf("set outcome %q status = %d, want %d", outcome, w.Code, http.StatusSeeOther)
		}
	}

	details := getTestGame(t, server)
	if got := onlyPlaythrough(t, details).Playthrough.Outcome; got != "playing" {
		t.Errorf("outcome = %q, want %q", got, "playing")
	}
}

func TestHandleSetPlaythroughOutcomeValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
	}{
		{"invalid outcome", "/games/1942/playthroughs/{id}/outcome", "outcome=invalid", http.StatusBadRequest},
		{"non-numeric playthrough id", "/games/1942/playthroughs/abc/outcome", "outcome=completed", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			playthroughID := startTestPlaythrough(t, server, "", "")

			path := strings.ReplaceAll(tt.path, "{id}", strconv.FormatInt(playthroughID, 10))
			w := postForm(t, server, path, tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

func TestHandleSetPlaythroughOutcomeUnknownPlaythrough(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID+1, 10) + "/outcome"
	w := postForm(t, server, path, "outcome=completed")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHandleDeletePlaythrough(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID, 10) + "/delete"
	w := postForm(t, server, path, "")
	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942#playthroughs")

	details := getTestGame(t, server)
	if len(details.Playthroughs) != 0 {
		t.Errorf("playthroughs = %v, want empty", details.Playthroughs)
	}
}

func TestHandleDeletePlaythroughUnknown(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	playthroughID := startTestPlaythrough(t, server, "", "")

	path := "/games/1942/playthroughs/" + strconv.FormatInt(playthroughID+1, 10) + "/delete"
	w := postForm(t, server, path, "")
	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942#playthroughs")

	details := getTestGame(t, server)
	if len(details.Playthroughs) != 1 {
		t.Errorf("playthroughs = %v, want 1", details.Playthroughs)
	}
}

func TestHandleDeletePlaythroughInvalid(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	_ = startTestPlaythrough(t, server, "", "")

	path := "/games/1942/playthroughs/abc/delete"
	w := postForm(t, server, path, "")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}

	details := getTestGame(t, server)
	if len(details.Playthroughs) != 1 {
		t.Errorf("playthroughs = %v, want 1", details.Playthroughs)
	}
}

// The test platforms have different internal IDs and IGDB IDs, so a test fails if the code mixes up the two IDs.
var (
	testPlatformPC     = dbgen.Platform{ID: 1, IgdbID: 6, Name: "PC"}
	testPlatformSwitch = dbgen.Platform{ID: 2, IgdbID: 130, Name: "Switch"}
	testPlatformXbox   = dbgen.Platform{ID: 3, IgdbID: 49, Name: "Xbox"}
)

// TestPlaythroughPlatformOptions checks that the platform options are the owned platforms, plus the platform of the
// playthrough if it is not owned.
func TestPlaythroughPlatformOptions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		owned []dbgen.Platform
		entry database.PlaythroughEntry
		want  []int64
	}{
		{
			name:  "no platform",
			owned: []dbgen.Platform{testPlatformPC},
			entry: database.PlaythroughEntry{},
			want:  []int64{6},
		},
		{
			name:  "owned platform",
			owned: []dbgen.Platform{testPlatformPC, testPlatformSwitch},
			entry: platformEntry(testPlatformSwitch),
			want:  []int64{6, 130},
		},
		{
			name:  "platform not owned",
			owned: []dbgen.Platform{testPlatformPC},
			entry: platformEntry(testPlatformSwitch),
			want:  []int64{6, 130},
		},
		{
			name:  "nothing owned",
			owned: nil,
			entry: platformEntry(testPlatformSwitch),
			want:  []int64{130},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []int64
			for _, p := range playthroughPlatformOptions(tt.owned, tt.entry) {
				got = append(got, p.IgdbID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("playthroughPlatformOptions() IGDB IDs = %v, want %v", got, tt.want)
			}
		})
	}
}

// platformEntry returns a playthrough entry that points at the given platform.
func platformEntry(p dbgen.Platform) database.PlaythroughEntry {
	return database.PlaythroughEntry{
		Playthrough:    dbgen.Playthrough{PlatformID: new(p.ID)},
		PlatformName:   new(p.Name),
		PlatformIgdbID: new(p.IgdbID),
	}
}

// TestPlaythroughPlatformOptionsKeepsOwned checks that a call does not change the result of an earlier call when owned
// has spare capacity. Without a copy, both results share the backing array of owned.
func TestPlaythroughPlatformOptionsKeepsOwned(t *testing.T) {
	t.Parallel()
	owned := make([]dbgen.Platform, 1, 2)
	owned[0] = testPlatformPC

	first := playthroughPlatformOptions(owned, platformEntry(testPlatformSwitch))
	playthroughPlatformOptions(owned, platformEntry(testPlatformXbox))

	if len(first) != 2 {
		t.Fatalf("len(first) = %d, want 2", len(first))
	}
	if first[1].IgdbID != 130 {
		t.Errorf("first[1].IgdbID = %d, want %d", first[1].IgdbID, 130)
	}
}

func TestOutcomeLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		outcome string
		want    string
	}{
		{"playing", "In progress"},
		{"completed", "Completed"},
		{"abandoned", "Abandoned"},
		{"retired", "Retired"},
	}

	for _, tt := range tests {
		t.Run(tt.outcome, func(t *testing.T) {
			if got := outcomeLabel(tt.outcome); got != tt.want {
				t.Errorf("outcomeLabel(%q) = %q, want %q", tt.outcome, got, tt.want)
			}
		})
	}
}

func TestHandleAddWishlistedGameToLibrary(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	wishlistTestGame(t, server)

	w := postForm(t, server, "/games/1942/library", "platform_id=6")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	assertLocation(t, w, "/games/1942")

	details := getTestGame(t, server)
	if details.Wishlisted {
		t.Error("Wishlisted = true, want false")
	}
	if details.Status != "backlog" {
		t.Errorf("Status = %q, want %q", details.Status, "backlog")
	}
}
