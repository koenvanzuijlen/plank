package server

import (
	"context"
	"net/http"
	"time"

	"github.com/koenvanzuijlen/plank/internal/database"
)

// userLocation returns the time zone of user. It returns the time zone of the server if the user has none, or if the
// stored name does not load.
func userLocation(user database.User) *time.Location {
	if user.TimeZone == nil {
		return time.Local
	}
	loc, err := time.LoadLocation(*user.TimeZone)
	if err != nil {
		return time.Local
	}
	return loc
}

// userNow returns the current time in the time zone of the signed-in user, so its date is "today" for that user.
func (server *Server) userNow(r *http.Request) time.Time {
	return server.now().In(userLocation(currentUser(r)))
}

// currentYearContextKey is the context key of the current year of the signed-in user. The type is unexported, so no
// other package can use it.
type currentYearContextKey struct{}

// withCurrentYear returns a copy of ctx that carries year, the current year in the time zone of the signed-in user.
func withCurrentYear(ctx context.Context, year int) context.Context {
	return context.WithValue(ctx, currentYearContextKey{}, year)
}

// currentYearFromContext returns the year that withCurrentYear stored in ctx. It reports false if ctx has no year.
func currentYearFromContext(ctx context.Context) (int, bool) {
	year, ok := ctx.Value(currentYearContextKey{}).(int)
	return year, ok
}

// currentYear returns the current year of the signed-in user of the request. It panics if the request has no year,
// because only a route without requireUser can cause this.
func currentYear(r *http.Request) int {
	year, ok := currentYearFromContext(r.Context())
	if !ok {
		panic("currentYear: no year in the request context; wrap the route with requireUser")
	}
	return year
}
