# Contributing

ResetWatch uses Go, GTK4 on Linux, and Win32 on Windows. Preserve upstream attribution and the MIT licence when redistributing.

1. Branch from `main` and keep changes focused.
2. Format Go code with `gofmt`, then run `go test -count=1 ./...`, `go test -race ./...`, `go vet ./...` and `go build ./...`.
3. Exercise the headless build on Linux and cross-compile Windows. For changes to Windows UI or notifications, use the [Windows smoke test](docs/windows-smoke-test.md).
4. Use synthetic fixtures and local HTTP servers for automated tests. The optional live source test is documented in [data sources](docs/data-sources.md).
5. Open a pull request with test results and any platform validation still needed.

Use `feeds.go` and `feed_poll.go` for public sources, `monitoring.go` and `core.go` for shared poll and state transitions, and `mobile.go` for ntfy. Linux service, socket and storage code use Linux build constraints. GTK and the Win32 interfaces stay in their platform files. Avoid committing live configuration, private topics, access tokens or local history.
