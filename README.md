<h1 align="center">
  <img src=".github/assets/readme-logo.svg" alt="Plank" width="267" height="96">
</h1>

<p align="center"><em>"Wat heb ik nog op de plank?"</em></p>

A self-hosted game tracker: log the games you play, rate them, record playthroughs, and keep track of what you own on which platform. Game data comes from [IGDB](https://www.igdb.com/).

## Running with Docker

You need a Twitch app for access to IGDB. Create one in the [Twitch developer console](https://dev.twitch.tv/console/apps) with the client type "Confidential", and copy its client ID and a client secret.

```sh
docker run -d --name plank -p 8080:8080 --env-file .env -v plank-data:/data koenvanzuijlen/plank:latest
```

`.env` holds the settings below; start from [`.env.example`](.env.example). The database lives in the `plank-data` volume. The container runs as a non-root user.

Images are published to [Docker Hub](https://hub.docker.com/r/koenvanzuijlen/plank) for every release. Use `:2` to get updates without breaking changes.

Plank needs a current browser with JavaScript.

### First start

On the first start, Plank asks you to create the admin account. On an existing installation, your library and wishlist move to this account. After that, every page needs a signed-in user. If Plank is reachable from the internet, serve it over HTTPS and set `SECURE_COOKIES=true`.

### Backups

Plank stores everything in one SQLite file in `/data`. To back it up, stop the container and copy the volume. Before Plank runs a database migration after an update, it writes a backup next to the database, for example `plank.db.v1.bak`.

## Configuration

Plank is configured with environment variables.

Plank does not start when one of these variables is empty. Remove a variable to use its default value. `TZ` is an exception: an empty `TZ` means UTC.

| Variable                | Default                                 | Description                                                                                                                                                                                                                                  |
| ----------------------- | --------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `TWITCH_CLIENT_ID`      | required                                | Client ID of your Twitch app, for IGDB access.                                                                                                                                                                                               |
| `TWITCH_CLIENT_SECRET`  | required                                | Client secret of your Twitch app.                                                                                                                                                                                                            |
| `TZ`                    | system time zone (UTC in Docker)        | Time zone of the server, for example `Europe/Amsterdam`. Users without an own time zone in the settings use it.                                                                                                                              |
| `DATABASE_PATH`         | `plank.db` (`/data/plank.db` in Docker) | Location of the SQLite database. Backups made before migrations are stored next to it.                                                                                                                                                       |
| `PORT`                  | `8080`                                  | Port to listen on. In Docker, change the host side of `-p` instead.                                                                                                                                                                          |
| `SECURE_COOKIES`        | `false`                                 | Set to `true` when Plank is served over HTTPS. The browser then sends the session cookie only over HTTPS.                                                                                                                                    |
| `IGDB_REFRESH_SCHEDULE` | `0 4 * * *`                             | When Plank refreshes the game data and the lists of genres, themes, game modes and platforms from IGDB, as a cron expression in the time zone of `TZ`. Set to `off` to turn the schedule off. Plank also refreshes the lists at every start. |

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md) for the development setup and conventions.

## Why "Plank"?

_Plank_ is Dutch for "shelf"; the place where you used to store games. Before buying a game this software helps you answer the question _"Wat heb ik nog op de plank?"_ ("What do I still have on the shelf?").

## License

Plank is licensed under the [GNU Affero General Public License v3.0 or later](LICENSE).
