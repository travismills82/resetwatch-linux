# ResetWatch

ResetWatch follows public Codex and Claude usage-reset announcements, banked resets, usage-limit changes, and company news. It sends desktop and phone alerts and keeps a local announcement history. The Linux application uses GTK4 and can share a single monitor with a systemd user service. The Windows application uses the native Win32 dashboard and tray.

The project is an MIT-licensed fork of Simon Hirst's [ResetWatch](https://github.com/simon-hirst/resetwatch), based on upstream commit [ad15577](https://github.com/simon-hirst/resetwatch/commit/ad15577a6e28fe928ecbd5c15c439d61e2e7c868), version 1.0.2.

## Install

- **Ubuntu and Debian** use the AMD64 or ARM64 `.deb`.
- **Other Linux distributions** can use the desktop tarball or the x86_64 AppImage. Install GTK 4.8 or later and CA certificates.
- **Headless Linux** uses the headless AMD64 or ARM64 tarball. It needs CA certificates and can run without GTK or a graphical login.
- **Windows x64** users can extract the portable ZIP and launch `ResetWatch.exe`.

The [installation guide](docs/installation.md) covers package verification, upgrade, removal, the systemd user service and optional startup on login. See the [validation report](docs/validation.md) for tested builds and systems.

## Linux desktop

![ResetWatch’s GTK4 dashboard on Ubuntu GNOME](docs/linux-dashboard.png)

Run `resetwatch` or open **ResetWatch** from your app launcher. Search and filter public announcements by provider and event, view the original source, copy announcement text, export history, or ask the monitor to refresh. Estimated dates and unverified tracker reports are identified. Countdown timers require an explicitly announced timestamp. Displayed times use the desktop's local timezone.

Open Settings for the system, light or dark theme, polling interval, history retention, notification channels, provider filters, quiet hours and expiry reminders. The GTK window works with Wayland or X11. Tray support requires a StatusNotifierItem host, such as KDE Plasma or GNOME with AppIndicator support. If the tray host is unavailable, the dashboard remains accessible through the application launcher.

Start the systemd user service for monitoring independent of the dashboard. The dashboard connects to the running monitor through a private Unix socket. If the dashboard starts first, it can host the monitor until the standalone service takes over.

## Linux command line

| Command | Purpose |
| --- | --- |
| `resetwatch --help` | List supported commands. |
| `resetwatch --version` | Show the build version. |
| `resetwatch --daemon` | Run the service in the foreground. |
| `resetwatch --status [--json]` | Show sync times, source health and notification status. |
| `resetwatch --refresh` | Request a rate-limited source refresh. |
| `resetwatch --history [--json\|--csv]` | Read or export cached history. |
| `resetwatch --upcoming [--json]` | List public schedules and banked expiries. |
| `resetwatch --test-notification [--channel desktop\|mobile]` | Send a test alert. |
| `resetwatch --pause` / `resetwatch --resume` | Pause or resume automatic alerts. |
| `resetwatch --reload` | Reload configuration from disk. |
| `resetwatch --doctor [--json]` | Report directories, service, desktop and source availability. |

```sh
systemctl --user enable --now resetwatch
systemctl --user status resetwatch
journalctl --user -u resetwatch
```

For one-time operation, use `systemctl --user start resetwatch` and `systemctl --user stop resetwatch`. Use `systemctl --user restart resetwatch` to restart, or `systemctl --user reload resetwatch` after manual configuration edits. See [headless installation](docs/installation.md#headless-operation) for the unit and optional lingering.

## Phone alerts

Install ntfy on [Android or iOS](https://ntfy.sh/). In ResetWatch Settings, enable mobile notifications, enter your ntfy server and topic, then subscribe to the same server and topic on the phone. Save your settings and send a test. For a headless installation, private topics, and authenticated self-hosting, follow the [configuration and ntfy guide](docs/configuration.md).

## Build from source

Install Go 1.27.1 or newer. GTK4 is loaded at runtime on Linux, so the desktop build does not require GTK development headers. Keep the GTK runtime installed for graphical use.

```sh
go build -o resetwatch .
go build -tags headless -o resetwatch-headless .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags '-H windowsgui' -o ResetWatch.exe .
```

Use [the release guide](docs/releasing.md) to build packages or dispatch an artifact-only release run. Linux package publishing is manual.

## Development and privacy

- [Data sources and personal usage investigation](docs/data-sources.md)
- [Configuration, credentials, notification delivery and troubleshooting](docs/configuration.md)
- [Contributing](CONTRIBUTING.md)
- [Changelog](CHANGELOG.md)
- [Security and privacy](SECURITY.md)

ResetWatch monitors public announcements and requires no OpenAI or Anthropic credentials. It cannot grant, redeem or change usage limits. Public announcements can depend on subscription tier, region or account. Personal usage figures are unavailable in this release.

ResetWatch is an independent community project. OpenAI, Anthropic, ntfy and the reset tracker operators do not sponsor or endorse it. All third-party trademarks belong to their respective owners.

## Acknowledgements

ResetWatch would not be possible without the projects and services that make its data available.

- [Codex Resets](https://codex-resets.com/)
- [Claude Resets](https://claude-resets.com/)
- [ntfy](https://ntfy.sh/)
- [Alan Turing Institute — AI RSS Feeds](https://github.com/alan-turing-institute/ai-rss-feeds)
- [Go](https://go.dev/)
- [GTK](https://www.gtk.org/)

ResetWatch is released under the [MIT Licence](LICENSE).
