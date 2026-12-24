// Package igdb provides a client for interacting with the IGDB API via Twitch authentication.
package igdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxAttempts is the number of times query sends a request that IGDB rejects with 429 Too Many Requests.
const maxAttempts = 3

// requestTimeout is the longest time that query may take: the token, all attempts and the waits between them.
const requestTimeout = 10 * time.Second

// errRateLimited is returned by queryOnce when IGDB responds with 429 Too Many Requests (more than 4 requests per
// second).
var errRateLimited = errors.New("rate limited")

// Client represents an IGDB API client authenticated via Twitch.
type Client struct {
	baseURL      string
	tokenURL     string
	httpClient   *http.Client
	clientID     string
	clientSecret string
	tokenMu      sync.Mutex
	token        string
	tokenExpiry  time.Time
	retryDelay   time.Duration // wait after the first 429; it doubles after each next one
}

// New creates a new IGDB API client with the provided Twitch client ID and client secret.
func New(clientID, clientSecret string) *Client {
	return &Client{
		httpClient:   &http.Client{},
		clientID:     clientID,
		clientSecret: clientSecret,
		baseURL:      "https://api.igdb.com/v4",
		tokenURL:     "https://id.twitch.tv/oauth2/token",
		retryDelay:   250 * time.Millisecond,
	}
}

// accessToken retrieves a valid access token for the IGDB API, refreshing it if necessary.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	if c.token != "" && time.Now().Before(c.tokenExpiry.Add(-1*time.Minute)) {
		return c.token, nil
	}

	queryParams := url.Values{}
	queryParams.Set("client_id", c.clientID)
	queryParams.Set("client_secret", c.clientSecret)
	queryParams.Set("grant_type", "client_credentials")
	endpoint := c.tokenURL + "?" + queryParams.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("do request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024))
		return "", fmt.Errorf("unexpected status code: %d, body: %s", resp.StatusCode, string(body))
	}

	type tokenResponse struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		TokenType   string `json:"token_type"`
	}
	var tr tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if tr.AccessToken == "" {
		return "", errors.New("token response contained no access_token")
	}

	c.token = tr.AccessToken
	c.tokenExpiry = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	return c.token, nil
}

// query dispatches a request to the specified IGDB API endpoint with the given request body and decodes the response
// into the provided output parameter. A request that IGDB rejects with 429 is sent again, up to maxAttempts times in
// total, after a wait of retryDelay that doubles each time. The wait stops when ctx ends; ctx.Err() is returned then.
// The whole call takes at most requestTimeout.
func (c *Client) query(ctx context.Context, endpoint, body string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	token, err := c.accessToken(ctx)
	if err != nil {
		return fmt.Errorf("get access token: %w", err)
	}

	for attempt := range maxAttempts {
		lastAttempt := attempt == maxAttempts-1
		err = c.queryOnce(ctx, endpoint, body, token, out)
		if err == nil {
			return nil
		}
		if !errors.Is(err, errRateLimited) {
			return err
		}
		if !lastAttempt {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.retryDelay << attempt):
			}
		}
	}
	return fmt.Errorf("rate limited after %d attempts: %w", maxAttempts, err)
}

// batchSize is the most IDs in one request, and the most records that IGDB returns for one request.
const batchSize = 500

// queryAll returns all records of endpoint that match body, sorted by ID. body has the fields and the filter, without
// a sort, a limit or an offset. It asks for pages of batchSize records until a page is not full. Returns an error if
// a request fails.
func queryAll[T any](ctx context.Context, c *Client, endpoint, body string) ([]T, error) {
	var records []T
	for offset := 0; ; offset += batchSize {
		request := fmt.Sprintf("%s sort id asc; limit %d; offset %d;", body, batchSize, offset)
		var page []T
		if err := c.query(ctx, endpoint, request, &page); err != nil {
			return nil, err
		}
		records = append(records, page...)
		if len(page) < batchSize {
			return records, nil
		}
	}
}

// idList returns ids as a comma-separated list for a filter in an IGDB query, for example "1942,13166".
func idList[T ~int | ~int64](ids []T) string {
	strIDs := make([]string, len(ids))
	for i, id := range ids {
		strIDs[i] = strconv.FormatInt(int64(id), 10)
	}
	return strings.Join(strIDs, ",")
}

// queryOnce sends one request to the given IGDB API endpoint with token and body, and decodes the response into out.
// query adds the timeout and the token around it.
func (c *Client) queryOnce(ctx context.Context, endpoint, body, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+endpoint, strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Client-ID", c.clientID)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode == http.StatusTooManyRequests {
		_, _ = io.Copy(io.Discard, resp.Body)
		return errRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024))
		return fmt.Errorf("unexpected status code: %d, body: %s", resp.StatusCode, string(respBody))
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
