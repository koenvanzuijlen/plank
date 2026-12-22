package server

import (
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// entryBuilder returns a function that builds library entries with IGDB IDs counting up from 1.
func entryBuilder() func(title string, status database.GameStatus, started, finished *time.Time) database.LibraryEntry {
	var nextID int64
	return func(title string, status database.GameStatus, started, finished *time.Time) database.LibraryEntry {
		nextID++
		return database.LibraryEntry{
			Game:           dbgen.Game{Title: title, IgdbID: nextID},
			UserGame:       dbgen.UserGame{Status: ptrIfNonZero(string(status))},
			LastStartedAt:  started,
			LastFinishedAt: finished,
		}
	}
}

// day returns a pointer to the given date in 2026.
func day(month time.Month, d int) *time.Time {
	t := time.Date(2026, month, d, 0, 0, 0, 0, time.UTC)
	return &t
}

// addedOn sets the added date of entry to added and returns it.
func addedOn(entry database.LibraryEntry, added *time.Time) database.LibraryEntry {
	entry.UserGame.AddedAt = *added
	return entry
}

// titles returns the titles of entries in order.
func titles(entries []database.LibraryEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Game.Title)
	}
	return out
}

func TestFilterLibrary(t *testing.T) {
	t.Parallel()
	entries := func() []database.LibraryEntry {
		e := entryBuilder()
		return []database.LibraryEntry{
			e("A", database.GameStatusPlaying, nil, nil),
			e("B", database.GameStatusBacklog, nil, nil),
			e("C", database.GameStatusPlaying, nil, nil),
			e("D", "", nil, nil),
		}
	}

	tests := []struct {
		name     string
		statuses []database.GameStatus
		want     []string
	}{
		{"matching status", []database.GameStatus{database.GameStatusPlaying}, []string{"A", "C"}},
		{"no statuses returns all", nil, []string{"A", "B", "C", "D"}},
		{"status nobody has", []database.GameStatus{database.GameStatusRetired}, []string{}},
		{
			"several statuses",
			[]database.GameStatus{database.GameStatusPlaying, database.GameStatusBacklog},
			[]string{"A", "B", "C"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := titles(filterLibrary(entries(), tt.statuses))
			if !slices.Equal(got, tt.want) {
				t.Errorf("filterLibrary(%v) = %v, want %v", tt.statuses, got, tt.want)
			}
		})
	}
}

func TestLibraryQueryStatusToggles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		query      libraryQuery
		status     database.GameStatus
		wantActive bool
		wantHref   string
	}{
		{
			name:     "no filter adds the status",
			query:    libraryQuery{Sort: librarySortTitle, Order: sortOrderAsc},
			status:   database.GameStatusShelved,
			wantHref: "/library?order=asc&sort=title&status=shelved",
		},
		{
			name: "adds the status in the fixed order",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusShelved},
				Sort:     librarySortAdded,
				Order:    sortOrderDesc,
			},
			status:   database.GameStatusBacklog,
			wantHref: "/library?order=desc&sort=added&status=backlog&status=shelved",
		},
		{
			name: "removes an active status",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusShelved, database.GameStatusBacklog},
				Sort:     librarySortTitle,
				Order:    sortOrderAsc,
			},
			status:     database.GameStatusShelved,
			wantActive: true,
			wantHref:   "/library?order=asc&sort=title&status=backlog",
		},
		{
			name: "removing the last status shows all",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusPlaying},
				Sort:     librarySortTitle,
				Order:    sortOrderAsc,
			},
			status:     database.GameStatusPlaying,
			wantActive: true,
			wantHref:   "/library?order=asc&sort=title",
		},
		{
			name: "duplicate statuses appear once",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusPlaying, database.GameStatusPlaying},
				Sort:     librarySortTitle,
				Order:    sortOrderAsc,
			},
			status:   database.GameStatusBacklog,
			wantHref: "/library?order=asc&sort=title&status=backlog&status=playing",
		},
		{
			name:     "keeps select mode",
			query:    libraryQuery{Sort: librarySortTitle, Order: sortOrderAsc, Selecting: true},
			status:   database.GameStatusBacklog,
			wantHref: "/library?order=asc&select=true&sort=title&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			toggles := tt.query.StatusToggles()
			i := slices.IndexFunc(toggles, func(toggle libraryStatusToggle) bool { return toggle.Status == tt.status })
			if i == -1 {
				t.Fatalf("StatusToggles() has no toggle for %q", tt.status)
			}
			if toggles[i].Active != tt.wantActive {
				t.Errorf("StatusToggles()[%q].Active = %v, want %v", tt.status, toggles[i].Active, tt.wantActive)
			}
			if toggles[i].Href != tt.wantHref {
				t.Errorf("StatusToggles()[%q].Href = %q, want %q", tt.status, toggles[i].Href, tt.wantHref)
			}
		})
	}
}

func TestLibraryQueryOrderToggleURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "ascending becomes descending",
			query: libraryQuery{Sort: librarySortTitle, Order: sortOrderAsc},
			want:  "/library?order=desc&sort=title",
		},
		{
			name: "descending becomes ascending and keeps statuses",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusBacklog},
				Sort:     librarySortStarted,
				Order:    sortOrderDesc,
			},
			want: "/library?order=asc&sort=started&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.OrderToggleURL(); got != tt.want {
				t.Errorf("OrderToggleURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLibraryQueryURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "normal",
			query: libraryQuery{Sort: librarySortTitle, Order: sortOrderAsc},
			want:  "/library?order=asc&sort=title",
		},
		{
			name:  "select mode",
			query: libraryQuery{Sort: librarySortTitle, Order: sortOrderAsc, Selecting: true},
			want:  "/library?order=asc&select=true&sort=title",
		},
		{
			name: "select mode with statuses",
			query: libraryQuery{
				Statuses:  []database.GameStatus{database.GameStatusCompleted, database.GameStatusBacklog},
				Sort:      librarySortAdded,
				Order:     sortOrderDesc,
				Selecting: true,
			},
			want: "/library?order=desc&select=true&sort=added&status=backlog&status=completed",
		},
		{
			name: "genre",
			query: libraryQuery{
				Statuses: []database.GameStatus{database.GameStatusPlaying},
				Genre:    12,
				Sort:     librarySortTitle,
				Order:    sortOrderAsc,
			},
			want: "/library?genre=12&order=asc&sort=title&status=playing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.URL(); got != tt.want {
				t.Errorf("URL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLibraryQuerySelectToggleURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "switch on",
			query: libraryQuery{Sort: librarySortTitle, Order: sortOrderAsc},
			want:  "/library?order=asc&select=true&sort=title",
		},
		{
			name: "switch off",
			query: libraryQuery{
				Statuses:  []database.GameStatus{database.GameStatusBacklog},
				Sort:      librarySortTitle,
				Order:     sortOrderAsc,
				Selecting: true,
			},
			want: "/library?order=asc&sort=title&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.query.Selecting
			if got := tt.query.SelectToggleURL(); got != tt.want {
				t.Errorf("SelectToggleURL() = %q, want %q", got, tt.want)
			}
			if tt.query.Selecting != before {
				t.Errorf("Selecting after SelectToggleURL() = %v, want %v", tt.query.Selecting, before)
			}
		})
	}
}

func TestLibraryQueryEditURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query libraryQuery
		want  string
	}{
		{
			name:  "without statuses",
			query: libraryQuery{Sort: librarySortTitle, Order: sortOrderAsc},
			want:  "/library/edit?order=asc&sort=title",
		},
		{
			name: "select mode dropped",
			query: libraryQuery{
				Statuses:  []database.GameStatus{database.GameStatusBacklog},
				Sort:      librarySortAdded,
				Order:     sortOrderDesc,
				Selecting: true,
			},
			want: "/library/edit?order=desc&sort=added&status=backlog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.EditURL(); got != tt.want {
				t.Errorf("EditURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLibraryQueryStatusTogglesKeepsQuery(t *testing.T) {
	t.Parallel()
	// The query slice has room for one more status, so an append without a copy writes into backing[1].
	backing := []database.GameStatus{database.GameStatusShelved, database.GameStatusCompleted}
	libraryQuery{Statuses: backing[:1], Sort: librarySortTitle}.StatusToggles()

	want := []database.GameStatus{database.GameStatusShelved, database.GameStatusCompleted}
	if !slices.Equal(backing, want) {
		t.Errorf("statuses after StatusToggles() = %v, want %v", backing, want)
	}
}

func TestParseLibraryQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		query         string
		wantOK        bool
		wantStatuses  []database.GameStatus
		wantGenre     int64
		wantSort      librarySort
		wantOrder     sortOrder
		wantSelecting bool
	}{
		{
			name:         "defaults",
			query:        "",
			wantOK:       true,
			wantStatuses: []database.GameStatus{},
			wantSort:     librarySort("title"),
			wantOrder:    sortOrder("asc"),
		},
		{
			name:         "statuses and sort",
			query:        "status=backlog&status=&status=completed&sort=added",
			wantOK:       true,
			wantStatuses: []database.GameStatus{database.GameStatus("backlog"), database.GameStatus("completed")},
			wantSort:     librarySort("added"),
			wantOrder:    sortOrder("desc"),
		},
		{
			name:         "sort and order",
			query:        "sort=finished&order=asc",
			wantOK:       true,
			wantStatuses: []database.GameStatus{},
			wantSort:     librarySort("finished"),
			wantOrder:    sortOrder("asc"),
		},
		{name: "unknown status", query: "status=bogus"},
		{name: "one unknown status", query: "status=backlog&status=bogus"},
		{name: "unknown sort", query: "sort=bogus"},
		{name: "unknown order", query: "order=bogus"},
		{
			name:          "select mode",
			query:         "select=true",
			wantOK:        true,
			wantStatuses:  []database.GameStatus{},
			wantSort:      librarySort("title"),
			wantOrder:     sortOrder("asc"),
			wantSelecting: true,
		},
		{name: "select false", query: "select=false"},
		{name: "select other", query: "select=yes"},
		{
			name:         "genre",
			query:        "genre=12",
			wantOK:       true,
			wantStatuses: []database.GameStatus{},
			wantGenre:    12,
			wantSort:     librarySort("title"),
			wantOrder:    sortOrder("asc"),
		},
		{name: "invalid genre", query: "genre=abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q) error = %v", tt.query, err)
			}

			got, ok := parseLibraryQuery(values)
			if ok != tt.wantOK {
				t.Fatalf("parseLibraryQuery(%q) ok = %v, want %v", tt.query, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if !slices.Equal(got.Statuses, tt.wantStatuses) {
				t.Errorf("parseLibraryQuery(%q).Statuses = %v, want %v", tt.query, got.Statuses, tt.wantStatuses)
			}
			if got.Genre != tt.wantGenre {
				t.Errorf("parseLibraryQuery(%q).Genre = %d, want %d", tt.query, got.Genre, tt.wantGenre)
			}
			if got.Sort != tt.wantSort {
				t.Errorf("parseLibraryQuery(%q).Sort = %q, want %q", tt.query, got.Sort, tt.wantSort)
			}
			if got.Order != tt.wantOrder {
				t.Errorf("parseLibraryQuery(%q).Order = %q, want %q", tt.query, got.Order, tt.wantOrder)
			}
			if got.Selecting != tt.wantSelecting {
				t.Errorf("parseLibraryQuery(%q).Selecting = %v, want %v", tt.query, got.Selecting, tt.wantSelecting)
			}
		})
	}
}

func TestRandomSample(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		entries []int
		n       int
		wantLen int
	}{
		{name: "n bigger than input returns all", entries: []int{1, 2, 3}, n: 10, wantLen: 3},
		{name: "n equal to input returns all", entries: []int{1, 2, 3}, n: 3, wantLen: 3},
		{name: "n smaller than input returns n", entries: []int{1, 2, 3, 4, 5}, n: 2, wantLen: 2},
		{name: "empty input", entries: []int{}, n: 10, wantLen: 0},
		{name: "nil input", entries: nil, n: 10, wantLen: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := slices.Clone(tt.entries)
			got := randomSample(input, tt.n)

			if len(got) != tt.wantLen {
				t.Fatalf("len(randomSample(%v, %d)) = %d, want %d", tt.entries, tt.n, len(got), tt.wantLen)
			}
			seen := make(map[int]bool, len(got))
			for _, v := range got {
				if !slices.Contains(tt.entries, v) {
					t.Errorf("randomSample(%v, %d) returned %d, not in input", tt.entries, tt.n, v)
				}
				if seen[v] {
					t.Errorf("randomSample(%v, %d) returned %d more than once", tt.entries, tt.n, v)
				}
				seen[v] = true
			}
		})
	}
}

func TestSortLibrary(t *testing.T) {
	t.Parallel()
	e := entryBuilder()
	tests := []struct {
		name    string
		sort    librarySort
		order   sortOrder
		entries []database.LibraryEntry
		want    []string
	}{
		{
			name:  "started newest first, undated last",
			sort:  librarySortStarted,
			order: sortOrderDesc,
			entries: []database.LibraryEntry{
				e("B", "", day(3, 1), nil),
				e("A", "", nil, nil),
				e("C", "", day(1, 1), nil),
			},
			want: []string{"B", "C", "A"},
		},
		{
			name:  "finished newest first, undated last",
			sort:  librarySortFinished,
			order: sortOrderDesc,
			entries: []database.LibraryEntry{
				e("B", "", nil, day(3, 1)),
				e("A", "", nil, nil),
				e("C", "", nil, day(1, 1)),
			},
			want: []string{"B", "C", "A"},
		},
		{
			name:  "same date ties sort by title",
			sort:  librarySortStarted,
			order: sortOrderDesc,
			entries: []database.LibraryEntry{
				e("B", "", day(2, 1), nil),
				e("A", "", day(2, 1), nil),
			},
			want: []string{"A", "B"},
		},
		{
			name:  "added newest first, ties by title",
			sort:  librarySortAdded,
			order: sortOrderDesc,
			entries: []database.LibraryEntry{
				addedOn(e("C", "", nil, nil), day(1, 1)),
				addedOn(e("B", "", nil, nil), day(3, 1)),
				addedOn(e("A", "", nil, nil), day(3, 1)),
				addedOn(e("D", "", nil, nil), day(2, 1)),
			},
			want: []string{"A", "B", "D", "C"},
		},
		{
			name:  "title",
			sort:  librarySortTitle,
			order: sortOrderAsc,
			entries: []database.LibraryEntry{
				e("C", "", nil, nil),
				e("A", "", nil, nil),
				e("D", "", nil, nil),
				e("B", "", nil, nil),
			},
			want: []string{"A", "B", "C", "D"},
		},
		{
			name:  "started oldest first, undated last",
			sort:  librarySortStarted,
			order: sortOrderAsc,
			entries: []database.LibraryEntry{
				e("B", "", day(3, 1), nil),
				e("A", "", nil, nil),
				e("C", "", day(1, 1), nil),
			},
			want: []string{"C", "B", "A"},
		},
		{
			name:  "finished oldest first, undated last",
			sort:  librarySortFinished,
			order: sortOrderAsc,
			entries: []database.LibraryEntry{
				e("B", "", nil, day(3, 1)),
				e("A", "", nil, nil),
				e("C", "", nil, day(1, 1)),
			},
			want: []string{"C", "B", "A"},
		},
		{
			name:  "ascending date ties sort by title",
			sort:  librarySortStarted,
			order: sortOrderAsc,
			entries: []database.LibraryEntry{
				e("B", "", day(2, 1), nil),
				e("A", "", day(2, 1), nil),
			},
			want: []string{"A", "B"},
		},
		{
			name:  "added oldest first, ties by title",
			sort:  librarySortAdded,
			order: sortOrderAsc,
			entries: []database.LibraryEntry{
				addedOn(e("C", "", nil, nil), day(1, 1)),
				addedOn(e("B", "", nil, nil), day(3, 1)),
				addedOn(e("A", "", nil, nil), day(3, 1)),
				addedOn(e("D", "", nil, nil), day(2, 1)),
			},
			want: []string{"C", "D", "A", "B"},
		},
		{
			name:  "title descending",
			sort:  librarySortTitle,
			order: sortOrderDesc,
			entries: []database.LibraryEntry{
				e("C", "", nil, nil),
				e("A", "", nil, nil),
				e("D", "", nil, nil),
				e("B", "", nil, nil),
			},
			want: []string{"D", "C", "B", "A"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := titles(sortLibrary(tt.entries, tt.sort, tt.order))
			if !slices.Equal(got, tt.want) {
				t.Errorf("sortLibrary(%q, %q) = %v, want %v", tt.sort, tt.order, got, tt.want)
			}
		})
	}
}
