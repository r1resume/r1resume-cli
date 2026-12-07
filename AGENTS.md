# Guidelines

## Repository structure

- SQL sources: `migrations/` and `internal/db/queries/`; generated Go: `internal/db/`.
- `internal/linkedin/scrape.js` is embedded in Go and runs inside the browser.
- Runtime state lives under `~/.r1r/`: `config.yaml`, `database.db`, and `browser/`.

## Commands

- `make generate`: regenerate SQL bindings; requires `sqlc`.
- `make format`: format Go source with `gofmt`.
- `make lint`: run `go vet ./...` and `golangci-lint`.
- `make test`: run the Go test suite; excludes browser integration.
- `make test-integration`: run browser integration tests; requires Chrome/Chromium and possibly interactive LinkedIn sign-in; uses an in-memory DB but the real `~/.r1r/browser` profile.

## Code Quality & Architecture

- **Simplicity & Scope (KISS, DRY, YAGNI):** Follow existing implementations before designing new ones. Build only for concrete, current requirements. Avoid speculative abstractions, over-engineering, or redundant logic.
- **Function & Interface Design:** Keep functions tiny, with 0–2 parameters and a single responsibility. Define minimal, role-based interfaces where consumed, following existing patterns.
- **Resilience & Errors (Fail Fast):** Validate inputs at boundaries and handle errors explicitly. Keep default/zero states safe and functional, reusing existing validation and cleanup where available.
- **Testing & Clarity:** Test external behavior and observable outcomes, not internal implementation details. Make intent clear through precise naming rather than relying on explanatory inline comments.

## Notes

- Do not edit generated Go files; edit SQL sources and regenerate.
- In-memory SQLite tests need `SetMaxOpenConns(1)` so migrations and queries share the database.
