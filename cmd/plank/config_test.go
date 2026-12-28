package main

import (
	"maps"
	"strings"
	"testing"
	"time"
)

// TestLoadConfig checks that loadConfig uses the default value of each variable that is not set, and reads each
// variable that is set.
func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name                string
		values              map[string]string
		wantDatabasePath    string
		wantPort            string
		wantSecureCookies   bool
		wantRefreshSchedule string
		wantScheduled       bool
	}{
		{
			name:                "defaults",
			values:              map[string]string{"TWITCH_CLIENT_ID": "id", "TWITCH_CLIENT_SECRET": "secret"},
			wantDatabasePath:    "plank.db",
			wantPort:            "8080",
			wantSecureCookies:   false,
			wantRefreshSchedule: "0 4 * * *",
			wantScheduled:       true,
		},
		{
			name: "all variables",
			values: map[string]string{
				"DATABASE_PATH":         "/data/plank.db",
				"PORT":                  "9000",
				"TWITCH_CLIENT_ID":      "id",
				"TWITCH_CLIENT_SECRET":  "secret",
				"SECURE_COOKIES":        "true",
				"IGDB_REFRESH_SCHEDULE": "off",
			},
			wantDatabasePath:    "/data/plank.db",
			wantPort:            "9000",
			wantSecureCookies:   true,
			wantRefreshSchedule: "",
			wantScheduled:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadConfig(environmentOf(tt.values))
			if err != nil {
				t.Fatalf("loadConfig() error = %v, want nil", err)
			}
			if got.DatabasePath != tt.wantDatabasePath {
				t.Errorf("DatabasePath = %q, want %q", got.DatabasePath, tt.wantDatabasePath)
			}
			if got.Port != tt.wantPort {
				t.Errorf("Port = %q, want %q", got.Port, tt.wantPort)
			}
			if got.TwitchClientID != "id" {
				t.Errorf("TwitchClientID = %q, want %q", got.TwitchClientID, "id")
			}
			if got.TwitchClientSecret != "secret" {
				t.Errorf("TwitchClientSecret = %q, want %q", got.TwitchClientSecret, "secret")
			}
			if got.SecureCookies != tt.wantSecureCookies {
				t.Errorf("SecureCookies = %v, want %v", got.SecureCookies, tt.wantSecureCookies)
			}
			if got.RefreshSchedule.String() != tt.wantRefreshSchedule {
				t.Errorf("RefreshSchedule = %q, want %q", got.RefreshSchedule, tt.wantRefreshSchedule)
			}
			if _, ok := got.RefreshSchedule.Next(time.Now()); ok != tt.wantScheduled {
				t.Errorf("RefreshSchedule.Next() ok = %v, want %v", ok, tt.wantScheduled)
			}
		})
	}
}

// environmentOf returns an environment that has only the variables of values.
func environmentOf(values map[string]string) environment {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

// TestLoadConfigErrors checks that the error of loadConfig has one line for each variable that is missing, empty or not
// valid, and that no line hides another line.
func TestLoadConfigErrors(t *testing.T) {
	tests := []struct {
		name         string
		remove       []string
		set          map[string]string
		wantPrefixes []string // the start of each line of the error text, in order
	}{
		{
			name:         "missing client ID",
			remove:       []string{"TWITCH_CLIENT_ID"},
			wantPrefixes: []string{"TWITCH_CLIENT_ID is required (see .env.example)"},
		},
		{
			name:         "empty client secret",
			set:          map[string]string{"TWITCH_CLIENT_SECRET": ""},
			wantPrefixes: []string{"TWITCH_CLIENT_SECRET is required (see .env.example)"},
		},
		{
			name:         "empty port",
			set:          map[string]string{"PORT": ""},
			wantPrefixes: []string{"PORT is empty: give it a value or remove it"},
		},
		{
			name:         "empty database path",
			set:          map[string]string{"DATABASE_PATH": ""},
			wantPrefixes: []string{"DATABASE_PATH is empty: give it a value or remove it"},
		},
		{
			name:         "wrong boolean",
			set:          map[string]string{"SECURE_COOKIES": "maybe"},
			wantPrefixes: []string{"SECURE_COOKIES must be true or false: "},
		},
		{
			name:         "empty schedule",
			set:          map[string]string{"IGDB_REFRESH_SCHEDULE": ""},
			wantPrefixes: []string{"IGDB_REFRESH_SCHEDULE is empty: give it a value or remove it"},
		},
		{
			name:         "wrong schedule",
			set:          map[string]string{"IGDB_REFRESH_SCHEDULE": "61 4 * * *"},
			wantPrefixes: []string{`IGDB_REFRESH_SCHEDULE must be a cron expression or "off": `},
		},
		{
			name:   "several errors",
			remove: []string{"TWITCH_CLIENT_ID", "TWITCH_CLIENT_SECRET"},
			set:    map[string]string{"PORT": ""},
			wantPrefixes: []string{
				"PORT is empty: give it a value or remove it",
				"TWITCH_CLIENT_ID is required (see .env.example)",
				"TWITCH_CLIENT_SECRET is required (see .env.example)",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]string{"TWITCH_CLIENT_ID": "id", "TWITCH_CLIENT_SECRET": "secret"}
			for _, key := range tt.remove {
				delete(values, key)
			}
			maps.Copy(values, tt.set)

			_, err := loadConfig(environmentOf(values))
			if err == nil {
				t.Fatalf("loadConfig() error = nil, want %q", tt.wantPrefixes)
			}
			lines := strings.Split(err.Error(), "\n")
			if len(lines) != len(tt.wantPrefixes) {
				t.Fatalf("loadConfig() error lines = %q, want %q", lines, tt.wantPrefixes)
			}
			for i, want := range tt.wantPrefixes {
				if !strings.HasPrefix(lines[i], want) {
					t.Errorf("loadConfig() error line %d = %q, want prefix %q", i, lines[i], want)
				}
			}
		})
	}
}
