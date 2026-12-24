package igdb

import (
	"strings"
	"time"
)

// The values of the IGDB field date_format.format: how precise the date of a release is.
const (
	DateFormatDay   = "YYYYMMDD"
	DateFormatMonth = "YYYYMM"
	DateFormatYear  = "YYYY"
	DateFormatTBD   = "TBD"
	// dateFormatQuarterPrefix starts the formats YYYYQ1 to YYYYQ4.
	dateFormatQuarterPrefix = "YYYYQ"
)

// The values of the IGDB field status.name that Plank uses. Other statuses, such as alpha and beta, are not a
// release.
const (
	releaseStatusFull        = "Full Release"
	releaseStatusEarlyAccess = "Early Access"
)

// ReleaseDate is one release of a game on one platform in one region, as IGDB returns it.
type ReleaseDate struct {
	Platform   int64 `json:"platform"`
	Date       int64 `json:"date"` // Unix seconds; 0 when IGDB has no date
	DateFormat struct {
		Format string `json:"format"`
	} `json:"date_format"`
	Status struct {
		Name string `json:"name"`
	} `json:"status"`
}

// PlatformRelease is the release of a game on one platform that Plank shows. ReleasedAt is in UTC, or the zero time
// when the date is unknown. DateFormat is one of the DateFormat constants, or another value when IGDB adds one.
type PlatformRelease struct {
	ReleasedAt  time.Time
	DateFormat  string
	EarlyAccess bool
}

// release returns r as a platform release. It reports false if r is not a full release or an early access release;
// an entry without a status counts as a full release. A date without a format counts as a full date, and no date
// without a format counts as TBD.
func (r ReleaseDate) release() (PlatformRelease, bool) {
	var earlyAccess bool
	switch r.Status.Name {
	case "", releaseStatusFull:
		earlyAccess = false
	case releaseStatusEarlyAccess:
		earlyAccess = true
	default:
		return PlatformRelease{}, false
	}

	format := r.DateFormat.Format
	if format == "" {
		if r.Date != 0 {
			format = DateFormatDay
		} else {
			format = DateFormatTBD
		}
	}

	return PlatformRelease{
		ReleasedAt:  unixTime(r.Date),
		DateFormat:  format,
		EarlyAccess: earlyAccess,
	}, true
}

// before reports whether r is a better release to show than other: a full release before early access, then a known
// date before an unknown date, then the earlier date.
func (r PlatformRelease) before(other PlatformRelease) bool {
	if r.EarlyAccess != other.EarlyAccess {
		return !r.EarlyAccess
	}
	if r.ReleasedAt.IsZero() != other.ReleasedAt.IsZero() {
		return !r.ReleasedAt.IsZero()
	}
	return r.ReleasedAt.Before(other.ReleasedAt)
}

// PlatformReleases returns the release that Plank shows for each platform of g, by platform IGDB ID: the earliest
// full release in any region, or the earliest early access release when the platform has no full release. A platform
// without a release is not in the map.
func (g Game) PlatformReleases() map[int64]PlatformRelease {
	releases := make(map[int64]PlatformRelease)
	for _, entry := range g.ReleaseDates {
		pr, ok := entry.release()
		if !ok {
			continue
		}

		current, found := releases[entry.Platform]
		if !found || pr.before(current) {
			releases[entry.Platform] = pr
		}
	}
	return releases
}

// QuarterOf returns the quarter of a date with the format YYYYQ1 to YYYYQ4. It reports false for every other format.
func QuarterOf(format string) (int, bool) {
	after, found := strings.CutPrefix(format, dateFormatQuarterPrefix)
	if !found {
		return 0, false
	}
	switch after {
	case "1":
		return 1, true
	case "2":
		return 2, true
	case "3":
		return 3, true
	case "4":
		return 4, true
	default:
		return 0, false
	}
}

// unixTime returns the UTC time of seconds since 1970, or the zero time for 0, which means that IGDB has no date.
func unixTime(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
