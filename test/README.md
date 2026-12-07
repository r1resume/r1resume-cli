# Integration Tests

Run the browser-backed LinkedIn scraper test explicitly:

```sh
make test-integration
```

The test uses an in-memory SQLite database and does not modify the normal
database. It requires a Chrome or Chromium executable. The browser uses the
existing `~/.r1r/browser` profile, so LinkedIn sign-in may be required in
the visible browser window.

The test is gated behind the `integration` build tag and is not run by
`go test ./...`.
