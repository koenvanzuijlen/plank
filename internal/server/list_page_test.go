package server

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestListSortParse checks the defaults of the sort and the order, and that unknown values are rejected.
func TestListSortParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query  string
		want   sortSelection
		wantOK bool
	}{
		{query: "", want: sortSelection{Field: "released", Order: "asc"}, wantOK: true},
		{query: "sort=added", want: sortSelection{Field: "added", Order: "desc"}, wantOK: true},
		{query: "sort=added&order=asc", want: sortSelection{Field: "added", Order: "asc"}, wantOK: true},
		{query: "sort=bogus"},
		{query: "order=bogus"},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
			}

			got, ok := wishlistSorts.Parse(values)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("Parse(%q) = %v, %v, want %v, %v", tt.query, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// TestListSortSort checks the sort by date and by title in both orders, entries without a date, and ties.
func TestListSortSort(t *testing.T) {
	t.Parallel()
	released := func() []database.WishlistEntry {
		e := wishlistEntryBuilder()
		return []database.WishlistEntry{
			e("B", day(time.March, 1), nil),
			e("A", nil, nil),
			e("C", day(time.January, 1), nil),
		}
	}
	added := func() []database.WishlistEntry {
		e := wishlistEntryBuilder()
		return []database.WishlistEntry{
			e("C", nil, day(time.January, 1)),
			e("B", nil, day(time.March, 1)),
			e("A", nil, day(time.March, 1)),
			e("D", nil, day(time.February, 1)),
		}
	}

	tests := []struct {
		name      string
		selection sortSelection
		entries   []database.WishlistEntry
		want      []string
	}{
		{
			name:      "released oldest first, unreleased last",
			selection: sortSelection{Field: "released", Order: sortOrderAsc},
			entries:   released(),
			want:      []string{"C", "B", "A"},
		},
		{
			name:      "released newest first, unreleased last",
			selection: sortSelection{Field: "released", Order: sortOrderDesc},
			entries:   released(),
			want:      []string{"B", "C", "A"},
		},
		{
			name:      "same release date ties by title",
			selection: sortSelection{Field: "released", Order: sortOrderAsc},
			entries: func() []database.WishlistEntry {
				e := wishlistEntryBuilder()
				return []database.WishlistEntry{
					e("B", day(time.February, 1), nil),
					e("A", day(time.February, 1), nil),
				}
			}(),
			want: []string{"A", "B"},
		},
		{
			name:      "added newest first, ties by title",
			selection: sortSelection{Field: "added", Order: sortOrderDesc},
			entries:   added(),
			want:      []string{"A", "B", "D", "C"},
		},
		{
			name:      "added oldest first",
			selection: sortSelection{Field: "added", Order: sortOrderAsc},
			entries:   added(),
			want:      []string{"C", "D", "A", "B"},
		},
		{
			name:      "title descending",
			selection: sortSelection{Field: "title", Order: sortOrderDesc},
			entries: func() []database.WishlistEntry {
				e := wishlistEntryBuilder()
				return []database.WishlistEntry{
					e("C", nil, nil),
					e("A", nil, nil),
					e("D", nil, nil),
					e("B", nil, nil),
				}
			}(),
			want: []string{"D", "C", "B", "A"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := wishlistTitles(wishlistSorts.Sort(tt.entries, tt.selection))
			if !slices.Equal(got, tt.want) {
				t.Errorf("Sort(%v) = %v, want %v", tt.selection, got, tt.want)
			}
		})
	}
}

// wishlistEntryBuilder returns a function that builds wishlist entries with IGDB IDs counting up from 1.
// A nil added gives the zero time.
func wishlistEntryBuilder() func(title string, released, added *time.Time) database.WishlistEntry {
	var nextID int64
	return func(title string, released, added *time.Time) database.WishlistEntry {
		nextID++
		entry := database.WishlistEntry{
			Game: dbgen.Game{Title: title, IgdbID: nextID, ReleasedAt: released},
		}
		if added != nil {
			entry.AddedAt = *added
		}
		return entry
	}
}

// wishlistTitles returns the titles of entries in order.
func wishlistTitles(entries []database.WishlistEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Game.Title)
	}
	return out
}

// TestListSortSortSameTitle checks that entries with the same date and title are in the order of their IGDB IDs, also
// in descending order.
func TestListSortSortSameTitle(t *testing.T) {
	t.Parallel()
	e := wishlistEntryBuilder()
	first := e("A", nil, nil)
	second := e("A", nil, nil)

	sorted := wishlistSorts.Sort(
		[]database.WishlistEntry{second, first},
		sortSelection{Field: "title", Order: sortOrderDesc},
	)
	got := []int64{sorted[0].Game.IgdbID, sorted[1].Game.IgdbID}
	if want := []int64{1, 2}; !slices.Equal(got, want) {
		t.Errorf("Sort() IGDB IDs = %v, want %v", got, want)
	}
}

// TestListSortFields checks the values and the default orders in the table of each page. A wrong line in a table still
// compiles.
func TestListSortFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		got  []sortSelection
		want []sortSelection
	}{
		{
			name: "librarySorts",
			got:  sortDefaults(librarySorts),
			want: []sortSelection{{"title", "asc"}, {"started", "desc"}, {"finished", "desc"}, {"added", "desc"}},
		},
		{
			name: "wishlistSorts",
			got:  sortDefaults(wishlistSorts),
			want: []sortSelection{{"released", "asc"}, {"title", "asc"}, {"added", "desc"}},
		},
		{
			name: "gameListSorts",
			got:  sortDefaults(gameListSorts),
			want: []sortSelection{{"added", "desc"}, {"title", "asc"}, {"released", "asc"}},
		},
	}

	for _, tt := range tests {
		if !slices.Equal(tt.got, tt.want) {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

// sortDefaults returns the value of each sort of s with its default order, in the order of the select.
func sortDefaults[T any](s listSort[T]) []sortSelection {
	defaults := make([]sortSelection, 0, len(s.Fields))
	for _, field := range s.Fields {
		defaults = append(defaults, sortSelection{Field: field.Value, Order: field.DefaultOrder})
	}
	return defaults
}

// TestLibrarySortDates checks that each library sort uses its own date. Each date gives a different order.
func TestLibrarySortDates(t *testing.T) {
	t.Parallel()
	e := entryBuilder()
	entries := []database.LibraryEntry{
		addedOn(e("A", "", day(time.March, 1), day(time.January, 1)), day(time.February, 1)),
		addedOn(e("B", "", day(time.February, 1), day(time.March, 1)), day(time.January, 1)),
		addedOn(e("C", "", day(time.January, 1), day(time.February, 1)), day(time.March, 1)),
	}

	tests := []struct {
		field string
		want  []string
	}{
		{field: "started", want: []string{"A", "B", "C"}},
		{field: "finished", want: []string{"B", "C", "A"}},
		{field: "added", want: []string{"C", "A", "B"}},
	}

	for _, tt := range tests {
		selection := sortSelection{Field: tt.field, Order: sortOrderDesc}
		got := titles(librarySorts.Sort(slices.Clone(entries), selection))
		if !slices.Equal(got, tt.want) {
			t.Errorf("Sort(%v) = %v, want %v", selection, got, tt.want)
		}
	}
}

// TestGameListSortDates checks that each list sort uses its own date. Each date gives a different order.
func TestGameListSortDates(t *testing.T) {
	t.Parallel()
	entry := func(title string, released, added *time.Time) database.GameListEntry {
		return database.GameListEntry{
			Game:    dbgen.Game{Title: title, ReleasedAt: released},
			AddedAt: *added,
		}
	}
	entries := []database.GameListEntry{
		entry("A", day(time.February, 1), day(time.January, 1)),
		entry("B", day(time.January, 1), day(time.March, 1)),
		entry("C", day(time.March, 1), day(time.February, 1)),
	}

	tests := []struct {
		field string
		want  []string
	}{
		{field: "added", want: []string{"B", "C", "A"}},
		{field: "released", want: []string{"C", "A", "B"}},
	}

	for _, tt := range tests {
		selection := sortSelection{Field: tt.field, Order: sortOrderDesc}
		got := make([]string, 0, len(entries))
		for _, e := range gameListSorts.Sort(slices.Clone(entries), selection) {
			got = append(got, e.Game.Title)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Sort(%v) = %v, want %v", selection, got, tt.want)
		}
	}
}

func TestParseGenreID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value  string
		wantID int64
		wantOK bool
	}{
		{"", 0, true},
		{"12", 12, true},
		{"0", 0, false},
		{"-3", 0, false},
		{"abc", 0, false},
		{"12.5", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			id, ok := parseGenreID(tt.value)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("parseGenreID(%q) = %d, %v, want %d, %v", tt.value, id, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

// TestKnownGenre checks which genre IDs are known. The ID 0 stands for all genres, so it is known too.
func TestKnownGenre(t *testing.T) {
	t.Parallel()
	genres := []dbgen.Genre{{IgdbID: 12}, {IgdbID: 31}}

	tests := []struct {
		igdbID int64
		want   bool
	}{
		{0, true},
		{31, true},
		{99, false},
	}

	for _, tt := range tests {
		if got := knownGenre(genres, tt.igdbID); got != tt.want {
			t.Errorf("knownGenre(%d) = %v, want %v", tt.igdbID, got, tt.want)
		}
	}
}

func TestFilterByGenre(t *testing.T) {
	t.Parallel()
	identity := func(id int64) int64 { return id }

	tests := []struct {
		name    string
		gameIDs map[int64]bool
		want    []int64
	}{
		{"some games", map[int64]bool{1: true, 3: true}, []int64{1, 3}},
		{"no games", map[int64]bool{}, []int64{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterByGenre([]int64{1, 2, 3}, identity, tt.gameIDs)
			if !slices.Equal(got, tt.want) {
				t.Errorf("filterByGenre() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSortForm checks that the sort form of each page opens the same page, contains the fields of the page, and shows
// the current order.
func TestSortForm(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	createTestGameList(t, server, "RPGs")

	tests := []struct {
		path      string
		wantForm  string
		wantOrder string
	}{
		{
			path: "/library?select=true",
			wantForm: `<form class="sort-form" method="get" action="/library">` +
				`<input type="hidden" name="select" value="true">`,
			wantOrder: `<span class="visually-hidden">Ascending</span>`,
		},
		{
			path: "/wishlist",
			wantForm: `<form class="sort-form" method="get" action="/wishlist">` +
				`<label class="field field--inline">Genre`,
			wantOrder: `<span class="visually-hidden">Ascending</span>`,
		},
		{
			path: "/lists/1?select=true",
			wantForm: `<form class="sort-form" method="get" action="/lists/1">` +
				`<input type="hidden" name="select" value="true">`,
			wantOrder: `<span class="visually-hidden">Descending</span>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, server, tt.path)
			assertBodyContains(t, w, tt.wantForm)
			assertBodyContains(t, w, tt.wantOrder)
		})
	}
}

// TestSelectBar checks that the bar of the select mode contains the fields and the submit button of each page.
func TestSelectBar(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	addTestGame(t, server)
	addToTestGameList(t, server, createTestGameList(t, server, "RPGs"))

	const toolsEnd = `data-select="none">Select none</button></div>`
	tests := []struct {
		path string
		want []string
	}{
		{
			path: "/library?select=true",
			want: []string{
				toolsEnd + `<fieldset class="badge-group">`,
				`<select class="input" name="list_id">`,
				`<div class="select-form__actions"><button class="button" type="submit">Apply</button>` +
					`<a class="text-muted"`,
			},
		},
		{
			path: "/lists/1?select=true",
			want: []string{
				toolsEnd + `<div class="select-form__actions"><details class="confirm confirm--inline">`,
				`<button class="button button--danger" type="submit">Really remove</button></details>` +
					`<a class="text-muted"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, server, tt.path)
			for _, want := range tt.want {
				assertBodyContains(t, w, want)
			}
		})
	}
}

// TestGameListFields checks that the edit form of a list shows the stored name and description, and that the create
// form shows the values of a failed attempt. An edit form without the description deletes it on save.
func TestGameListFields(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	_, err := server.store.CreateGameList(t.Context(), testUserID, database.GameListDetails{
		Name:        "RPGs",
		Description: new("Long games"),
	})
	if err != nil {
		t.Fatalf("CreateGameList() failed: %v", err)
	}

	const (
		nameInput        = `name="name" required maxlength="100" autocomplete="off" value="RPGs">`
		descriptionStart = `name="description" maxlength="1000" rows="3">`
	)

	w := getPage(t, server, "/lists/1")
	assertBodyContains(t, w, nameInput)
	assertBodyContains(t, w, descriptionStart+`Long games</textarea>`)

	w = postForm(t, server, "/lists", "name=RPGs&description=Short+games")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /lists status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	assertBodyContains(t, w, nameInput)
	assertBodyContains(t, w, descriptionStart+`Short games</textarea>`)
}
