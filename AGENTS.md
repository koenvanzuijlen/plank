# Instructions for AI assistants

These instructions apply to every AI tool that works in this repository. For setup, tasks, pull requests, migrations and vocabulary, read [CONTRIBUTING.md](CONTRIBUTING.md).

If the file `AGENTS.local.md` exists, read it too. It holds personal instructions of the repository owner. Git ignores that file.

## Checks

Run `mise run check` before you finish a change. It checks the generated code, the format, the lint rules and the tests.

Never run a server that keeps running. Never run `git stash` or other commands that change the state of the repository, unless the user asks for it.

## Commits and pull requests

- Each commit is one change that builds and passes the tests on its own. Do not bundle unrelated changes.
- Write each commit message as a [Conventional Commit](https://www.conventionalcommits.org/).
- Types that appear in the changelog: `feat`, `fix`, `perf`, `revert`, `deps`.
- Types that do not appear in the changelog: `build`, `ci`, `docs`, `refactor`, `style`, `test`. Do not use `chore`.
- Use a feature as the scope (`library`, `wishlist`, `lists`, `game`, `search`, `home`, `dlc`, `account`, `admin`, `stats`), not a Go package. Leave the scope out when no feature fits.
- One pull request is one change that is useful on its own, with one or more commits. Split large features into several pull requests.
- Do not use `BEGIN_COMMIT_OVERRIDE`.
- Start each pull request on a new branch from an updated `main`.
- The pull request title is a Conventional Commit. The description has the sections Summary, Changes and Tests. It contains no instructions for the reader, such as "before merge" steps.

## Code style

- Follow the existing code. A file holds one subject, for example `wishlist.go` with `wishlist.templ` and
  `wishlist_test.go`. Add a file only for a new subject, not because a file is long.
- Write a file from top to bottom. The exported errors and the constants and variables of several functions come first.
  The page handler or the exported functions come next, then the other handlers. The helpers follow in the order of
  their first use.
- Put a type directly before the first function that uses it. Put its constants, its constructor and its methods
  directly after it.
- Name pages after their content, not their URL (`handleLibrary`, `libraryView`). Name template data structs `<name>Page`.
- Start every templ component name with its feature (`libraryEntry`, `gameInfo`).
- Wrap errors with `%w` and return them. Log only at the boundaries (`main` and handlers). Use `log/slog`, injected and not global.
- Run a write with more than one query through `Store.inTx`. Use only its `q` inside, never `s.queries`.
- Handlers validate cheap local input first. They answer 400 for an invalid form or query value, 404 for an unknown ID or an invalid path, and 500 for failures of the application. A successful POST redirects with 303. Every error branch returns. Write the error message in the handler and never use `err.Error()` as the response.
- Answer invalid input with `renderError`. Answer an error of the store or the IGDB client with `renderFailure`, and add a new known error to `errorAnswers`. Do not use `http.Error`.
- Use the IGDB ID at the boundary (URLs and forms). Use the internal ID after the game is looked up.
- The exported methods of `Store` take and return types of `internal/database` or table models of `dbgen` (`Game`, `Platform`). Query rows and query parameters of `dbgen` stay inside `internal/database`.
- Write plain forms first. Add JavaScript only where plain forms are not enough.
- Put JavaScript in `static/js/` and CSS in `static/css/`. The Content-Security-Policy blocks inline scripts, event
  handlers such as `onchange`, and `style` attributes.
- Run `mise run gen-templ` after every `.templ` change. Generated files (`*_templ.go`, `dbgen`) are committed.
- Never edit an existing migration. Add a new one with `mise run migrate-new <name>`.

### Doc comments

Every function, type, handler, templ component and test helper has a doc comment, exported or not. A test function has
one only when its name does not say what the test checks.

- Write full sentences in the form `Name <verb>s …`. Write rules as short sentences.
- Write errors last: "Returns ErrA if …, or ErrB if …".
- Handlers: state what the handler renders or does. Then write "It reads <path, form or query values>, and redirects to <page>." State idempotency, for example "… counts as success".
- Predicates: "reports whether".
- Maximum line length: 120 characters.

## Tests

- Use real SQLite databases in `t.TempDir()` and `httptest.NewServer`. Do not use mocks for the database.
- Test what can fail silently. Skip plumbing and markup that changes often.
- Use one table per question. Write expected values as literals.
- Name failure messages `X() = %v, want %v`. Use `Fatal` for setup and `Errorf` for assertions.
- Write `X() failed: %v` for an error during the setup, and `X() error = %v, want %v` for an error that the test checks.
  Start the fields for expected values with `want`.
- Send test requests through `server.ServeHTTP`, not by calling a handler directly.
- Handler tests check the status and the `Location` header.
- Start each top-level test in `internal/server` and `internal/database` with `t.Parallel()`. Do not change
  package-level variables in these tests.
- Write the tests in the order of the functions that they test. Put a test helper directly after the first test that
  uses it.

## Writing style

Write all text in English: answers, comments, documentation and pull request texts.

- Follow ASD-STE100 Simplified Technical English. Use short sentences with one idea each. Use active voice.
- Use few adjectives. Do not use hype.
- Describe the current state and intent. Do not describe how a decision was reached. History belongs in commit messages.
