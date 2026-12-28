package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/koenvanzuijlen/plank/internal/auth"
	"github.com/koenvanzuijlen/plank/internal/database"
)

// sessionCookieName is the name of the cookie that holds the session token.
const sessionCookieName = "plank_session"

// startSession signs in the user: it stores a new session and sends its cookie.
// Returns an error if the session cannot be stored.
func (server *Server) startSession(ctx context.Context, w http.ResponseWriter, userID int64) error {
	token := auth.NewSessionToken()
	expiresAt, err := server.store.CreateSession(ctx, userID, auth.HashSessionToken(token), time.Now().UTC())
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	server.setSessionCookie(w, token, expiresAt)
	return nil
}

// setSessionCookie sends the session cookie with token. The browser keeps it until expiresAt. JavaScript cannot read
// it, and the browser sends it only with same-site requests and top-level navigation.
func (server *Server) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Expires:  expiresAt,
		Path:     "/",
		HttpOnly: true,
		Secure:   server.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// signedInUser returns the user of the session cookie of r. ok is false when r has no session cookie or the session
// is unknown or expired. An unknown session also clears the cookie. It sends the session cookie again when the
// session was renewed. Returns an error if the session lookup fails.
func (server *Server) signedInUser(w http.ResponseWriter, r *http.Request) (user database.User, ok bool, err error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return database.User{}, false, nil
	}

	session, err := server.store.GetSession(r.Context(), auth.HashSessionToken(cookie.Value), time.Now().UTC())
	if err != nil {
		if errors.Is(err, database.ErrSessionNotFound) {
			server.clearSessionCookie(w)
			return database.User{}, false, nil
		}
		return database.User{}, false, fmt.Errorf("session user: %w", err)
	}

	if session.Renewed {
		server.setSessionCookie(w, cookie.Value, session.ExpiresAt)
	}

	return session.User, true, nil
}

// clearSessionCookie tells the browser to delete the session cookie.
func (server *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		MaxAge:   -1,
		Path:     "/",
		HttpOnly: true,
		Secure:   server.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// sessionTokenHash returns the hash of the session token in the cookie of r, or "" if r has no session cookie.
// Behind requireUser, the cookie is always there.
func sessionTokenHash(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return auth.HashSessionToken(cookie.Value)
}

// userContextKey is the context key of the signed-in user. The type is unexported, so no other package can use it.
type userContextKey struct{}

// withUser returns a copy of ctx that carries user.
func withUser(ctx context.Context, user database.User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

// currentUser returns the signed-in user of the request. It panics if the request has no user, because only a route
// without requireUser can cause this.
func currentUser(r *http.Request) database.User {
	user, ok := userFromContext(r.Context())
	if !ok {
		panic("currentUser: no user in the request context; wrap the route with requireUser")
	}
	return user
}

// userFromContext returns the user that withUser stored in ctx. It reports false if ctx has no user.
func userFromContext(ctx context.Context) (database.User, bool) {
	user, ok := ctx.Value(userContextKey{}).(database.User)
	return user, ok
}
