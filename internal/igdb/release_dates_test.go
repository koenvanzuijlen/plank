package igdb

import (
	"maps"
	"testing"
)

// releaseDate returns an IGDB release date entry with the given fields.
func releaseDate(platform int64, date int, format, status string) ReleaseDate {
	entry := ReleaseDate{Platform: platform, Date: date}
	entry.DateFormat.Format = format
	entry.Status.Name = status
	return entry
}

func TestReleaseDateRelease(t *testing.T) {
	tests := []struct {
		name   string
		entry  ReleaseDate
		want   PlatformRelease
		wantOK bool
	}{
		{"full", releaseDate(6, 1431993600, "YYYYMMDD", "Full Release"), PlatformRelease{1431993600, "YYYYMMDD", false}, true},
		{"no status", releaseDate(6, 1431993600, "YYYYMMDD", ""), PlatformRelease{1431993600, "YYYYMMDD", false}, true},
		{"early access", releaseDate(6, 1640995200, "YYYYMMDD", "Early Access"), PlatformRelease{1640995200, "YYYYMMDD", true}, true},
		{"beta", releaseDate(6, 1640995200, "YYYYMMDD", "Beta"), PlatformRelease{}, false},
		{"advanced access", releaseDate(6, 1431734400, "YYYYMMDD", "Advanced Access"), PlatformRelease{}, false},
		{"no format", releaseDate(6, 1431993600, "", ""), PlatformRelease{1431993600, "YYYYMMDD", false}, true},
		{"no date, no format", releaseDate(6, 0, "", ""), PlatformRelease{0, "TBD", false}, true},
		{"quarter", releaseDate(6, 1822262400, "YYYYQ3", ""), PlatformRelease{1822262400, "YYYYQ3", false}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.entry.release()
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("release() = %v, %v, want %v, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestPlatformReleases(t *testing.T) {
	const day = "YYYYMMDD"
	tests := []struct {
		name    string
		entries []ReleaseDate
		want    map[int64]PlatformRelease
	}{
		{"none", nil, map[int64]PlatformRelease{}},
		{
			"earliest region",
			[]ReleaseDate{releaseDate(6, 1432080000, day, "Full Release"), releaseDate(6, 1431993600, day, "Full Release")},
			map[int64]PlatformRelease{6: {1431993600, day, false}},
		},
		{
			"earliest region first",
			[]ReleaseDate{releaseDate(6, 1431993600, day, "Full Release"), releaseDate(6, 1432080000, day, "Full Release")},
			map[int64]PlatformRelease{6: {1431993600, day, false}},
		},
		{
			"full release first",
			[]ReleaseDate{releaseDate(169, 1670976000, day, "Full Release"), releaseDate(169, 1640995200, day, "Early Access")},
			map[int64]PlatformRelease{169: {1670976000, day, false}},
		},
		{
			"full beats early access",
			[]ReleaseDate{releaseDate(169, 1640995200, day, "Early Access"), releaseDate(169, 1670976000, day, "Full Release")},
			map[int64]PlatformRelease{169: {1670976000, day, false}},
		},
		{
			"early access only",
			[]ReleaseDate{releaseDate(169, 1640995200, day, "Early Access")},
			map[int64]PlatformRelease{169: {1640995200, day, true}},
		},
		{
			"known date beats TBD",
			[]ReleaseDate{releaseDate(130, 0, "TBD", "Full Release"), releaseDate(130, 1571097600, day, "Full Release")},
			map[int64]PlatformRelease{130: {1571097600, day, false}},
		},
		{"beta skipped", []ReleaseDate{releaseDate(6, 1400000000, day, "Beta")}, map[int64]PlatformRelease{}},
		{
			"two platforms",
			[]ReleaseDate{releaseDate(6, 1431993600, day, "Full Release"), releaseDate(48, 1431993600, day, "Full Release")},
			map[int64]PlatformRelease{6: {1431993600, day, false}, 48: {1431993600, day, false}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Game{ReleaseDates: tt.entries}.PlatformReleases()
			if !maps.Equal(got, tt.want) {
				t.Errorf("PlatformReleases() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestQuarterOf(t *testing.T) {
	tests := []struct {
		format      string
		wantQuarter int
		wantOK      bool
	}{
		{"YYYYQ1", 1, true},
		{"YYYYQ4", 4, true},
		{"YYYYQ5", 0, false},
		{"YYYYQ", 0, false},
		{"YYYY", 0, false},
		{"3", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			quarter, ok := QuarterOf(tt.format)
			if quarter != tt.wantQuarter || ok != tt.wantOK {
				t.Errorf("QuarterOf(%q) = %v, %v, want %v, %v", tt.format, quarter, ok, tt.wantQuarter, tt.wantOK)
			}
		})
	}
}
