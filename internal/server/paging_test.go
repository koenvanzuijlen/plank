package server

import (
	"slices"
	"testing"
)

// TestPageCount checks that a partial page counts as a page and that 0 items give 0 pages.
func TestPageCount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		total, size int
		want        int
	}{
		{total: 0, size: 24, want: 0},
		{total: 1, size: 24, want: 1},
		{total: 24, size: 24, want: 1},
		{total: 25, size: 24, want: 2},
		{total: 500, size: 24, want: 21},
	}

	for _, tt := range tests {
		if got := pageCount(tt.total, tt.size); got != tt.want {
			t.Errorf("pageCount(%d, %d) = %d, want %d", tt.total, tt.size, got, tt.want)
		}
	}
}

// TestPageItems checks the items of full pages, of the last partial page and of a page after the last page.
func TestPageItems(t *testing.T) {
	t.Parallel()
	items := []int{1, 2, 3, 4, 5}
	tests := []struct {
		page int
		want []int
	}{
		{page: 1, want: []int{1, 2}},
		{page: 2, want: []int{3, 4}},
		{page: 3, want: []int{5}},
		{page: 4, want: []int{}},
	}

	for _, tt := range tests {
		if got := pageItems(items, tt.page, 2); !slices.Equal(got, tt.want) {
			t.Errorf("pageItems(%v, %d, 2) = %v, want %v", items, tt.page, got, tt.want)
		}
	}
}
