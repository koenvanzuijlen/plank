package igdb

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// newTestTokenClient returns a Client whose Twitch token endpoint is served by handler.
func newTestTokenClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client := New("id", "secret")
	client.tokenURL = srv.URL
	return client
}

// newTestClient returns a Client with a valid token whose IGDB API endpoint is served by handler.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	client := newTestTokenClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"fake","expires_in":3600}`))
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client.baseURL = srv.URL
	return client
}

// newRecordingClient returns a Client whose IGDB API endpoint answers each request with the next element of
// responses, and the last element after that. The returned slice pointer holds the body of each request, in order.
func newRecordingClient(t *testing.T, responses ...[]byte) (*Client, *[]string) {
	t.Helper()
	var bodies []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		_, _ = w.Write(responses[min(len(bodies), len(responses))-1])
	})
	return client, &bodies
}

// readFixture returns the content of the file name in testdata.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("os.ReadFile() failed: %v", err)
	}
	return b
}

// releaseDate returns an IGDB release date entry with the given fields.
func releaseDate(platform, date int64, format, status string) ReleaseDate {
	entry := ReleaseDate{Platform: platform, Date: date}
	entry.DateFormat.Format = format
	entry.Status.Name = status
	return entry
}
