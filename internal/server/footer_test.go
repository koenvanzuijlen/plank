package server

import (
	"strings"
	"testing"
)

// TestFooterShowsVersion checks that a rendered page shows the version, the source URL and the IGDB URL in the footer.
func TestFooterShowsVersion(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	body := getPage(t, server, "/library").Body.String()
	for _, want := range []string{testVersion, sourceURL, igdbURL} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}
