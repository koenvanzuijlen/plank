package server

import (
	"net/http"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/auth"
	"github.com/koenvanzuijlen/plank/internal/database"
)

// TestHandleChangeUsername checks the validation and the redirect of a username change, and that the username is stored
// in lowercase. The row "taken" creates the user anna first.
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
			if tt.name != "valid" {
				return
			}
			user, _, err := server.store.GetUserByUsername(t.Context(), "admin2")
			if err != nil {
				t.Fatalf("GetUserByUsername() failed: %v", err)
			}
			if user.ID != testUserID {
				t.Errorf("GetUserByUsername() ID = %d, want %d", user.ID, testUserID)
			}
		})
	}
}

// TestHandleChangePassword checks which password changes are invalid.
func TestHandleChangePassword(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	tests := []struct {
		name string
		body string
	}{
		{
			"wrong current",
			"current_password=wrong+password+1&new_password=new+password+123&new_password_confirm=new+password+123",
		},
		{
			"short new",
			"current_password=correct+horse+battery&new_password=short&new_password_confirm=short",
		},
		{
			"different repeat",
			"current_password=correct+horse+battery&new_password=new+password+123&new_password_confirm=new+password+124",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := postForm(t, server, "/settings/account/password", tt.body)
			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
			}
			assertLocation(t, w, "")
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
	assertLocation(t, w, "/settings/account?saved=password")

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

// TestHandleSettingsPreferences checks that the preferences page shows the stored time zone and the stored theme of the
// user.
func TestHandleSettingsPreferences(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	if err := server.store.SetUserTimeZone(t.Context(), testUserID, new("Europe/Amsterdam")); err != nil {
		t.Fatalf("SetUserTimeZone() failed: %v", err)
	}
	if err := server.store.SetUserTheme(t.Context(), testUserID, database.ThemeDark); err != nil {
		t.Fatalf("SetUserTheme() failed: %v", err)
	}

	w := getPage(t, server, "/settings/preferences")
	assertBodyContains(t, w, `value="Europe/Amsterdam"`)
	assertBodyContains(t, w, `value="dark" checked`)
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
		{path: "/settings/account", query: "?saved=time-zone", wantNotBody: `role="status"`},
		{path: "/settings/account", query: "?saved=bogus", wantNotBody: `role="status"`},
		{path: "/settings/preferences", query: "?saved=theme", wantBody: "Theme saved."},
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

// TestHandleSetTheme checks the validation, the redirect and the stored value of a theme change. The user has the theme
// light before each change. The change does not affect the user anna.
func TestHandleSetTheme(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		body         string
		wantStatus   int
		wantLocation string
		wantStored   database.Theme
	}{
		{"dark", "theme=dark", http.StatusSeeOther, "/settings/preferences?saved=theme", "dark"},
		{"system", "theme=system", http.StatusSeeOther, "/settings/preferences?saved=theme", "system"},
		{"unknown", "theme=auto", http.StatusBadRequest, "", "light"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addSignedInUser(t, server, "anna")
			if err := server.store.SetUserTheme(t.Context(), testUserID, database.ThemeLight); err != nil {
				t.Fatalf("SetUserTheme() failed: %v", err)
			}

			w := postForm(t, server, "/settings/preferences/theme", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			for username, want := range map[string]database.Theme{"admin": tt.wantStored, "anna": "system"} {
				user, _, err := server.store.GetUserByUsername(t.Context(), username)
				if err != nil {
					t.Fatalf("GetUserByUsername(%q) failed: %v", username, err)
				}
				if user.Theme != want {
					t.Errorf("GetUserByUsername(%q) theme = %q, want %q", username, user.Theme, want)
				}
			}
		})
	}
}

// TestHandleSetTimeZone checks the validation, the redirect and the stored value of a time zone change. The user has
// the time zone Asia/Tokyo before each change. The change does not affect the user anna.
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
		{"unknown", "time_zone=Mars%2FOlympus_Mons", http.StatusBadRequest, "", new("Asia/Tokyo")},
		{"local", "time_zone=Local", http.StatusBadRequest, "", new("Asia/Tokyo")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			addSignedInUser(t, server, "anna")
			if err := server.store.SetUserTimeZone(t.Context(), testUserID, new("Asia/Tokyo")); err != nil {
				t.Fatalf("SetUserTimeZone() failed: %v", err)
			}

			w := postForm(t, server, "/settings/preferences/time-zone", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			assertLocation(t, w, tt.wantLocation)

			for username, want := range map[string]*string{"admin": tt.wantStored, "anna": nil} {
				user, _, err := server.store.GetUserByUsername(t.Context(), username)
				if err != nil {
					t.Fatalf("GetUserByUsername(%q) failed: %v", username, err)
				}
				if got := derefOrNil(user.TimeZone); got != derefOrNil(want) {
					t.Errorf("GetUserByUsername(%q) time zone = %v, want %v", username, got, derefOrNil(want))
				}
			}
		})
	}
}
