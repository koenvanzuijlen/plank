package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestSignInURL tests which requests carry the requested page as next.
func TestSignInURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		method string
		target string
		want   string
	}{
		{"page", http.MethodGet, "/library", "/sign-in?next=%2Flibrary"},
		{
			"page with query", http.MethodGet, "/library?status=backlog&status=shelved",
			"/sign-in?next=%2Flibrary%3Fstatus%3Dbacklog%26status%3Dshelved",
		},
		{"home", http.MethodGet, "/", "/sign-in"},
		{"post", http.MethodPost, "/games/1942/library", "/sign-in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, tt.target, nil)
			if got := signInURL(r); got != tt.want {
				t.Errorf("signInURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestNextPath tests which next values are accepted as local paths.
func TestNextPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"empty", "", "/"},
		{"home", "/", "/"},
		{"page", "/games/1942", "/games/1942"},
		{"page with query", "/library?status=backlog&sort=title", "/library?status=backlog&sort=title"},
		{"relative path", "library", "/"},
		{"other host", "//evil.example/", "/"},
		{"backslash host", "/\\evil.example/", "/"},
		{"absolute URL", "https://evil.example/", "/"},
		{"javascript URL", "javascript:alert(1)", "/"},
		{"control character", "/\t/evil.example/", "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nextPath(tt.raw); got != tt.want {
				t.Errorf("nextPath(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

// TestFormNextPath tests which form values next give the fallback, a local path or the home page.
func TestFormNextPath(t *testing.T) {
	t.Parallel()
	const fallback = "/games/1942#lists"
	tests := []struct {
		name string
		body string
		want string
	}{
		{"no next", "", fallback},
		{"empty next", "next=", fallback},
		{"local path", "next=%2Fsearch%3Fq%3Dwitcher%23result-1942", "/search?q=witcher#result-1942"},
		{"other site", "next=https%3A%2F%2Fexample.com", "/"},
		{"protocol-relative", "next=%2F%2Fexample.com", "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if got := formNextPath(r, fallback); got != tt.want {
				t.Errorf("formNextPath(%q) = %q, want %q", tt.body, got, tt.want)
			}
		})
	}
}
