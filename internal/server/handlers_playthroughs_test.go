package server

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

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
