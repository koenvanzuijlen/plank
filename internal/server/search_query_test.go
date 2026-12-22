package server

import (
	"net/url"
	"testing"
)

// TestParseSearchQuery checks the default page and that a page that isn't a positive integer is rejected.
func TestParseSearchQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query  string
		want   searchQuery
		wantOK bool
	}{
		{query: "", want: searchQuery{Text: "", Page: 1}, wantOK: true},
		{query: "q=mario", want: searchQuery{Text: "mario", Page: 1}, wantOK: true},
		{query: "q=mario&page=1", want: searchQuery{Text: "mario", Page: 1}, wantOK: true},
		{query: "q=mario&page=3", want: searchQuery{Text: "mario", Page: 3}, wantOK: true},
		{query: "q=mario&page=", want: searchQuery{Text: "mario", Page: 1}, wantOK: true},
		{query: "q=mario&page=0", want: searchQuery{}, wantOK: false},
		{query: "q=mario&page=-1", want: searchQuery{}, wantOK: false},
		{query: "q=mario&page=abc", want: searchQuery{}, wantOK: false},
		{query: "q=mario&page=1.5", want: searchQuery{}, wantOK: false},
	}

	for _, tt := range tests {
		values, err := url.ParseQuery(tt.query)
		if err != nil {
			t.Fatalf("url.ParseQuery(%q) failed: %v", tt.query, err)
		}
		got, ok := parseSearchQuery(values)
		if ok != tt.wantOK {
			t.Errorf("parseSearchQuery(%q) ok = %v, want %v", tt.query, ok, tt.wantOK)
		}
		if got != tt.want {
			t.Errorf("parseSearchQuery(%q) = %+v, want %+v", tt.query, got, tt.want)
		}
	}
}

// TestSearchURL checks that page 1 has no page value and that the text is escaped.
func TestSearchURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text string
		page int
		want string
	}{
		{text: "mario", page: 1, want: "/search?q=mario"},
		{text: "mario", page: 2, want: "/search?page=2&q=mario"},
		{text: `say "hi"`, page: 1, want: "/search?q=say+%22hi%22"},
	}

	for _, tt := range tests {
		if got := searchURL(tt.text, tt.page); got != tt.want {
			t.Errorf("searchURL(%q, %d) = %q, want %q", tt.text, tt.page, got, tt.want)
		}
	}
}
