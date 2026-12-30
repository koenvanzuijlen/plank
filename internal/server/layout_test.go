package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// TestLayoutStaticFiles checks that a page links the styles and the script with their content hash, and that both links
// work.
func TestLayoutStaticFiles(t *testing.T) {
	t.Parallel()
	server := newSignedOutTestServer(t)
	w := getPage(t, server, "/sign-in")

	for _, name := range []string{"css/app.css", "js/app.js"} {
		url := staticURL(name)
		assertBodyContains(t, w, `"`+url+`"`)
		if got := sendRequest(t, server, http.MethodGet, url, "").Code; got != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", url, got, http.StatusOK)
		}
	}
}

// TestLayoutTheme checks the data-theme attribute of the html element. A signed-in user gets the stored theme on every
// page. A page without a user gets the theme "system".
func TestLayoutTheme(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		signedOut bool
		stored    database.Theme
		path      string
		want      string
	}{
		{"default", false, "", "/settings/account", `<html lang="en" data-theme="system">`},
		{"dark", false, database.ThemeDark, "/settings/account", `<html lang="en" data-theme="dark">`},
		{"signed out", true, "", "/sign-in", `<html lang="en" data-theme="system">`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var server *Server
			if tt.signedOut {
				server = newSignedOutTestServer(t)
			} else {
				server = newTestServer(t)
			}
			if tt.stored != "" {
				if err := server.store.SetUserTheme(t.Context(), testUserID, tt.stored); err != nil {
					t.Fatalf("SetUserTheme() failed: %v", err)
				}
			}

			w := getPage(t, server, tt.path)
			assertBodyContains(t, w, tt.want)
		})
	}
}

// TestMenuBar tests what the menu bar shows to a signed-in user and to a signed-out visitor.
func TestMenuBar(t *testing.T) {
	t.Parallel()
	t.Run("signed in", func(t *testing.T) {
		server := newTestServer(t)
		server.now = func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }
		w := getPage(t, server, "/library")
		assertBodyContains(t, w, `popovertarget="account-menu"`)
		assertBodyContains(t, w, "admin")
		assertBodyContains(t, w, `action="/sign-out"`)
		assertBodyNotContains(t, w, `href="/settings/export.json"`)
		assertBodyContains(t, w, `href="/admin/users"`)
		assertBodyContains(t, w, `href="/lists"`)
		assertBodyContains(t, w, `href="/stats/2026"`)
	})

	t.Run("signed in as user", func(t *testing.T) {
		server := newTestServer(t)
		_, cookie := addSignedInUser(t, server, "anna")
		w := sendRequest(t, server, http.MethodGet, "/library", "", cookie)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /library status = %d, want %d", w.Code, http.StatusOK)
		}
		assertBodyContains(t, w, `popovertarget="account-menu"`)
		assertBodyContains(t, w, `aria-label="Account: anna"`)
		assertBodyNotContains(t, w, `href="/admin/users"`)
	})

	t.Run("signed out", func(t *testing.T) {
		w := sendRequest(t, newSignedOutTestServer(t), http.MethodGet, "/sign-in", "", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /sign-in status = %d, want %d", w.Code, http.StatusOK)
		}
		assertBodyContains(t, w, `class="menu-bar__brand"`)
		assertBodyContains(t, w, `<span class="visually-hidden">Plank</span>`)
		assertBodyNotContains(t, w, `href="/library"`)
		assertBodyNotContains(t, w, `class="search-form"`)
	})
}

// TestSubmenuCurrentPage checks that each settings page and each admin page marks only its own tab of the submenu as
// the current page.
func TestSubmenuCurrentPage(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	settingsTabs := []string{"/settings/account", "/settings/preferences", "/settings/export"}
	adminTabs := []string{"/admin/users", "/admin/export", "/admin/tasks"}

	tests := []struct {
		path string
		tabs []string
	}{
		{"/settings/account", settingsTabs},
		{"/settings/preferences", settingsTabs},
		{"/settings/export", settingsTabs},
		{"/admin/users", adminTabs},
		{"/admin/export", adminTabs},
		{"/admin/tasks", adminTabs},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, server, tt.path)
			for _, tab := range tt.tabs {
				if tab == tt.path {
					assertBodyContains(t, w, `href="`+tab+`" aria-current="page"`)
				} else {
					assertBodyNotContains(t, w, `href="`+tab+`" aria-current`)
				}
			}
		})
	}
}
