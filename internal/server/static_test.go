package server

import (
	"maps"
	"net/http"
	"testing"
	"testing/fstest"
)

func TestStaticFiles(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	tests := []struct {
		name         string
		path         string
		wantStatus   int
		wantCacheCtl string
	}{
		{"current hash", staticURL("css/app.css"), http.StatusOK, "public, max-age=31536000, immutable"},
		{"other hash", "/static/css/app.css?v=0000000000000000", http.StatusOK, "public, max-age=3600"},
		{"unknown file", "/static/missing.txt", http.StatusNotFound, ""},
		{"directory", "/static/", http.StatusNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sendRequest(t, server, http.MethodGet, tt.path, "")

			if w.Code != tt.wantStatus {
				t.Errorf("ServeHTTP() status = %d, want %d", w.Code, tt.wantStatus)
			}
			if got := w.Header().Get("Cache-Control"); got != tt.wantCacheCtl {
				t.Errorf("ServeHTTP() Cache-Control = %q, want %q", got, tt.wantCacheCtl)
			}
		})
	}
}

func TestHashFiles(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"static/css/app.css": {Data: []byte("a")},
		"static/js/app.js":   {Data: []byte("b")},
	}
	want := map[string]string{
		"static/css/app.css": "ca978112ca1bbdca",
		"static/js/app.js":   "3e23e8160039594a",
	}

	if got := hashFiles(fsys); !maps.Equal(got, want) {
		t.Errorf("hashFiles() = %v, want %v", got, want)
	}
}
