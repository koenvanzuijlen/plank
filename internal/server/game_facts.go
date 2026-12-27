package server

import (
	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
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
