package igdb

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrGameNotFound is returned when a game cannot be found in the IGDB API.
var ErrGameNotFound = errors.New("game not found")

// searchLimit is the most games that SearchGames asks for. IGDB accepts at most 500 games in one request.
const searchLimit = 500

// batchSize is the most IDs that GamesByIDs and DLCsOfGames put in one request, and the most records that IGDB returns
// for one request. DLCsOfGames and NamedItems ask for pages of this size.
const batchSize = 500

// searchFields defines the fields that SearchGames requests: enough for a search result. The search never saves a
// game, so it leaves out the data that only the catalog needs.
const searchFields = "parent_game,name,game_type,cover.url,first_release_date,summary,platforms.name,total_rating_count"

// gameFields defines the fields that the requests which save games to the catalog ask for: the search fields, plus
// the data that the game page shows.
const gameFields = searchFields + ",genres.name,themes.name,game_modes.name,involved_companies.company.name,involved_companies.developer,involved_companies.publisher,collections.name,franchises.name,release_dates.platform,release_dates.date,release_dates.date_format.format,release_dates.status.name"

// Cover represents the cover image of a game retrieved from the IGDB API.
type Cover struct {
	URL string `json:"url"`
}

// NamedItem is an IGDB record that Plank uses only by its ID and its name, such as a platform, a genre, a theme, a
// game mode, a company, a series or a franchise.
type NamedItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// InvolvedCompany is a company that worked on a game, with its roles. IGDB has more roles than developer and
// publisher; Plank uses only these two.
type InvolvedCompany struct {
	Company   NamedItem `json:"company"`
	Developer bool      `json:"developer"`
	Publisher bool      `json:"publisher"`
}

// Game represents a video game retrieved from the IGDB API.
type Game struct {
	ID                int64             `json:"id"`
	ParentGameID      int64             `json:"parent_game"`
	Name              string            `json:"name"`
	GameType          GameType          `json:"game_type"`
	Cover             Cover             `json:"cover"`
	FirstReleaseDate  int64             `json:"first_release_date"`
	Summary           string            `json:"summary"`
	Platforms         []NamedItem       `json:"platforms"`
	Genres            []NamedItem       `json:"genres"`
	Themes            []NamedItem       `json:"themes"`
	GameModes         []NamedItem       `json:"game_modes"`
	InvolvedCompanies []InvolvedCompany `json:"involved_companies"`
	Series            []NamedItem       `json:"collections"`
	Franchises        []NamedItem       `json:"franchises"`
	ReleaseDates      []ReleaseDate     `json:"release_dates"`
	// TotalRatingCount is the number of user and critic ratings. Unrated games have 0.
	TotalRatingCount int `json:"total_rating_count"`
}

// CoverURL returns the URL of the game's cover image, or an empty string if no cover is available. It replaces the
// default thumbnail size with a larger cover size.
func (g Game) CoverURL() string {
	if g.Cover.URL == "" {
		return ""
	}
	return "https:" + strings.ReplaceAll(g.Cover.URL, "t_thumb", "t_cover_big")
}

// ReleasedAt returns the first release date of the game in UTC, or the zero time if IGDB has no date.
func (g Game) ReleasedAt() time.Time {
	return unixTime(g.FirstReleaseDate)
}

// ReleaseYear returns the year the game was first released, or 0 if the release date is not available.
func (g Game) ReleaseYear() int {
	if g.ReleasedAt().IsZero() {
		return 0
	}
	return g.ReleasedAt().Year()
}

// queryStringEscaper escapes the characters that end or change a quoted string in an IGDB query.
var queryStringEscaper = strings.NewReplacer(`"`, `\"`, `\`, `\\`)

// SearchGames searches IGDB for standalone games with a platform that match query. It returns at most 500 games,
// most rated first. Games with the same number of ratings, such as unrated games, keep the order of the IGDB text
// search. The text search also finds names whose words aren't next to each other and names with accents.
func (c *Client) SearchGames(ctx context.Context, query string) ([]Game, error) {
	escaped := queryStringEscaper.Replace(query)

	body := fmt.Sprintf(
		`search "%s"; where platforms != null & game_type = (%s); fields %s; limit %d;`,
		escaped,
		gameTypeFilter(StandaloneGameTypes),
		searchFields,
		searchLimit,
	)
	var games []Game
	if err := c.query(ctx, "/games", body, &games); err != nil {
		return nil, fmt.Errorf("search games: %w", err)
	}

	slices.SortStableFunc(games, func(a, b Game) int {
		return cmp.Compare(b.TotalRatingCount, a.TotalRatingCount)
	})

	return games, nil
}

// GameByID returns the game with the given IGDB ID. Returns ErrGameNotFound if there is no such game.
func (c *Client) GameByID(ctx context.Context, id int64) (Game, error) {
	body := fmt.Sprintf(`where id = %d; fields %s;`, id, gameFields)

	var games []Game
	if err := c.query(ctx, "/games", body, &games); err != nil {
		return Game{}, fmt.Errorf("query games: %w", err)
	}
	if len(games) == 0 {
		return Game{}, fmt.Errorf("game %d: %w", id, ErrGameNotFound)
	}
	return games[0], nil
}

// GamesByIDs returns the games with the given IGDB IDs, in requests of at most batchSize IDs. IGDB IDs without a game
// are left out of the result, so the result can be shorter than ids. No IDs gives no request and no games. Returns an
// error if a request fails.
func (c *Client) GamesByIDs(ctx context.Context, ids []int64) ([]Game, error) {
	var games []Game
	for chunk := range slices.Chunk(ids, batchSize) {
		body := fmt.Sprintf(`where id = (%s); fields %s; limit %d;`, idList(chunk), gameFields, batchSize)
		var page []Game
		if err := c.query(ctx, "/games", body, &page); err != nil {
			return nil, fmt.Errorf("query games: %w", err)
		}
		games = append(games, page...)
	}
	return games, nil
}

// DLCs returns the DLC of the game with the given IGDB ID (types in DLCGameTypes). A game without DLC gives an empty
// slice, not an error.
func (c *Client) DLCs(ctx context.Context, parentID int64) ([]Game, error) {
	body := fmt.Sprintf(`where parent_game = %d & game_type = (%s); fields %s; limit 500;`, parentID, gameTypeFilter(DLCGameTypes), gameFields)

	var dlcs []Game
	if err := c.query(ctx, "/games", body, &dlcs); err != nil {
		return nil, fmt.Errorf("query DLCs: %w", err)
	}

	return dlcs, nil
}

// DLCsOfGames returns the DLC (types in DLCGameTypes) of the games with the given IGDB IDs. Each DLC has the IGDB ID of
// its game in ParentGameID. It asks for at most batchSize parents per request, and pages through the results in pages
// of batchSize. No IDs gives no request and no DLC. Returns an error if a request fails.
func (c *Client) DLCsOfGames(ctx context.Context, parentIDs []int64) ([]Game, error) {
	var dlcs []Game
	for chunk := range slices.Chunk(parentIDs, batchSize) {
		for offset := 0; ; offset += batchSize {
			body := fmt.Sprintf(`where parent_game = (%s) & game_type = (%s); fields %s; sort id asc; limit %d; offset %d;`, idList(chunk), gameTypeFilter(DLCGameTypes), gameFields, batchSize, offset)
			var page []Game
			if err := c.query(ctx, "/games", body, &page); err != nil {
				return nil, fmt.Errorf("query DLCs: %w", err)
			}
			dlcs = append(dlcs, page...)
			if len(page) < batchSize {
				break
			}
		}
	}
	return dlcs, nil
}

// idList returns ids as a comma-separated list for an APICalypse filter, for example "1942,13166".
func idList(ids []int64) string {
	strIDs := make([]string, len(ids))
	for i, id := range ids {
		strIDs[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(strIDs, ",")
}
