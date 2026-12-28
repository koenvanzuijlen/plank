package server

import (
	"reflect"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestGameFacts checks which rows the fact list has, and their order.
func TestGameFacts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		overview database.GameOverview
		want     []gameFact
	}{
		{"none", database.GameOverview{}, []gameFact{}},
		{
			"genres and platforms",
			database.GameOverview{
				Genres:    []dbgen.Genre{{IgdbID: 31, Name: "Adventure"}, {IgdbID: 12, Name: "Role-playing (RPG)"}},
				Platforms: []dbgen.Platform{{Name: "PC (Microsoft Windows)"}},
			},
			[]gameFact{
				{Term: "Genres", Values: []gameFactValue{
					{Text: "Adventure", Href: "/library?genre=31&order=asc&sort=title"},
					{Text: "Role-playing (RPG)", Href: "/library?genre=12&order=asc&sort=title"},
				}},
			},
		},
		{
			"platforms only",
			database.GameOverview{Platforms: []dbgen.Platform{{Name: "Nintendo Switch"}}},
			[]gameFact{},
		},
		{
			"all kinds",
			database.GameOverview{
				Platforms:  []dbgen.Platform{{Name: "PC (Microsoft Windows)"}},
				Genres:     []dbgen.Genre{{IgdbID: 12, Name: "Role-playing (RPG)"}},
				Themes:     []dbgen.Theme{{IgdbID: 1, Name: "Fantasy"}},
				GameModes:  []dbgen.GameMode{{IgdbID: 1, Name: "Single player"}},
				Developers: []dbgen.Company{{IgdbID: 908, Name: "CD Projekt RED"}},
				Publishers: []dbgen.Company{{IgdbID: 1, Name: "WB Games"}},
				Series:     []dbgen.Series{{IgdbID: 1, Name: "The Witcher"}},
				Franchises: []dbgen.Franchise{{IgdbID: 1, Name: "The Witcher"}},
			},
			[]gameFact{
				{Term: "Genres", Values: []gameFactValue{
					{Text: "Role-playing (RPG)", Href: "/library?genre=12&order=asc&sort=title"},
				}},
				{Term: "Themes", Values: []gameFactValue{{Text: "Fantasy"}}},
				{Term: "Game modes", Values: []gameFactValue{{Text: "Single player"}}},
				{Term: "Developers", Values: []gameFactValue{{Text: "CD Projekt RED"}}},
				{Term: "Publishers", Values: []gameFactValue{{Text: "WB Games"}}},
				{Term: "Series", Values: []gameFactValue{{Text: "The Witcher"}}},
				{Term: "Franchises", Values: []gameFactValue{{Text: "The Witcher"}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gameFacts(tt.overview); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("gameFacts() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReleaseGroups(t *testing.T) {
	t.Parallel()
	may19 := time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)
	oct15 := time.Date(2019, 10, 15, 0, 0, 0, 0, time.UTC)
	jan1 := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
	day := "YYYYMMDD"
	release := func(platform string, releasedAt *time.Time, format *string, earlyAccess bool) database.GameRelease {
		return database.GameRelease{
			PlatformName: platform, ReleasedAt: releasedAt, DateFormat: format, EarlyAccess: earlyAccess,
		}
	}
	tests := []struct {
		name     string
		releases []database.GameRelease
		want     []releaseGroup
	}{
		{"none", nil, []releaseGroup{}},
		{
			"same day",
			[]database.GameRelease{release("PC", &may19, &day, false), release("PlayStation 4", &may19, &day, false)},
			[]releaseGroup{{"19 May 2015", "2015-05-19", false, []string{"PC", "PlayStation 4"}}},
		},
		{
			"two dates",
			[]database.GameRelease{release("PC", &may19, &day, false), release("Nintendo Switch", &oct15, &day, false)},
			[]releaseGroup{
				{"19 May 2015", "2015-05-19", false, []string{"PC"}},
				{"15 October 2019", "2019-10-15", false, []string{"Nintendo Switch"}},
			},
		},
		{
			"early access apart",
			[]database.GameRelease{release("PC", &jan1, &day, false), release("Xbox Series X|S", &jan1, &day, true)},
			[]releaseGroup{
				{"1 January 2022", "2022-01-01", false, []string{"PC"}},
				{"1 January 2022", "2022-01-01", true, []string{"Xbox Series X|S"}},
			},
		},
		{
			"unknown last",
			[]database.GameRelease{release("PC", &may19, &day, false), release("Nintendo Switch 2", nil, nil, false)},
			[]releaseGroup{
				{"19 May 2015", "2015-05-19", false, []string{"PC"}},
				{"Date unknown", "", false, []string{"Nintendo Switch 2"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := releaseGroups(tt.releases); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("releaseGroups() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReleaseDateLabel(t *testing.T) {
	t.Parallel()
	for _, tt := range releaseDateCases() {
		t.Run(tt.name, func(t *testing.T) {
			if got := releaseDateLabel(tt.releasedAt, tt.format); got != tt.wantLabel {
				t.Errorf("releaseDateLabel() = %q, want %q", got, tt.wantLabel)
			}
		})
	}
}

// releaseDateCases are the release dates that TestReleaseDateLabel and TestReleaseDateTime share. Each case has the
// expected label and the expected datetime value.
func releaseDateCases() []struct {
	name         string
	releasedAt   *time.Time
	format       *string
	wantLabel    string
	wantDateTime string
} {
	may19 := time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)
	sep30 := time.Date(2027, 9, 30, 0, 0, 0, 0, time.UTC)
	// may19Amsterdam is 18 May 2015, 22:30 UTC.
	may19Amsterdam := time.Date(2015, 5, 19, 0, 30, 0, 0, time.FixedZone("CEST", 2*60*60))
	return []struct {
		name         string
		releasedAt   *time.Time
		format       *string
		wantLabel    string
		wantDateTime string
	}{
		{"day", &may19, new("YYYYMMDD"), "19 May 2015", "2015-05-19"},
		{"month", &may19, new("YYYYMM"), "May 2015", "2015-05"},
		{"year", &may19, new("YYYY"), "2015", "2015"},
		{"quarter", &sep30, new("YYYYQ3"), "Q3 2027", "2027"},
		{"TBD without date", nil, new("TBD"), "TBD", ""},
		{"TBD with date", &may19, new("TBD"), "TBD", ""},
		{"unknown", nil, nil, "Date unknown", ""},
		{"no format", &may19, nil, "19 May 2015", "2015-05-19"},
		{"new IGDB format", &may19, new("YYYYH1"), "19 May 2015", "2015-05-19"},
		{"not in UTC", &may19Amsterdam, new("YYYYMMDD"), "18 May 2015", "2015-05-18"},
	}
}

func TestReleaseDateTime(t *testing.T) {
	t.Parallel()
	for _, tt := range releaseDateCases() {
		t.Run(tt.name, func(t *testing.T) {
			if got := releaseDateTime(tt.releasedAt, tt.format); got != tt.wantDateTime {
				t.Errorf("releaseDateTime() = %q, want %q", got, tt.wantDateTime)
			}
		})
	}
}
