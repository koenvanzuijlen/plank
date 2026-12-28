package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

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
		{"light", false, database.ThemeLight, "/", `<html lang="en" data-theme="light">`},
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

// TestFooterShowsVersion checks that a rendered page shows the version, the source URL and the IGDB URL in the footer.
func TestFooterShowsVersion(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	body := getPage(t, server, "/library").Body.String()
	for _, want := range []string{testVersion, sourceURL, igdbURL} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

// TestSettingsNav checks which tab of the settings submenu is marked as the current page on each settings page.
func TestSettingsNav(t *testing.T) {
	t.Parallel()
	tabs := []string{"/settings/account", "/settings/preferences", "/settings/export"}

	tests := []struct {
		path       string
		wantActive string
	}{
		{"/settings/account", "/settings/account"},
		{"/settings/preferences", "/settings/preferences"},
		{"/settings/export", "/settings/export"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, newTestServer(t), tt.path)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tt.path, w.Code, http.StatusOK)
			}
			for _, tab := range tabs {
				if tab == tt.wantActive {
					assertBodyContains(t, w, `href="`+tab+`" aria-current="page"`)
				} else {
					assertBodyNotContains(t, w, `href="`+tab+`" aria-current`)
				}
			}
		})
	}
}

// TestAdminNav checks which tab of the admin submenu is marked as the current page on each admin page.
func TestAdminNav(t *testing.T) {
	t.Parallel()
	tabs := []string{"/admin/users", "/admin/export", "/admin/tasks"}

	tests := []struct {
		path       string
		wantActive string
	}{
		{"/admin/users", "/admin/users"},
		{"/admin/export", "/admin/export"},
		{"/admin/tasks", "/admin/tasks"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, newTestServer(t), tt.path)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tt.path, w.Code, http.StatusOK)
			}
			for _, tab := range tabs {
				if tab == tt.wantActive {
					assertBodyContains(t, w, `href="`+tab+`" aria-current="page"`)
				} else {
					assertBodyNotContains(t, w, `href="`+tab+`" aria-current`)
				}
			}
		})
	}
}
