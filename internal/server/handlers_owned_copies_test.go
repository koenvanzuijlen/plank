package server

import (
	"net/http"
	"strings"
	"testing"
)

const (
	testRemovePCPath  = "/games/1942/copies/6/remove"
	testRemovePS4Path = "/games/1942/copies/48/remove"
)

// addTestGamePS4 adds The Witcher 3 on PC and PS4 (48).
func addTestGamePS4(t *testing.T, server *Server) {
	t.Helper()
	addTestGame(t, server)
	if w := postForm(t, server, "/games/1942/library", "platform_id=48"); w.Code != http.StatusSeeOther {
		t.Fatalf("add to library status = %d, want %d", w.Code, http.StatusSeeOther)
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
		{"non-numeric game id", "/games/abc/copies/6/remove", http.StatusBadRequest},
		{"non-numeric platform id", "/games/1942/copies/abc/remove", http.StatusBadRequest},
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

func TestHandleAddOwnedCopyForm(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)

	w := getTestGamePage(t, server)
	assertBodyContains(t, w, `action="/games/1942/copies"`)
	assertBodyContains(t, w, `<option value="48">`)

	_, form, ok := strings.Cut(w.Body.String(), `action="/games/1942/copies"`)
	if !ok {
		t.Fatal("copies form not found")
	}
	form, _, _ = strings.Cut(form, "</form>")
	if strings.Contains(form, `value="6"`) {
		t.Errorf("copies form offers PC, which is already owned:\n%s", form)
	}
}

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
