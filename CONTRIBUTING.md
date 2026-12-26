# Contributing

ResetWatch shares its Go monitor across GTK4 on Linux, Win32 on Windows, and a Kotlin and Jetpack Compose app on Android. Preserve upstream attribution and the MIT licence when redistributing.

1. Branch from `main` and keep changes focused.
2. Format Go code with `gofmt`, then run `go test -count=1 ./...`, `go test -race ./...`, `go vet ./...` and `go build ./...`.
3. Exercise the headless build on Linux and cross-compile Windows. For changes to Windows UI or notifications, use the [Windows smoke test](docs/windows-smoke-test.md).
4. Use synthetic fixtures and local HTTP servers for automated tests. The optional live source test is documented in [data sources](docs/data-sources.md).
5. Open a pull request with test results and any platform validation still needed.

Use `feeds.go` and `feed_poll.go` for public sources, `monitoring.go` and `core.go` for shared poll and state transitions, and `mobile.go` for ntfy. Linux service, socket and storage code use Linux build constraints. GTK and the Win32 interfaces stay in their platform files. Avoid committing live configuration, private topics, access tokens or local history.

For Android, follow the [build and test guide](docs/android.md). Use a disposable emulator for fixture tests. Do not commit signing material, user settings or history.

## Website

GitHub Pages serves `main` from `/docs` at [the project site](https://travismills82.github.io/resetwatch-linux/). The home page is `docs/index.html`. Shared navigation and guide layouts live under `docs/_layouts`. Keep the plain Markdown guides and dashboard PNGs at their existing paths because they also ship in desktop packages.

- Update `docs/_data/releases.yml` after publishing each release. Check the asset names against GitHub, including each release’s own checksum file. Keep the README and installation examples in sync.
- Edit `docs/_data/guides.yml` to change the guide list. Each platform in `docs/screenshots/` has a full-size page and a corresponding entry in the gallery. Use real application screenshots from isolated profiles and check them for private data.
- Preview with GitHub Pages' Jekyll builder under `/resetwatch-linux/`. Check narrow and wide layouts, light and dark themes, keyboard navigation, the image viewer, and the links to Linux, Windows and Android downloads.
