package server

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
	"golang.org/x/text/unicode/norm"
)

// sortOrder is the direction of a sort, as in the query value order.
type sortOrder string

// The possible values for sortOrder.
const (
	sortOrderAsc  sortOrder = "asc"
	sortOrderDesc sortOrder = "desc"
)

// Valid reports whether o is a known sort order.
func (o sortOrder) Valid() bool {
	return o == sortOrderAsc || o == sortOrderDesc
}

// Reverse returns sortOrderDesc for sortOrderAsc, and sortOrderAsc for every other value.
func (o sortOrder) Reverse() sortOrder {
	if o == sortOrderAsc {
		return sortOrderDesc
	}
	return sortOrderAsc
}

// Apply returns the ascending comparison result c in the direction of o: c for sortOrderAsc, and -c for every other
// value.
func (o sortOrder) Apply(c int) int {
	if o == sortOrderAsc {
		return c
	}
	return -c
}

// sortField is one sort of a list page: its query value, its label in the select, and the order without a query value
// order. Compare compares two entries in the given order. Entries without a value are last in both orders, see
// compareNilLast. A sort without Compare sorts by title. Detail returns the card detail of an entry, with moments in
// the time zone loc. A sort without Detail shows the release year.
type sortField[T any] struct {
	Value        string
	Label        string
	DefaultOrder sortOrder
	Compare      func(a, b T, order sortOrder) int
	Detail       func(entry T, loc *time.Location) cardDetail
}

// addedSort returns the sort "Date added" of a list page, newest first. addedAt returns the moment at which an entry
// was added.
func addedSort[T any](addedAt func(T) time.Time) sortField[T] {
	return sortField[T]{
		Value:        "added",
		Label:        "Date added",
		DefaultOrder: sortOrderDesc,
		Compare: func(a, b T, order sortOrder) int {
			return order.Apply(addedAt(a).Compare(addedAt(b)))
		},
		Detail: func(e T, loc *time.Location) cardDetail {
			return dateDetail("Added", new(addedAt(e).In(loc)))
		},
	}
}

// dateDetail returns the card detail of a date, such as "Added 2 Feb 2026", or the zero value if the date is nil. The
// day is the one in the time zone of the date.
func dateDetail(word string, date *time.Time) cardDetail {
	if date == nil {
		return cardDetail{}
	}
	return cardDetail{Text: word + " " + shortDateLabel(*date)}
}

// ratingSort returns the sort "Rating" of a list page, highest first. rating returns the rating of an entry, or 0 for
// an entry without one.
func ratingSort[T any](rating func(T) int64) sortField[T] {
	optional := func(e T) *int64 {
		if rating(e) == 0 {
			return nil
		}
		return new(rating(e))
	}
	return sortField[T]{
		Value:        "rating",
		Label:        "Rating",
		DefaultOrder: sortOrderDesc,
		Compare: func(a, b T, order sortOrder) int {
			return compareNilLast(optional(a), optional(b), cmp.Compare[int64], order)
		},
		Detail: func(e T, _ *time.Location) cardDetail {
			return cardDetail{Rating: rating(e)}
		},
	}
}

// sortSelection is the sort of a list page as its URL holds it: the value of a sort field and the order.
type sortSelection struct {
	Field string
	Order sortOrder
}

// listQuery holds the query values that every list page has. The query of a page embeds it and adds its own values.
// TitleFilter is the text to find in the titles, or empty for all games.
type listQuery struct {
	Sort        sortSelection
	TitleFilter string
}

// sharedValues returns q as query values. An empty title filter has no value. A page adds its own values to them.
func (q listQuery) sharedValues() url.Values {
	values := url.Values{}
	values.Set("sort", q.Sort.Field)
	values.Set("order", string(q.Sort.Order))
	if q.TitleFilter != "" {
		values.Set("q", q.TitleFilter)
	}
	return values
}

// listSort holds the sorts of a list page with entries T, in the order of the select. The first field is the default
// sort. Game returns the game of an entry.
type listSort[T any] struct {
	Game   func(T) dbgen.Game
	Fields []sortField[T]
}

// Default returns the default sort with its default order.
func (s listSort[T]) Default() sortSelection {
	return sortSelection{
		Field: s.Fields[0].Value,
		Order: s.Fields[0].DefaultOrder,
	}
}

// Parse returns the list query in values. It reads q, sort and order. An empty sort gives the default sort, and an
// empty order gives the default order of the sort. ok is false for an unknown sort or order.
func (s listSort[T]) Parse(values url.Values) (query listQuery, ok bool) {
	value := values.Get("sort")
	if value == "" {
		value = s.Fields[0].Value
	}

	index := slices.IndexFunc(s.Fields, func(f sortField[T]) bool {
		return f.Value == value
	})
	if index == -1 {
		return listQuery{}, false
	}

	field := s.Fields[index]
	order := sortOrder(values.Get("order"))
	if order == "" {
		order = field.DefaultOrder
	}
	if !order.Valid() {
		return listQuery{}, false
	}

	return listQuery{
		Sort: sortSelection{
			Field: field.Value,
			Order: order,
		},
		TitleFilter: values.Get("q"),
	}, true
}

// Sort sorts entries in place by selection and returns them. Entries without a value for the sort are last in both
// orders. Ties are decided by title, then IGDB ID, both ascending. An unknown sort field gives the default sort.
func (s listSort[T]) Sort(entries []T, selection sortSelection) []T {
	field := s.field(selection)
	slices.SortFunc(entries, func(a, b T) int {
		gameA := s.Game(a)
		gameB := s.Game(b)
		byTitle := cmp.Compare(gameA.Title, gameB.Title)
		primary := selection.Order.Apply(byTitle)
		if field.Compare != nil {
			primary = field.Compare(a, b, selection.Order)
		}
		return cmp.Or(primary, byTitle, cmp.Compare(gameA.IgdbID, gameB.IgdbID))
	})
	return entries
}

// field returns the sort field of selection, or the default sort field if the field is unknown.
func (s listSort[T]) field(selection sortSelection) sortField[T] {
	index := slices.IndexFunc(s.Fields, func(f sortField[T]) bool {
		return f.Value == selection.Field
	})
	if index == -1 {
		index = 0
	}
	return s.Fields[index]
}

// compareNilLast compares two optional values with compare, in the given order. Nil values are last in both orders.
func compareNilLast[V any](a, b *V, compare func(a, b V) int, order sortOrder) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	return order.Apply(compare(*a, *b))
}

// CardDetail returns the function that gives the card detail of an entry for selection: the detail of the sort, or the
// release year for a sort without one. loc is the time zone of the user.
func (s listSort[T]) CardDetail(selection sortSelection, loc *time.Location) func(T) cardDetail {
	field := s.field(selection)
	if field.Detail == nil {
		return func(e T) cardDetail {
			return releaseYearDetail(s.Game(e).ReleasedAt)
		}
	}

	return func(e T) cardDetail {
		return field.Detail(e, loc)
	}
}

// Apply returns the entries that match the title filter of query, in the sort of query. It modifies entries in place.
func (s listSort[T]) Apply(entries []T, query listQuery) []T {
	matches := filterByTitle(entries, s.Game, query.TitleFilter)
	return s.Sort(matches, query.Sort)
}

// filterByTitle returns the entries whose title contains every word of text, in any order. Case and accents do not
// matter, and a part of a word matches. A text without words gives all entries. game returns the game of an entry. It
// modifies entries in place.
func filterByTitle[T any](entries []T, game func(T) dbgen.Game, text string) []T {
	words := strings.Fields(foldTitle(text))
	return slices.DeleteFunc(entries, func(e T) bool {
		title := foldTitle(game(e).Title)
		return slices.ContainsFunc(words, func(word string) bool {
			return !strings.Contains(title, word)
		})
	})
}

// foldTitle returns s in lower case and without accents, so that two spellings of a title compare as equal. A letter
// that is not a base letter with an accent, such as ø, stays.
func foldTitle(s string) string {
	decomposed := norm.NFD.String(s)
	withoutAccents := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, decomposed)
	return strings.ToLower(withoutAccents)
}

// sortOption is one option of the sort select, with a value and a label.
type sortOption struct {
	Value string
	Label string
}

// sortFormData is the data of sortForm: the path of the page, the title filter, the options with the selected value,
// and the order with the link that reverses it.
type sortFormData struct {
	Action         string
	TitleFilter    string
	Options        []sortOption
	Selected       string
	Order          sortOrder
	OrderToggleURL string
}

// Form returns the data of the sort form of the page at action, with the title filter and the sort of query, and the
// link orderToggleURL.
func (s listSort[T]) Form(action string, query listQuery, orderToggleURL string) sortFormData {
	options := make([]sortOption, 0, len(s.Fields))
	for _, field := range s.Fields {
		options = append(options, sortOption{
			Value: field.Value,
			Label: field.Label,
		})
	}
	return sortFormData{
		Action:         action,
		TitleFilter:    query.TitleFilter,
		Options:        options,
		Selected:       query.Sort.Field,
		Order:          query.Sort.Order,
		OrderToggleURL: orderToggleURL,
	}
}

// parseGenreID returns the genre IGDB ID in value, the query value genre. An empty value gives 0, which means all
// genres. ok is false if value is not empty and not a positive integer.
func parseGenreID(value string) (int64, bool) {
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// knownGenre reports whether igdbID is 0 (all genres) or the IGDB ID of one of genres.
func knownGenre(genres []dbgen.Genre, igdbID int64) bool {
	if igdbID == 0 {
		return true
	}
	return slices.ContainsFunc(genres, func(g dbgen.Genre) bool {
		return g.IgdbID == igdbID
	})
}

// filterByGenre returns the entries whose game ID is in gameIDs, the set from Store.ListGameIDsWithGenre. gameID
// returns the internal game ID of an entry. It modifies entries in place.
func filterByGenre[T any](entries []T, gameID func(T) int64, gameIDs map[int64]bool) []T {
	return slices.DeleteFunc(entries, func(e T) bool {
		return !gameIDs[gameID(e)]
	})
}

// parseSelecting returns whether the query value select switches select mode on. ok is false for a value other than
// true or empty.
func parseSelecting(values url.Values) (selecting, ok bool) {
	value := values.Get("select")
	if value != "" && value != "true" {
		return false, false
	}
	return value == "true", true
}
