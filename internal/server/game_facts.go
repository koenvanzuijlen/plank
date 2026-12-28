package server

import (
	"fmt"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"github.com/koenvanzuijlen/plank/internal/igdb"
)

// gameFact is one row of the fact list on the game page: a term, such as "Genres", and its values.
type gameFact struct {
	Term   string
	Values []gameFactValue
}

// gameFactValue is one value of a fact on the game page. Href is the URL that the value links to, or empty for
// plain text.
type gameFactValue struct {
	Text string
	Href string
}

// gameFacts returns the rows of the fact list on the game page, in display order: the genres, themes, game modes,
// developers, publishers, series and franchises. A row without values is left out. The genres link to the library
// filtered by that genre. The release dates are not a fact row; see releaseGroups.
func gameFacts(overview database.GameOverview) []gameFact {
	facts := []gameFact{}
	add := func(term string, values []gameFactValue) {
		if len(values) > 0 {
			facts = append(facts, gameFact{
				Term:   term,
				Values: values,
			})
		}
	}
	add("Genres", factValues(overview.Genres, func(g dbgen.Genre) gameFactValue {
		return gameFactValue{Text: g.Name, Href: libraryGenreURL(g.IgdbID)}
	}))
	add("Themes", factValues(overview.Themes, func(t dbgen.Theme) gameFactValue {
		return gameFactValue{Text: t.Name}
	}))
	add("Game modes", factValues(overview.GameModes, func(gm dbgen.GameMode) gameFactValue {
		return gameFactValue{Text: gm.Name}
	}))
	add("Developers", factValues(overview.Developers, func(c dbgen.Company) gameFactValue {
		return gameFactValue{Text: c.Name}
	}))
	add("Publishers", factValues(overview.Publishers, func(c dbgen.Company) gameFactValue {
		return gameFactValue{Text: c.Name}
	}))
	add("Series", factValues(overview.Series, func(s dbgen.Series) gameFactValue {
		return gameFactValue{Text: s.Name}
	}))
	add("Franchises", factValues(overview.Franchises, func(f dbgen.Franchise) gameFactValue {
		return gameFactValue{Text: f.Name}
	}))
	return facts
}

// factValues returns the fact value of each item, in the order of items.
func factValues[T any](items []T, value func(T) gameFactValue) []gameFactValue {
	result := make([]gameFactValue, 0, len(items))
	for _, item := range items {
		result = append(result, value(item))
	}
	return result
}

// releaseGroup is one line of the release dates on the game page: a date label and the platforms that released on
// that date. DateTime is the datetime value of the date, or empty when the label is not a date.
type releaseGroup struct {
	Label       string
	DateTime    string
	EarlyAccess bool
	Platforms   []string
}

// releaseGroups groups the release platforms of a game by release date, in the order of releases: one group per date
// label, with early access releases in their own group. releases are sorted by date, with unknown dates last.
func releaseGroups(releases []database.GameRelease) []releaseGroup {
	groups := []releaseGroup{}
	index := map[string]int{}
	for _, release := range releases {
		label := releaseDateLabel(release.ReleasedAt, release.DateFormat)
		key := label
		if release.EarlyAccess {
			key += "|early"
		}

		if i, ok := index[key]; ok {
			groups[i].Platforms = append(groups[i].Platforms, release.PlatformName)
			continue
		}

		groups = append(groups, releaseGroup{
			Label:       label,
			DateTime:    releaseDateTime(release.ReleasedAt, release.DateFormat),
			EarlyAccess: release.EarlyAccess,
			Platforms:   []string{release.PlatformName},
		})
		index[key] = len(groups) - 1

	}
	return groups
}

// releaseDateLabel returns the release date as text, as precise as format: "19 May 2015", "May 2015", "Q3 2027" or
// "2027". It returns "TBD" for the format TBD, and "Date unknown" when IGDB has no date.
func releaseDateLabel(releasedAt *time.Time, format *string) string {
	f := derefOrZero(format)
	if f == igdb.DateFormatTBD {
		return "TBD"
	}
	if releasedAt == nil {
		return "Date unknown"
	}

	t := releasedAt.UTC()
	quarter, isQuarter := igdb.QuarterOf(f)

	switch {
	case f == igdb.DateFormatMonth:
		return t.Format("January 2006")
	case f == igdb.DateFormatYear:
		return t.Format("2006")
	case isQuarter:
		return fmt.Sprintf("Q%d %d", quarter, t.Year())
	default:
		return dateLabel(t)
	}
}

// releaseDateTime returns the datetime value of a release date for a <time> element, as precise as format:
// "2015-05-19", "2015-05" or "2015". A quarter gives the year. It returns an empty string for the format TBD and when
// IGDB has no date.
func releaseDateTime(releasedAt *time.Time, format *string) string {
	f := derefOrZero(format)
	if f == igdb.DateFormatTBD || releasedAt == nil {
		return ""
	}

	t := releasedAt.UTC()
	_, isQuarter := igdb.QuarterOf(f)

	switch {
	case f == igdb.DateFormatMonth:
		return t.Format("2006-01")
	case f == igdb.DateFormatYear, isQuarter:
		return t.Format("2006")
	default:
		return t.Format(time.DateOnly)
	}
}
