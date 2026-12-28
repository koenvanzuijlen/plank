package server

import (
	"net/http"
	"testing"
)

func TestBasicRouting(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)

	tests := []struct {
		name           string
		method         string
		route          string
		expectedStatus int
	}{
		{"health", "GET", "/health", http.StatusOK},
		{"library", "GET", "/", http.StatusOK},
		{"invalid method", "POST", "/health", http.StatusMethodNotAllowed},
		{"unknown route", "GET", "/nonexistent", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sendRequest(t, server, tt.method, tt.route, "")

			if w.Code != tt.expectedStatus {
				t.Errorf("ServeHTTP() status = %d, want %d", w.Code, tt.expectedStatus)
			}
		})
	}
}
