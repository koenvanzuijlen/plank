# Instructions for developers and AI assistants

These instructions apply to every developer and every AI tool that works in this repository. For setup, tasks, pull requests, migrations and vocabulary, read [CONTRIBUTING.md](CONTRIBUTING.md).

If the file `AGENTS.local.md` exists, read it too. It holds personal instructions of the repository owner. Git ignores that file.

## Checks

Run `mise run check` before you finish a change. It checks the generated code, the format, the lint rules and the tests.

AI tools never run a server that keeps running. They never run `git stash` or other commands that change the state of the repository, unless the user asks for it.

## Commits and pull requests

Follow the section "Commits and pull requests" of [CONTRIBUTING.md](CONTRIBUTING.md) before you write a commit message or a pull request.

## Design rules

These rules follow the book _A Philosophy of Software Design_ by John Ousterhout. Their goal is code that is clear to read and safe to change. Complexity is everything in the structure of the code that makes this hard. Complexity grows in small steps, so the rules apply to every change.

- **Improve the design with each change.** Working code is not enough. Leave the code that you touch clearer than you found it. Put an improvement of other code in its own pull request.
- **Write deep modules.** A function, a type or a package has a small interface and does much work behind it. `Store.AddToLibrary` saves the game, its catalog data and the copy in one transaction, and the caller sees one method. Do not add a function that only passes its arguments on.
- **Keep each decision in one place.** A limit, a format, an order or a rule has one owner. When one change needs the same edit in two files, first move the decision to one of them.
- **Split by knowledge, not by the order of the steps.** Code that shares a format or a rule stays together, also when it runs at different moments.
- **Give each layer its own terms.** `internal/igdb` hides the requests and the JSON of IGDB. `internal/database` hides SQL and transactions. `internal/server` knows HTTP and HTML.
- **Pull the work down.** A module solves a problem itself and does not give it to each caller. Do not add a parameter or a setting for a choice that the module can make.
- **Make the common call short.** Only the callers with a rare need write more.
- **Keep general code free from features.** `listSort` knows no page, and `queryAll` knows no kind of record. Make an interface general, but build only what Plank uses now.
- **Remove error cases by definition.** Choose a meaning in which the case is not an error: to remove a game that is already gone is a success. Handle the remaining errors in one place, such as `errorAnswers`.
- **Compare two designs** before you add an interface, a table or a package. Then choose one.
- **Write the doc comment before the code.** A comment that is hard to write shows a problem in the design. A comment gives what the code does not show: a reason, a limit, a unit or an effect. A comment on a struct field is necessary only when the name and the type are not enough.
- **Choose a precise name, and use it everywhere.** Use the terms of the vocabulary in [CONTRIBUTING.md](CONTRIBUTING.md). A name that is hard to find shows a problem in the design.
- **Do the same thing in the same way.** Follow the pattern of the existing code, or replace the pattern everywhere.
- **Write for the reader.** When a reviewer does not understand a part, the code is not clear enough.

### Red flags

Check each change for these signs. A red flag is a reason to look again. It is not always an error.

- The interface is about as complex as the code behind it.
- Two files know the same decision, or the same code occurs twice.
- The files or functions follow the order of the steps, and share the same knowledge.
- A common call must name an option that only a rare call needs.
- A function only passes its arguments to another function. A parameter goes through functions that do not use it.
- General code contains a special case for one feature.
- A reader must read one function to understand another.
- A comment repeats the code, or a doc comment describes the implementation.
- A doc comment must be long to be complete.
- A name is vague, or a good name is hard to find.
- The behavior of the code surprises the reader.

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
- Read a form field with `r.PostFormValue`, not with `r.FormValue`. A value in the URL then has no effect.
- Do not trust form values. A form sends only IDs and the choices of the user. The handler gets the game data itself.
- Take today's date in a handler from `server.userNow(r)`, not from `time.Now()`. The date is then correct in the time zone of the user, and a test can set the clock.
- Use the IGDB ID at the boundary (URLs and forms). Use the internal ID after the game is looked up.
- The exported methods of `Store` take and return types of `internal/database` or table models of `dbgen` (`Game`, `Platform`). Query rows and query parameters of `dbgen` stay inside `internal/database`.
- Plank needs JavaScript in the browser. Start with a plain form, because it needs no script. Add a script where the
  form makes the user wait or lose the place on the page. The server renders the HTML and decides the rules, also for a
  script.
- Put TypeScript in `internal/server/browser/` and CSS in `static/css/`. `static/js/app.js` is build output. The
  Content-Security-Policy blocks inline scripts, event handlers such as `onchange`, and `style` attributes.
- Run `mise run gen` after a change to a template or a query. Generated Go files (`*_templ.go`, `dbgen`) are committed.
  The script `static/js/app.js` is not.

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
- Test what can fail silently. Do not test the standard library, a returned error without a rule, a label, or markup.
- Test each rule once, at the level that owns it: data rules in the store, calculations in a unit test, and form fields, status, redirect and user in the handler.
- Give each table row its own branch or limit.
- Start a test that changes or clears a value with a different value, so the test fails when nothing happens.
- Use one table per question. Write expected values as literals.
- Name failure messages `X() = %v, want %v`. Use `Fatal` for setup and `Errorf` for assertions.
- Write `X() failed: %v` for an error during the setup, and `X() error = %v, want %v` for an error that the test checks.
  Start the fields for expected values with `want`.
- Send test requests through `server.ServeHTTP`, not by calling a handler directly.
- Handler tests check the status and the `Location` header.
- Start each top-level test in `internal/server` and `internal/database` with `t.Parallel()`. Do not change
  package-level variables in these tests.
- Do not call `t.Parallel()` in a subtest, because subtests can share a store.
- Test timers and loops with `testing/synctest`, so a test does not wait for real time.
- The fixtures in `internal/igdb/testdata` are real responses of IGDB. After a change to a request, replace its fixtures with new responses.
- Write the tests in the order of the functions that they test. Put a test helper directly after the first test that
  uses it.

## Writing style

Write all text in English: answers, comments, documentation and pull request texts.

- Follow ASD-STE100 Simplified Technical English. Use short sentences with one idea each. Use active voice.
- Use few adjectives. Do not use hype.
- Describe the current state and intent. Do not describe how a decision was reached. History belongs in commit messages.
