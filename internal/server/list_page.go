package server

import (
	"cmp"
	"net/url"
	"slices"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// sortField is one sort of a list page: its query value, its label in the select, and the order without a query value
// order. Date returns the date to sort by, or nil for an entry without one. A sort without Date sorts by title.
type sortField[T any] struct {
	Value        string
	Label        string
	DefaultOrder sortOrder
	Date         func(T) *time.Time
}

// listSort holds the sorts of a list page with entries T, in the order of the select. The first field is the default
// sort. Game returns the game of an entry.
type listSort[T any] struct {
	Game   func(T) dbgen.Game
	Fields []sortField[T]
}

// sortSelection is the sort of a list page as its URL holds it: the value of a sort field and the order.
type sortSelection struct {
	Field string
	Order sortOrder
}

// sortOption is one option of the sort select, with a value and a label.
type sortOption struct {
	Value string
	Label string
}

// sortFormData is the data of sortForm: the path of the page, the options with the selected value, and the order with
// the link that reverses it.
type sortFormData struct {
	Action         string
	Options        []sortOption
	Selected       string
	Order          sortOrder
	OrderToggleURL string
}

// Default returns the default sort with its default order.
func (s listSort[T]) Default() sortSelection {
	return sortSelection{
		Field: s.Fields[0].Value,
		Order: s.Fields[0].DefaultOrder,
	}
}

// Parse returns the sort in the query values sort and order. An empty sort gives the default sort, and an empty order
// gives the default order of the sort. ok is false for an unknown value.
func (s listSort[T]) Parse(values url.Values) (selection sortSelection, ok bool) {
	value := values.Get("sort")
	if value == "" {
		value = s.Fields[0].Value
	}

	index := slices.IndexFunc(s.Fields, func(f sortField[T]) bool {
		return f.Value == value
	})
	if index == -1 {
		return sortSelection{}, false
	}

	field := s.Fields[index]
	order := sortOrder(values.Get("order"))
	if order == "" {
		order = field.DefaultOrder
	}
	if !order.Valid() {
		return sortSelection{}, false
	}

	return sortSelection{
		Field: field.Value,
		Order: order,
	}, true
}

// Form returns the data of the sort form of the page at action, with selection and the link orderToggleURL.
func (s listSort[T]) Form(action string, selection sortSelection, orderToggleURL string) sortFormData {
	options := make([]sortOption, 0, len(s.Fields))
	for _, field := range s.Fields {
		options = append(options, sortOption{
			Value: field.Value,
			Label: field.Label,
		})
	}
	return sortFormData{
		Action:         action,
		Options:        options,
		Selected:       selection.Field,
		Order:          selection.Order,
		OrderToggleURL: orderToggleURL,
	}
}

// Sort sorts entries in place by selection and returns them. Entries without a date are last in both orders. Ties are
// decided by title, then IGDB ID, both ascending. An unknown sort field gives the default sort.
func (s listSort[T]) Sort(entries []T, selection sortSelection) []T {
	index := slices.IndexFunc(s.Fields, func(f sortField[T]) bool {
		return f.Value == selection.Field
	})
	if index == -1 {
		index = 0
	}

	field := s.Fields[index]
	slices.SortFunc(entries, func(a, b T) int {
		gameA := s.Game(a)
		gameB := s.Game(b)
		byTitle := cmp.Compare(gameA.Title, gameB.Title)
		primary := selection.Order.Apply(byTitle)
		if field.Date != nil {
			primary = compareDatesNilLast(field.Date(a), field.Date(b), selection.Order)
		}
		return cmp.Or(primary, byTitle, cmp.Compare(gameA.IgdbID, gameB.IgdbID))
	})
	return entries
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
