package server

import (
	"net/http"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/auth"
	"github.com/koenvanzuijlen/plank/internal/database"
)

// TestHandleChangeUsername checks the validation and the redirect of a username change. The row "taken" creates the
// user anna first.
func TestHandleChangeUsername(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		otherUser    string
		body         string
		wantStatus   int
		wantLocation string
	}{
		{"valid", "", "username=Admin2", http.StatusSeeOther, "/settings/account?saved=username"},
		{"same", "", "username=admin", http.StatusSeeOther, "/settings/account?saved=username"},
		{"invalid", "", "username=a", http.StatusBadRequest, ""},
		{"taken", "anna", "username=anna", http.StatusBadRequest, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if tt.otherUser != "" {
				addSignedInUser(t, server, tt.otherUser)
			}

			w := postForm(t, server, "/settings/account/username", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)
		})
	}
}

func TestHandleChangeUsernameStoresNormalized(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	w := postForm(t, server, "/settings/account/username", "username=Admin2")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	user, _, err := server.store.GetUserByUsername(t.Context(), "admin2")
	if err != nil {
		t.Fatalf("GetUserByUsername() failed: %v", err)
	}
	if user.ID != testUserID {
		t.Errorf("GetUserByUsername() ID = %d, want %d", user.ID, testUserID)
	}
}

// TestHandleChangePassword checks the validation, the current password check and the redirect of a password change.
func TestHandleChangePassword(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		body         string
		wantStatus   int
		wantLocation string
	}{
		{
			"valid",
			"current_password=correct+horse+battery&new_password=new+password+123&new_password_confirm=new+password+123",
			http.StatusSeeOther, "/settings/account?saved=password",
		},
		{
			"wrong current",
			"current_password=wrong+password+1&new_password=new+password+123&new_password_confirm=new+password+123",
			http.StatusBadRequest, "",
		},
		{
			"short new",
			"current_password=correct+horse+battery&new_password=short&new_password_confirm=short",
			http.StatusBadRequest, "",
		},
		{
			"different repeat",
			"current_password=correct+horse+battery&new_password=new+password+123&new_password_confirm=new+password+124",
			http.StatusBadRequest, "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)

			w := postForm(t, server, "/settings/account/password", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)
		})
	}
}

// TestHandleChangePasswordKeepsSession checks that a password change stores the new password and keeps the current
// session.
func TestHandleChangePasswordKeepsSession(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	body := "current_password=correct+horse+battery&new_password=new+password+123&new_password_confirm=new+password+123"
	w := postForm(t, server, "/settings/account/password", body)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	hash, err := server.store.GetPasswordHash(t.Context(), testUserID)
	if err != nil {
		t.Fatalf("GetPasswordHash() failed: %v", err)
	}
	ok, err := auth.VerifyPassword(hash, "new password 123")
	if err != nil || !ok {
		t.Errorf("VerifyPassword(new password) = %v, %v, want true, nil", ok, err)
	}

	getPage(t, server, "/library")
}

// TestHandleSettingsPreferencesTimeZone checks that the time zone field of the preferences page shows the stored time
// zone of the user.
func TestHandleSettingsPreferencesTimeZone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		stored     *string
		wantFilled bool
	}{
		{"none", nil, false},
		{"stored", new("Europe/Amsterdam"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if tt.stored != nil {
				err := server.store.SetUserTimeZone(t.Context(), testUserID, tt.stored)
				if err != nil {
					t.Fatalf("SetUserTimeZone() failed: %v", err)
				}
			}

			w := getPage(t, server, "/settings/preferences")
			if w.Code != http.StatusOK {
				t.Fatalf("GET /settings/preferences status = %d, want %d", w.Code, http.StatusOK)
			}
			if tt.wantFilled {
				assertBodyContains(t, w, `value="Europe/Amsterdam"`)
			} else {
				assertBodyNotContains(t, w, `value="Europe/Amsterdam"`)
			}
		})
	}
}

// TestHandleSettingsPreferencesTheme checks that the theme form of the preferences page checks the stored theme of
// the user.
func TestHandleSettingsPreferencesTheme(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		stored      database.Theme
		wantChecked string
		wantNot     string
	}{
		{"default", "", `value="system" checked`, `value="dark" checked`},
		{"dark", database.ThemeDark, `value="dark" checked`, `value="system" checked`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			if tt.stored != "" {
				if err := server.store.SetUserTheme(t.Context(), testUserID, tt.stored); err != nil {
					t.Fatalf("SetUserTheme() failed: %v", err)
				}
			}

			w := getPage(t, server, "/settings/preferences")
			assertBodyContains(t, w, tt.wantChecked)
			assertBodyNotContains(t, w, tt.wantNot)
		})
	}
}

// TestHandleSettingsSaved checks which success message each settings page shows for the saved query value. A message
// shows only on the page of its form.
func TestHandleSettingsSaved(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path        string
		query       string
		wantBody    string
		wantNotBody string
	}{
		{path: "/settings/account", query: "?saved=username", wantBody: "Username saved."},
		{path: "/settings/account", query: "?saved=password", wantBody: "Password changed."},
		{path: "/settings/account", query: "?saved=time-zone", wantNotBody: `role="status"`},
		{path: "/settings/account", query: "?saved=bogus", wantNotBody: `role="status"`},
		{path: "/settings/preferences", query: "?saved=time-zone", wantBody: "Time zone saved."},
		{path: "/settings/preferences", query: "?saved=theme", wantBody: "Theme saved."},
		{path: "/settings/preferences", query: "?saved=username", wantNotBody: `role="status"`},
	}
	for _, tt := range tests {
		t.Run(tt.path+tt.query, func(t *testing.T) {
			server := newTestServer(t)

			w := getPage(t, server, tt.path+tt.query)
			if tt.wantBody != "" {
				assertBodyContains(t, w, tt.wantBody)
			}
			if tt.wantNotBody != "" {
				assertBodyNotContains(t, w, tt.wantNotBody)
			}
		})
	}
}

// TestHandleSetTheme checks the validation, the redirect and the stored value of a theme change.
func TestHandleSetTheme(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		body         string
		wantStatus   int
		wantLocation string
		wantStored   database.Theme
	}{
		{"dark", "theme=dark", http.StatusSeeOther, "/settings/preferences?saved=theme", database.Theme("dark")},
		{"light", "theme=light", http.StatusSeeOther, "/settings/preferences?saved=theme", database.Theme("light")},
		{"system", "theme=system", http.StatusSeeOther, "/settings/preferences?saved=theme", database.Theme("system")},
		{"unknown", "theme=auto", http.StatusBadRequest, "", database.Theme("system")},
		{"empty", "theme=", http.StatusBadRequest, "", database.Theme("system")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)

			w := postForm(t, server, "/settings/preferences/theme", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			user, _, err := server.store.GetUserByUsername(t.Context(), "admin")
			if err != nil {
				t.Fatalf("GetUserByUsername() failed: %v", err)
			}
			if user.Theme != tt.wantStored {
				t.Errorf("GetUserByUsername() theme = %q, want %q", user.Theme, tt.wantStored)
			}
		})
	}
}

// TestHandleSetTimeZone checks the validation, the redirect and the stored value of a time zone change.
func TestHandleSetTimeZone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		body         string
		wantStatus   int
		wantLocation string
		wantStored   *string
	}{
		{"zone", "time_zone=Europe%2FAmsterdam", http.StatusSeeOther, "/settings/preferences?saved=time-zone", new("Europe/Amsterdam")},
		{"spaces", "time_zone=+UTC+", http.StatusSeeOther, "/settings/preferences?saved=time-zone", new("UTC")},
		{"empty", "time_zone=", http.StatusSeeOther, "/settings/preferences?saved=time-zone", nil},
		{"unknown", "time_zone=Mars%2FOlympus_Mons", http.StatusBadRequest, "", nil},
		{"local", "time_zone=Local", http.StatusBadRequest, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)

			w := postForm(t, server, "/settings/preferences/time-zone", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			user, _, err := server.store.GetUserByUsername(t.Context(), "admin")
			if err != nil {
				t.Fatalf("GetUserByUsername() failed: %v", err)
			}
			got := user.TimeZone
			if (got == nil) != (tt.wantStored == nil) || (got != nil && *got != *tt.wantStored) {
				t.Errorf("GetUserByUsername() time zone = %v, want %v", derefOrNil(got), derefOrNil(tt.wantStored))
			}
		})
	}
}

func TestThemeLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		theme database.Theme
		want  string
	}{
		{database.ThemeSystem, "Follow system"},
		{database.ThemeLight, "Light"},
		{database.ThemeDark, "Dark"},
	}
	for _, tt := range tests {
		if got := themeLabel(tt.theme); got != tt.want {
			t.Errorf("themeLabel(%q) = %q, want %q", tt.theme, got, tt.want)
		}
	}
}
