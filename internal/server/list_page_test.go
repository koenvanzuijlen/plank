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

// TestListSortParse checks the title filter, the defaults of the sort and the order, and that unknown values are
// rejected.
func TestListSortParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query  string
		want   listQuery
		wantOK bool
	}{
		{query: "", want: listQuery{Sort: sortSelection{"released", "asc"}}, wantOK: true},
		{query: "sort=added", want: listQuery{Sort: sortSelection{"added", "desc"}}, wantOK: true},
		{query: "sort=added&order=asc", want: listQuery{Sort: sortSelection{"added", "asc"}}, wantOK: true},
		{
			query:  "q=wild+hunt",
			want:   listQuery{Sort: sortSelection{"released", "asc"}, TitleFilter: "wild hunt"},
			wantOK: true,
		},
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

// TestLibrarySorts checks that each library sort uses its own value, highest or newest first without a query value
// order. Each value gives a different order.
func TestLibrarySorts(t *testing.T) {
	t.Parallel()
	e := entryBuilder()
	entries := []database.LibraryEntry{
		addedOn(e("A", "", day(time.March, 1), day(time.January, 1)), day(time.February, 1)),
		addedOn(e("B", "", day(time.February, 1), day(time.March, 1)), day(time.January, 1)),
		addedOn(e("C", "", day(time.January, 1), day(time.February, 1)), day(time.March, 1)),
	}
	entries[0].Rating, entries[1].Rating, entries[2].Rating = 8, 9, 7

	tests := []struct {
		field string
		want  []string
	}{
		{field: "rating", want: []string{"B", "A", "C"}},
		{field: "started", want: []string{"A", "B", "C"}},
		{field: "finished", want: []string{"B", "C", "A"}},
		{field: "added", want: []string{"C", "A", "B"}},
	}

	for _, tt := range tests {
		query, ok := librarySorts.Parse(url.Values{"sort": {tt.field}})
		if !ok {
			t.Fatalf("Parse(sort=%s) failed", tt.field)
		}
		got := titles(librarySorts.Sort(slices.Clone(entries), query.Sort))
		if !slices.Equal(got, tt.want) {
			t.Errorf("Sort(%v) = %v, want %v", query.Sort, got, tt.want)
		}
	}
}

// TestGameListSorts checks that each list sort uses its own value. Each value gives a different order.
func TestGameListSorts(t *testing.T) {
	t.Parallel()
	entry := func(title string, released, added *time.Time, rating int64) database.GameListEntry {
		return database.GameListEntry{
			Game:    dbgen.Game{Title: title, ReleasedAt: released},
			AddedAt: *added,
			Rating:  rating,
		}
	}
	entries := []database.GameListEntry{
		entry("A", day(time.February, 1), day(time.January, 1), 9),
		entry("B", day(time.January, 1), day(time.March, 1), 7),
		entry("C", day(time.March, 1), day(time.February, 1), 8),
	}

	tests := []struct {
		field string
		want  []string
	}{
		{field: "rating", want: []string{"A", "C", "B"}},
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

// TestRatingSortUnrated checks that an entry without a rating is last in ascending order, and does not sort as the
// lowest rating.
func TestRatingSortUnrated(t *testing.T) {
	t.Parallel()
	e := entryBuilder()
	entries := []database.LibraryEntry{e("A", "", nil, nil), e("B", "", nil, nil), e("C", "", nil, nil)}
	entries[1].Rating, entries[2].Rating = 6, 9

	got := titles(librarySorts.Sort(entries, sortSelection{Field: "rating", Order: sortOrderAsc}))
	if want := []string{"B", "C", "A"}; !slices.Equal(got, want) {
		t.Errorf("Sort() = %v, want %v", got, want)
	}
}

// TestListSortCardDetail checks the card detail of each library sort, and that only the added date uses the time zone
// of the user.
func TestListSortCardDetail(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("EST", -5*60*60)
	released := time.Date(2015, 5, 19, 0, 0, 0, 0, time.UTC)
	full := database.LibraryEntry{
		Game:           dbgen.Game{ReleasedAt: &released},
		Rating:         9,
		LastStartedAt:  day(time.February, 2),
		LastFinishedAt: day(time.March, 1),
		// 31 January 2026, 22:00 in loc.
		AddedAt: time.Date(2026, 2, 1, 3, 0, 0, 0, time.UTC),
	}

	tests := []struct {
		name  string
		field string
		entry database.LibraryEntry
		want  cardDetail
	}{
		{"release year", "title", full, cardDetail{Text: "2015"}},
		{"rating", "rating", full, cardDetail{Rating: 9}},
		{"started", "started", full, cardDetail{Text: "Started 2 Feb 2026"}},
		{"finished", "finished", full, cardDetail{Text: "Finished 1 Mar 2026"}},
		{"added", "added", full, cardDetail{Text: "Added 31 Jan 2026"}},
		{"no release date", "title", database.LibraryEntry{}, cardDetail{}},
		{"no finish date", "finished", database.LibraryEntry{}, cardDetail{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selection := sortSelection{Field: tt.field, Order: sortOrderDesc}
			if got := librarySorts.CardDetail(selection, loc)(tt.entry); got != tt.want {
				t.Errorf("CardDetail(%v) = %+v, want %+v", selection, got, tt.want)
			}
		})
	}
}

// TestListPagesCardDetail checks that each list page, also in select mode, shows the card detail of the chosen sort in
// the time zone of the user.
func TestListPagesCardDetail(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	if err := server.store.SetUserTimeZone(t.Context(), testUserID, new("America/New_York")); err != nil {
		t.Fatalf("SetUserTimeZone() failed: %v", err)
	}
	// 31 January 2026, 22:00 in New York.
	server.now = func() time.Time { return time.Date(2026, 2, 1, 3, 0, 0, 0, time.UTC) }

	createTestGameList(t, server, "RPGs")
	fake := addTestGame(t, server)
	if w := postForm(t, server, "/games/1942/lists", "list_id=1"); w.Code != http.StatusSeeOther {
		t.Fatalf("add to list status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	fake.game = loadIGDBGames(t, "games_search.json")[0]
	if w := postForm(t, server, "/games/194662/wishlist", ""); w.Code != http.StatusSeeOther {
		t.Fatalf("wishlist status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	for _, path := range []string{
		"/library?sort=added",
		"/library?sort=added&select=true",
		"/wishlist?sort=added",
		"/lists/1?sort=added",
		"/lists/1?sort=added&select=true",
	} {
		t.Run(path, func(t *testing.T) {
			w := getPage(t, server, path)
			assertBodyContains(t, w, `>Added 31 Jan 2026</span>`)
		})
	}
}

// TestFilterByTitle checks that every word must match, in any order, and that case and accents do not matter.
func TestFilterByTitle(t *testing.T) {
	t.Parallel()
	const (
		wildHunt = "The Witcher 3: Wild Hunt"
		witcher2 = "The Witcher 2"
		pokemon  = "Pokémon Red"
	)
	e := wishlistEntryBuilder()
	entries := []database.WishlistEntry{e(wildHunt, nil, nil), e(witcher2, nil, nil), e(pokemon, nil, nil)}

	tests := []struct {
		text string
		want []string
	}{
		{"  ", []string{wildHunt, witcher2, pokemon}},
		{"wild witch", []string{wildHunt}},
		{"witcher red", nil},
		{"pokemon", []string{pokemon}},
		{"POKÉMON", []string{pokemon}},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got := wishlistTitles(filterByTitle(slices.Clone(entries), wishlistSorts.Game, tt.text))
			if !slices.Equal(got, tt.want) {
				t.Errorf("filterByTitle(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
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

// TestGameListFields checks that the edit form of a list shows the stored name and description, and that the create
// form shows the message and the values of a failed attempt. An edit form without the description deletes it on save.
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
	assertBodyContains(t, w, `You already have a list with this name`)
	assertBodyContains(t, w, nameInput)
	assertBodyContains(t, w, descriptionStart+`Short games</textarea>`)
}
