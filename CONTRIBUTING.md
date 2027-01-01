# Contributing to Plank

This guide is for developers. To run Plank, see the [README](README.md).

## Setup

Plank needs [mise](https://mise.jdx.dev/). mise installs Go and Node in the versions that the project uses.

```sh
mise install
cp .env.example .env    # add your Twitch credentials
mise setup              # node_modules/, the generated files, dev tools in .tools/ for the VS Code extensions
mise start
```

The app runs on `http://localhost:8080` and uses `plank.db` in the repository folder. `mise run start-fresh` deletes that database first.

To build the Docker image locally:

```sh
docker build --build-arg VERSION=1.2.3 -t plank .
```

`VERSION` sets the version that Plank shows and logs at startup. Without `VERSION`, the image reports `dev`.

## Tasks

| Task                      | What it does                                                        |
| ------------------------- | ------------------------------------------------------------------- |
| `mise run check`          | Runs all checks: format, lint and tests.                            |
| `mise run test`           | Runs all tests with the race detector.                              |
| `mise run lint`           | Runs golangci-lint, and oxlint on the scripts.                      |
| `mise run vulncheck`      | Checks for known vulnerabilities with govulncheck.                  |
| `mise run gen`            | Generates the Go code, the script and the icons.                    |
| `mise run fmt`            | Formats all files with oxfmt, sql-formatter and templ.              |
| `mise run fmt-check`      | Checks the format of all files with oxfmt, sql-formatter and templ. |
| `mise run build`          | Builds the binary `plank` in the repository folder.                 |
| `mise run migrate-new`    | Creates a new migration.                                            |
| `mise run migrate-status` | Shows which migrations ran on `plank.db` (or `DATABASE_PATH`).      |
| `mise run migrate-down`   | Rolls back the last migration on `plank.db` (or `DATABASE_PATH`).   |

CI runs these checks and govulncheck on every pull request. Run `mise run check` before you push.

## Commits and pull requests

- Each commit is one change that builds and passes the tests on its own.
- Each pull request is one change that is useful on its own, with one or more commits. A large feature is split into several pull requests.
- Start each pull request on a new branch from an updated `main`.
- Each commit message and each pull request title is a [Conventional Commit](https://www.conventionalcommits.org/): `feat(library): …`, `fix: …`. Pull requests are squash merged, so the title becomes the commit message on `main` and the line in the changelog.
- The types `feat`, `fix`, `perf`, `revert` and `deps` appear in the changelog. The types `build`, `ci`, `docs`, `refactor`, `style` and `test` do not. Do not use `chore`.
- Use a feature as the scope (`library`, `wishlist`, `lists`, `game`, `search`, `home`, `dlc`, `account`, `admin`, `stats`), not a Go package. Leave the scope out when no feature fits.
- The description has the sections Summary, Changes and Tests. It contains no instructions for the reader, such as steps before the merge.
- Do not use `BEGIN_COMMIT_OVERRIDE`.

## Code

[AGENTS.md](AGENTS.md) holds the design rules, the code style, the rules for doc comments and the rules for tests. They apply to people and to AI tools.

## Generated files

| Files                              | Source                            | Tool            |
| ---------------------------------- | --------------------------------- | --------------- |
| `internal/database/dbgen/`         | The queries and the migrations    | sqlc            |
| `internal/server/*_templ.go`       | `internal/server/*.templ`         | templ           |
| `internal/server/static/js/app.js` | `internal/server/browser/`        | esbuild         |
| `internal/server/icons/*.svg`      | `internal/server/icons/icons.txt` | `lucide-static` |
| `internal/server/static/icons/`    | The license of the icons          | `lucide-static` |

Git ignores these files. The tasks that compile Go code generate them first. Run `mise run gen` yourself when the editor shows old code or missing code: after a change to a source, after `git pull` and after a switch to another branch. Run `mise setup` instead when `package-lock.json` changed.

The commands are in `scripts/generate-assets.sh`, which needs the npm packages, and `scripts/generate-code.sh`, which needs only Go. mise and the `Dockerfile` run both scripts.

## Migrations

Migrations are in `internal/database/migrations`. A migration on `main` never changes: CI fails a pull request that edits, deletes or renames one. Add a new migration with `mise run migrate-new <name>`. Plank backs up the database before it runs new migrations.

`mise run fmt` formats new migrations. `scripts/format-sql.mjs` lists the migrations that it skips, because a migration on `main` never changes. When an update of `sql-formatter` changes the layout of a migration on `main`, add that migration to `frozenMigrations` in the script.

## SQL

### Formatting

`scripts/format-sql.mjs` formats the queries and the migrations with [sql-formatter](https://github.com/sql-formatter-org/sql-formatter), and holds the options. The option `paramTypes` marks `sqlc.arg(…)`, `sqlc.embed(…)` and `sqlc.slice(…)` as parameters, so the formatter does not put a space before the parenthesis. sqlc does not recognize these calls with a space.

VS Code formats SQL on save with the same script, through the extension Custom Local Formatters.

Put the conditions of a join with more than one condition in parentheses, so the formatter indents them.

After a change to a query, run `mise run fmt`, then `mise run gen`.

### sqlc

- Check the generated row type after a `LEFT JOIN`. A `LEFT JOIN` on a subquery gives `string` where `*string` is necessary, and then fails on `NULL`. Put the condition as `IN (subquery)` in the `ON`.
- Name parameters with `sqlc.arg(name)`. Use `IN (sqlc.slice(name))` for a list.
- Do not write the keyword `NULL` on a column that can be null. sqlc then generates `interface{}`.
- sqlc does not check every column name, for example in `DO UPDATE SET`. Write a test that runs each new query.
- sqlc does not find a `WITH` in a `DELETE`. Use a correlated `NOT EXISTS` or `IN (subquery)`.
- A `NULL` passes a `CHECK`, because SQLite refuses a row only when the check is false.

## Icons

The icons come from the npm package [`lucide-static`](https://lucide.dev/guide/packages/lucide-static). `internal/server/icons/icons.txt` lists the icons that the app uses, one name per line. `mise run gen` copies these icons from `node_modules` into `internal/server/icons/`, and the Lucide license into `internal/server/static/icons/`. The binary contains both.

To add an icon, add its name to `icons.txt` and run `mise run gen`. Use the icon in a template with `@icon("<name>")`.

## Scripts

The scripts are TypeScript modules in `internal/server/browser/`, one per subject. `app.ts` imports them. `mise run gen` runs esbuild, and esbuild writes `internal/server/static/js/app.js`. The binary embeds that file.

After a change to a script, restart `mise start` and reload the page.

`mise run lint` checks the types and the lint rules with oxlint. The scripts have no automatic tests. After a change, try every changed action in the browser, also with the keyboard.

## CSS

### File and layers

All styles are in one file, `internal/server/static/css/app.css`. There is no build step. The file declares four cascade layers in this order: `@layer reset, base, components, utilities`. A later layer wins over an earlier layer.

- `reset` removes browser defaults: margins, list markers, the fieldset frame and the summary marker. It also keeps elements with the `hidden` attribute hidden.
- `base` holds the tokens in `:root`, the themes, the styles of plain elements, the focus ring and the reduced motion rule.
- `components` holds all components, in sections: page layout, icons, form controls, forms, actions, status and rating, boxes, charts, game lists, game page, search and account pages. Each section starts with a comment `/* === <name> === */`. Put a new rule in the section of its component.
- `utilities` holds single-purpose classes. They win over every component.

### Tokens

The tokens are custom properties in `:root`. Use a token when one exists, for example `var(--radius)`, `var(--font-size-small)` or `var(--width-form)`. Add a token only for a value that occurs more than once.

Every color is `light-dark(<light value>, <dark value>)`, so it works in both themes. A new color outside `:root` also needs `light-dark()`.

### Class names

The class names follow [BEM](https://getbem.com/): `block`, `block__element` and `block--modifier`. Each class sets one style. Give an element its own class instead of a selector by tag name. The tag selectors in `components` have a reason: the `svg` of an icon comes from Lucide and has no class, and the badge toggle checks its radio with `> input`, because a badge `<span>` inside a link must not match.

- A shared component has a generic name, because many features use it: `.button`, `.card`, `.dialog`.
- A feature block has the name of its feature: `.game-copy`, `.admin-user`.
- A mix puts a shared class and a block element class on one element: `<button class="button search-result__action">`. The shared class sets the look. The block element class sets only the position in its parent, such as padding, margin or width. A component has no outer margin of its own.

### Shared components

Use these components before you write a new rule.

| Component         | Modifiers                      | Use                                                                                                                                                                             |
| ----------------- | ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `field`           | `--large`, `--inline`          | A label with its label text and its control. `field__hint` is a hint below the text.                                                                                            |
| `legend`          | `--large`                      | The label text of a fieldset.                                                                                                                                                   |
| `input`           | `--small`                      | A text input, a select or a textarea.                                                                                                                                           |
| `button`          | `--icon`, `--danger`           | A button, or a link that looks like a button. `--danger` destroys data.                                                                                                         |
| `notice`          | `--error`                      | A message at the top of a page or a form. `formError` renders the error notice.                                                                                                 |
| `stacked-form`    |                                | A form with its fields one below the other.                                                                                                                                     |
| `inline-form`     |                                | A form with its fields in a row that wraps.                                                                                                                                     |
| `inline-forms`    |                                | A row of inline forms.                                                                                                                                                          |
| `choice-group`    |                                | A fieldset with one radio button per line.                                                                                                                                      |
| `form-section`    |                                | A heading and a stacked form in a narrow column.                                                                                                                                |
| `action-link`     |                                | A button that looks like a small muted link.                                                                                                                                    |
| `icon-button`     |                                | A round button with only an icon. `dialogIconButton` renders it for a dialog.                                                                                                   |
| `title-row`       |                                | A title with icon buttons at the right end.                                                                                                                                     |
| `action-row`      |                                | A row of action links.                                                                                                                                                          |
| `dialog`          |                                | A window in the center of the page with a form or a confirm. `dialog` and `confirmDialog` render it, and a button with `data-dialog` opens it.                                  |
| `badge-group`     |                                | A row of badge toggles.                                                                                                                                                         |
| `badge-toggle`    | `--inactive`                   | A link, a label or a button around a status badge.                                                                                                                              |
| `cover`           | `--large`, `--small`, `--grid` | A box with the aspect ratio of a game cover. `cover__image` is the image.                                                                                                       |
| `card`            | `--large`                      | A box on the surface color. The block of the card sets its padding and its layout.                                                                                              |
| `stat-list`       | `--compact`                    | A row of stat tiles that wraps.                                                                                                                                                 |
| `stat`            |                                | One number with its label below. Mix it with card.                                                                                                                              |
| `stat-change`     | `--up`, `--down`               | An icon and a number in the color of a change. `statChangeText` renders it.                                                                                                     |
| `chart`           |                                | An SVG chart with CSS tooltips. `columnChart`, `barChart` and `timelineChart` render it.                                                                                        |
| `chart-card`      |                                | The padding of a section with a chart in a card. Mix it with card and page-section.                                                                                             |
| `outcome-color`   | `--<outcome>`                  | Sets `--outcome-color` from the status color of an outcome, for chart bars and legend swatches.                                                                                 |
| `chart-legend`    |                                | A row of color swatches with their names.                                                                                                                                       |
| `dot-list`        |                                | A row of items with a dot between the items.                                                                                                                                    |
| `fact-list`       | `--stacked`                    | A definition list with the terms in one column and the values in the other. Add `text-muted` to a term that is a label. `--stacked` puts each term above its value below 60rem. |
| `comma-list`      |                                | A row of items with a comma after each item except the last.                                                                                                                    |
| `select-form`     |                                | The game grid and the sticky bar of select mode.                                                                                                                                |
| `pager`           |                                | Links to the previous and the next page, with an optional status between them.                                                                                                  |
| `centered-column` | `--wide`                       | A narrow centered column, such as sign-in.                                                                                                                                      |
| `column-pair`     |                                | Two columns side by side that wrap to one column.                                                                                                                               |
| `visually-hidden` |                                | Utility: hides text on screen but keeps it for screen readers.                                                                                                                  |
| `text-muted`      |                                | Utility: the muted text color.                                                                                                                                                  |
| `text-small`      |                                | Utility: the small font size.                                                                                                                                                   |

### Layout and accessibility

- The smallest supported width is 320px. There are two breakpoints: `40rem` for a phone and `60rem` for a narrow window.
- A page never scrolls sideways. A chart and the row of DLC covers scroll in their own box. Use `minmax(0, 1fr)` for a column with free text.
- Color is never the only signal. A status also has an icon, and a text or an `aria-label`.
- The contrast is at least WCAG AA.
- Information that shows on hover also shows on keyboard focus.
- Plank supports current browsers only. `light-dark()` needs Chrome 123, Firefox 120 or Safari 17.5.

### Checks

The CSS is part of the binary. After a CSS change, restart the server and reload the page. Then check the change:

- in the light theme and in the dark theme (Settings → Preferences → Theme),
- in a window of 320px: the page does not scroll sideways,
- with the keyboard: every control shows the focus ring.

`mise run fmt` formats the file. CI checks the format with oxfmt.

## Dependencies

- Dependabot opens weekly pull requests for Go modules, npm packages, Docker images and GitHub actions.
- Add the directory of a new local GitHub action to `.github/dependabot.yml`.
- Do not use `allow` or `ignore` in `.github/dependabot.yml`, because they also apply to security updates.
- Update the Go version in `go.mod`, in `mise.toml` and in the `golang` image of the `Dockerfile` together.
- Update the Node version in `mise.toml` and in the `node` image of the `Dockerfile` together.
- Update a tool with `go get tool`. Do not use `go get -u tool`, because it also updates the dependencies of the tools to versions that the tools do not support.
- After an update, run `go mod tidy` and `mise run check`.

## Releases

release-please keeps one open pull request with the next version and the changelog. The merge of that pull request creates the tag and the GitHub release, and publishes the Docker image. `fix` raises the patch version, `feat` the minor version and a breaking change the major version. release-please writes `CHANGELOG.md` and `.release-please-manifest.json`, so do not edit them.

## Vocabulary

These terms are used the same way in the UI, the code and the database.

| Term                      | Meaning                                                                                                                                                                                          | Schema / code                                                               |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| **catalog**               | Game data cached from IGDB: games, platforms, genres, themes, game modes, companies, series and franchises. Never shown as such.                                                                 | `games`, the tables of the other kinds, and their link tables `game_<kind>` |
| **catalog item**          | Code only: a genre, theme, game mode or platform, which Plank stores by IGDB ID and name. The background task "Refresh genres, themes, game modes and platforms" fetches the full lists.         | `database.CatalogItems`, `igdb.Client.ItemLists`                            |
| **background task**       | A job that Plank runs on a schedule, at every start or on request. The admin page "Tasks" shows each task with its last run.                                                                     | `task_runs`, `server.task`                                                  |
| **library**               | Games and DLC you log: status, rating, notes, playthroughs. Owned or not.                                                                                                                        | `user_games` where `NOT wishlisted`                                         |
| **wishlist**              | Games you want. No status, no copies.                                                                                                                                                            | `user_games` where `wishlisted`                                             |
| **list**                  | A named group of games that you make, with an optional description. Any game, in the library or not.                                                                                             | `game_lists`, `game_list_items`                                             |
| **user game**             | Code only: an entry in either the library or the wishlist.                                                                                                                                       | `user_games`, `GetGame`, `RemoveFromLibrary`                                |
| **owned on**              | The platforms you own a game on. A property of a library game, not a separate list.                                                                                                              | derived from the tables below                                               |
| **owned copy**            | One platform you own a game on.                                                                                                                                                                  | `owned_copies`                                                              |
| **owned DLC**             | A DLC you own on one of your copies of the base game.                                                                                                                                            | `owned_dlc`                                                                 |
| **playthrough**           | One attempt at playing a game, with an outcome.                                                                                                                                                  | `playthroughs`                                                              |
| **account**               | A person who uses Plank, with a username and a password. Each account has its own library and wishlist.                                                                                          | `users`                                                                     |
| **admin**                 | An account with the role `admin`. The first account is an admin.                                                                                                                                 | `users.role`                                                                |
| **sign in, sign out**     | Start and end a session. The UI never says "log in" or "log out".                                                                                                                                | `/sign-in`, `/sign-out`                                                     |
| **session**               | The period in which a browser stays signed in. It lasts 30 days after its last use.                                                                                                              | `sessions`                                                                  |
| **theme**                 | The colors of the pages: "Follow system", "Light" or "Dark". A setting per account. The themes of a game (IGDB data, such as "Fantasy") are catalog items, in the row "Themes" of the game page. | `users.theme`; game themes: `themes`, `game_themes`                         |
| **series**, **franchise** | A series is a group of games, such as "The Witcher". IGDB calls it a collection. A franchise is a larger brand that can hold several series, such as "Star Wars".                                | `series`, `franchises`                                                      |
| **release date**          | The date that a game came out on one platform: the earliest full release in any region, or the early access date.                                                                                | `game_platforms.released_at`                                                |
| **unused game**           | Code only: a catalog game that no library, wishlist, list or owned DLC needs.                                                                                                                    | `DeleteUnusedGames`                                                         |
| **select mode**           | The library or a list with a checkbox on each card and a bar with actions.                                                                                                                       | `/library?select=true`                                                      |
| **dialog**                | A window in the center of the page with one form or one confirm. The page behind it waits.                                                                                                       | `dialog`, `confirmDialog`, `dialog.ts`                                      |
| **mass edit**             | One change to several library games.                                                                                                                                                             | `POST /library/edit`, `LibraryEdit`                                         |
| **title filter**          | The text in the field "Title" of the library, the wishlist or a list. The page shows the games whose title contains every word.                                                                  | `?q=`, `listQuery.TitleFilter`                                              |
| **card detail**           | The line below the title of a game card. On a list page it shows the date or the rating of the active sort, or the release year for a sort without its own detail.                               | `cardDetail`, `sortField.Detail`, `listSort.CardDetail`                     |
| **year in review**        | The statistics of one year of one user, counted in playthroughs.                                                                                                                                 | `/stats/{year}`                                                             |
| **played in a year**      | Code only: a playthrough whose period overlaps the year.                                                                                                                                         | `ListPlaythroughsInYear`                                                    |
| **sign-in lock**          | The period in which Plank refuses every sign-in with one username.                                                                                                                               | `signInThrottle`                                                            |
| **navigation request**    | Code only: a request that loads a page, from a link, a form or a typed address. A `fetch` is not one.                                                                                            | `navigationRequest`                                                         |

Rules that follow from it:

- **Ownership and the library are separate.** Adding a game to the library asks where you own it, with "Not owned" as an option. DLC can be owned per copy without being in the library, and added to the library without being owned.
- **Lists are separate from the library.** A list holds any game. Removing a game from the library or the wishlist keeps it in its lists.
- **Remove vs delete.** _Remove_ takes something out of a set: a game from the library or wishlist, a copy from a game. _Delete_ destroys a record: a playthrough.
- **Status vs outcome.** A library entry has a _status_ (backlog, playing, completed, shelved, retired, abandoned, uninterested). A playthrough has an _outcome_ (playing, completed, shelved, retired, abandoned); `playing` is shown as "in progress".
- **Account and user.** The UI says "account". The code and the database say "user" (`users`, `user_id`, `currentUser`).
- **UI text** uses sentence case and "DLC" for both singular and plural.
