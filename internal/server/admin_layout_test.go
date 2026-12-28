package server

import (
	"net/http"
	"testing"
)

// TestAdminNav checks which tab of the admin submenu is marked as the current page on each admin page.
func TestAdminNav(t *testing.T) {
	t.Parallel()
	tabs := []string{"/admin/users", "/admin/export", "/admin/tasks"}

	tests := []struct {
		path       string
		wantActive string
	}{
		{"/admin/users", "/admin/users"},
		{"/admin/export", "/admin/export"},
		{"/admin/tasks", "/admin/tasks"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := getPage(t, newTestServer(t), tt.path)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tt.path, w.Code, http.StatusOK)
			}
			for _, tab := range tabs {
				if tab == tt.wantActive {
					assertBodyContains(t, w, `href="`+tab+`" aria-current="page"`)
				} else {
					assertBodyNotContains(t, w, `href="`+tab+`" aria-current`)
				}
			}
		})
	}
}
