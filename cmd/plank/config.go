package main

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/koenvanzuijlen/plank/internal/schedule"
)

// config holds the settings of Plank from the environment variables, see README.md.
type config struct {
	DatabasePath       string
	Port               string
	TwitchClientID     string
	TwitchClientSecret string
	SecureCookies      bool
	RefreshSchedule    schedule.Schedule
}

// The settings without an environment variable. defaultRefreshSchedule is every day at 04:00 in the server time zone.
const (
	defaultDatabasePath    = "plank.db"
	defaultPort            = "8080"
	defaultSecureCookies   = "false"
	defaultRefreshSchedule = "0 4 * * *"
)

// environment looks up an environment variable. ok is false if the variable is not set.
type environment func(key string) (value string, ok bool)

// required returns the value of the variable key. Returns an error if the variable is not set or empty.
func (env environment) required(key string) (string, error) {
	value, _ := env(key)
	if value == "" {
		return "", fmt.Errorf("%s is required (see .env.example)", key)
	}
	return value, nil
}

// optional returns the value of the variable key, or defaultValue if the variable is not set. Returns an error if the
// variable is empty.
func (env environment) optional(key, defaultValue string) (string, error) {
	value, ok := env(key)
	if !ok {
		return defaultValue, nil
	}
	if value == "" {
		return "", fmt.Errorf("%s is empty: give it a value or remove it", key)
	}
	return value, nil
}

// loadConfig returns the settings from env. Returns one error with a line for each variable that is missing, empty or
// not valid.
func loadConfig(env environment) (config, error) {
	databasePath, databasePathErr := env.optional("DATABASE_PATH", defaultDatabasePath)
	port, portErr := serverPort(env)
	clientID, clientIDErr := env.required("TWITCH_CLIENT_ID")
	clientSecret, clientSecretErr := env.required("TWITCH_CLIENT_SECRET")
	secureCookies, secureCookiesErr := parseOptional(
		env, "SECURE_COOKIES", defaultSecureCookies, "true or false", strconv.ParseBool,
	)
	refreshSchedule, refreshScheduleErr := parseOptional(
		env, "IGDB_REFRESH_SCHEDULE", defaultRefreshSchedule, "a cron expression or \"off\"", schedule.Parse,
	)

	err := errors.Join(
		databasePathErr,
		portErr,
		clientIDErr,
		clientSecretErr,
		secureCookiesErr,
		refreshScheduleErr,
	)
	if err != nil {
		return config{}, err
	}
	return config{
		DatabasePath:       databasePath,
		Port:               port,
		TwitchClientID:     clientID,
		TwitchClientSecret: clientSecret,
		SecureCookies:      secureCookies,
		RefreshSchedule:    refreshSchedule,
	}, nil
}

// serverPort returns the port of the server. The health check uses it without the other settings. Returns an error if
// the variable PORT is empty.
func serverPort(env environment) (string, error) {
	return env.optional("PORT", defaultPort)
}

// parseOptional returns the value of the variable key, or defaultValue if the variable is not set, converted with
// parse. want describes the valid values for the error text. Returns an error if the variable is empty or parse fails.
func parseOptional[T any](
	env environment,
	key, defaultValue, want string,
	parse func(string) (T, error),
) (T, error) {
	var zero T
	value, err := env.optional(key, defaultValue)
	if err != nil {
		return zero, err
	}
	parsed, err := parse(value)
	if err != nil {
		return zero, fmt.Errorf("%s must be %s: %w", key, want, err)
	}
	return parsed, nil
}
