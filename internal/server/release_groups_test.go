package server

import (
	"reflect"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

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

func TestReleaseGroups(t *testing.T) {
	t.Parallel()
	may19 := time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)
	oct15 := time.Date(2019, 10, 15, 0, 0, 0, 0, time.UTC)
	jan1 := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
	day := "YYYYMMDD"
	row := func(name string, releasedAt *time.Time, format *string, earlyAccess bool) dbgen.ListPlatformReleasesForGameRow {
		return dbgen.ListPlatformReleasesForGameRow{
			Name: name, ReleasedAt: releasedAt, ReleaseDateFormat: format, EarlyAccess: earlyAccess,
		}
	}
	tests := []struct {
		name string
		rows []dbgen.ListPlatformReleasesForGameRow
		want []releaseGroup
	}{
		{"none", nil, []releaseGroup{}},
		{
			"same day",
			[]dbgen.ListPlatformReleasesForGameRow{row("PC", &may19, &day, false), row("PlayStation 4", &may19, &day, false)},
			[]releaseGroup{{"19 May 2015", "2015-05-19", false, []string{"PC", "PlayStation 4"}}},
		},
		{
			"two dates",
			[]dbgen.ListPlatformReleasesForGameRow{row("PC", &may19, &day, false), row("Nintendo Switch", &oct15, &day, false)},
			[]releaseGroup{
				{"19 May 2015", "2015-05-19", false, []string{"PC"}},
				{"15 October 2019", "2019-10-15", false, []string{"Nintendo Switch"}},
			},
		},
		{
			"early access apart",
			[]dbgen.ListPlatformReleasesForGameRow{row("PC", &jan1, &day, false), row("Xbox Series X|S", &jan1, &day, true)},
			[]releaseGroup{
				{"1 January 2022", "2022-01-01", false, []string{"PC"}},
				{"1 January 2022", "2022-01-01", true, []string{"Xbox Series X|S"}},
			},
		},
		{
			"unknown last",
			[]dbgen.ListPlatformReleasesForGameRow{row("PC", &may19, &day, false), row("Nintendo Switch 2", nil, nil, false)},
			[]releaseGroup{
				{"19 May 2015", "2015-05-19", false, []string{"PC"}},
				{"Date unknown", "", false, []string{"Nintendo Switch 2"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := releaseGroups(tt.rows); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("releaseGroups() = %v, want %v", got, tt.want)
			}
		})
	}
}
