package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/koenvanzuijlen/plank/internal/database"
	"github.com/koenvanzuijlen/plank/internal/database/dbgen"
)

// TestGameCardZeroValues checks that the detail, the status badge, the rating and the cover show only for non-zero
// values.
func TestGameCardZeroValues(t *testing.T) {
	t.Parallel()
	cover := "https://example.com/cover.jpg"

	tests := []struct {
		name       string
		game       dbgen.Game
		detail     cardDetail
		status     database.GameStatus
		rating     int64
		wantBadge  bool
		wantRating bool
		wantCover  bool
		wantDetail bool
	}{
		{"all set", dbgen.Game{IgdbID: 1942, Title: "A", CoverUrl: &cover}, cardDetail{Text: "Added 2 Feb 2026"}, "playing", 4, true, true, true, true},
		{"zero values", dbgen.Game{IgdbID: 1942, Title: "A"}, cardDetail{}, "", 0, false, false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := gameCard(tt.game, tt.detail, tt.status, tt.rating).Render(t.Context(), &buf); err != nil {
				t.Fatalf("Render() failed: %v", err)
			}
			body := buf.String()
			checks := []struct {
				substr string
				want   bool
			}{
				{"game-card__status", tt.wantBadge},
				{"out of 5", tt.wantRating},
				{"<img", tt.wantCover},
				{"Added 2 Feb 2026", tt.wantDetail},
				{"text-muted", tt.wantDetail},
			}
			for _, c := range checks {
				if got := strings.Contains(body, c.substr); got != c.want {
					t.Errorf("contains %q = %v, want %v", c.substr, got, c.want)
				}
			}
		})
	}
}

// TestGameCardRatingDetail checks that a card with the rating as its detail shows the compact rating below the title
// and not over the cover.
func TestGameCardRatingDetail(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	game := dbgen.Game{IgdbID: 1942, Title: "A"}
	if err := gameCard(game, cardDetail{Rating: 9}, "", 9).Render(t.Context(), &buf); err != nil {
		t.Fatalf("Render() failed: %v", err)
	}
	body := buf.String()

	if got := strings.Count(body, `aria-label="4.5 out of 5"`); got != 1 {
		t.Errorf("number of ratings = %d, want 1", got)
	}
	if !strings.Contains(body, "rating-stars--compact") {
		t.Error("the detail does not show the compact rating, want the compact rating")
	}
	if strings.Contains(body, "game-card__rating") {
		t.Error("the cover shows the rating, want no rating")
	}
}
