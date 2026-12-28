package igdb

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// TestQueryRetry checks that a query sends a request again only after status 429, and at most three times in total.
func TestQueryRetry(t *testing.T) {
	tests := []struct {
		name            string
		statuses        []int // the status of each response, in order
		wantCalls       int
		wantErr         bool
		wantRateLimited bool
	}{
		{"success after a retry", []int{429, 200}, 2, false, false},
		{"always rate limited", []int{429, 429, 429}, 3, true, true},
		{"other error", []int{400}, 1, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				// A call that the test does not expect gets the last status again.
				w.WriteHeader(tt.statuses[min(calls, len(tt.statuses))-1])
				_, _ = w.Write([]byte(`[]`))
			})
			client.retryDelay = time.Millisecond

			_, err := client.SearchGames(t.Context(), "zelda")
			if (err != nil) != tt.wantErr {
				t.Errorf("SearchGames() error = %v, want error %v", err, tt.wantErr)
			}
			if got := errors.Is(err, errRateLimited); got != tt.wantRateLimited {
				t.Errorf("SearchGames() error = %v, want errRateLimited %v", err, tt.wantRateLimited)
			}
			if calls != tt.wantCalls {
				t.Errorf("SearchGames() calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

// TestQueryContextEndsDuringWait checks that the wait before a retry stops when the context ends.
func TestQueryContextEndsDuringWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// A network connection stops the fake clock, so the client gets a transport without a network.
		client := New("id", "secret")
		client.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody}, nil
		})
		client.token = "fake"
		client.tokenExpiry = time.Now().Add(time.Hour)
		client.retryDelay = time.Second

		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()

		start := time.Now()
		_, err := client.SearchGames(ctx, "zelda")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("SearchGames() error = %v, want %v", err, context.DeadlineExceeded)
		}
		if elapsed := time.Since(start); elapsed != 50*time.Millisecond {
			t.Errorf("SearchGames() took %v, want %v", elapsed, 50*time.Millisecond)
		}
	})
}

// roundTripFunc is an http.RoundTripper that answers each request with the function itself.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip returns the result of f for r.
func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// TestQueryHeaders checks that a request to IGDB has the client ID and the access token.
func TestQueryHeaders(t *testing.T) {
	var header http.Header
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		header = r.Header
		_, _ = w.Write([]byte(`[]`))
	})

	if _, err := client.SearchGames(t.Context(), "zelda"); err != nil {
		t.Fatalf("SearchGames() failed: %v", err)
	}
	if got := header.Get("Client-ID"); got != "id" {
		t.Errorf("Client-ID = %q, want %q", got, "id")
	}
	if got := header.Get("Authorization"); got != "Bearer fake" {
		t.Errorf("Authorization = %q, want %q", got, "Bearer fake")
	}
}

func TestAccessTokenErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{"rejected secret", 401, `{"status":401,"message":"invalid client secret"}`, "invalid client secret"},
		{"not JSON", 200, `token: abc`, "decode response"},
		{"no access token", 200, `{"expires_in":3600}`, "no access_token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestTokenClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})

			_, err := client.accessToken(t.Context())
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("accessToken() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestAccessTokenCaching checks that a second call uses the token of the first call, unless that token ends within a
// minute.
func TestAccessTokenCaching(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		wantRequests int
	}{
		{"valid token", `{"access_token":"fake","expires_in":3600}`, 1},
		{"token that ends soon", `{"access_token":"fake","expires_in":30}`, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			client := newTestTokenClient(t, func(w http.ResponseWriter, _ *http.Request) {
				requests++
				_, _ = w.Write([]byte(tt.body))
			})

			for range 2 {
				if _, err := client.accessToken(t.Context()); err != nil {
					t.Fatalf("accessToken() failed: %v", err)
				}
			}
			if requests != tt.wantRequests {
				t.Errorf("accessToken() requests = %d, want %d", requests, tt.wantRequests)
			}
		})
	}
}

func TestAccessTokenConcurrency(t *testing.T) {
	hits := 0
	client := newTestTokenClient(t, func(w http.ResponseWriter, _ *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"access_token":"fake","expires_in":3600}`))
	})

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { _, _ = client.accessToken(t.Context()) })
	}
	wg.Wait()

	if hits != 1 {
		t.Errorf("token endpoint hits = %d, want 1", hits)
	}
}
