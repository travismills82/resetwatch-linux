# ResetWatch

[Website](https://travismills82.github.io/resetwatch-linux/) · [Screenshots](https://travismills82.github.io/resetwatch-linux/#screenshots) · [Downloads](https://travismills82.github.io/resetwatch-linux/#downloads)

ResetWatch follows public Codex and Claude usage-reset announcements, banked resets, usage-limit changes, and company news. It sends desktop and phone alerts and keeps a local announcement history. Linux uses GTK4 with an optional systemd user service. Windows uses a native Win32 dashboard and tray. The [Android preview](#android-preview) runs the same Go monitor on your phone.

The project is an MIT-licensed fork of Simon Hirst's [ResetWatch](https://github.com/simon-hirst/resetwatch), based on upstream commit [ad15577](https://github.com/simon-hirst/resetwatch/commit/ad15577a6e28fe928ecbd5c15c439d61e2e7c868), version 1.0.2.

## Download and install

Use the checksum file for your release. [Linux and Windows v1.1.1][release] · [Desktop SHA-256][checksums] · [Android Preview 3][android-preview] · [Android SHA-256][android-checksums]

| Platform | Packages |
| --- | --- |
| Ubuntu and Debian | [AMD64 .deb][deb-amd64] · [ARM64 .deb][deb-arm64] |
| Portable Linux desktop | [x86_64 AppImage][appimage] · [AMD64 tarball][linux-amd64] · [ARM64 tarball][linux-arm64] |
| Headless Linux | [AMD64 tarball][headless-amd64] · [ARM64 tarball][headless-arm64] |
| Windows x64 | [Portable ZIP][windows] |
| Android 8+ Preview 3 | [Signed APK for ARM64 and x86-64][android-apk] |

On AMD64 Ubuntu or Debian, verify and install the package from the directory containing the download and checksum manifest.

```sh
grep -F '  ResetWatch-v1.1.1-linux-amd64.deb' SHA256SUMS | sha256sum --check
sudo apt install ./ResetWatch-v1.1.1-linux-amd64.deb
```

APT installs GTK 4.8 or newer and CA certificates. For the AppImage and desktop tarballs, install those dependencies first. The headless tarballs need CA certificates and run without a graphical login. On Windows, extract the ZIP and run `ResetWatch.exe`. [Installation, upgrades, and removal](docs/installation.md)

The GTK dashboard was exercised on Ubuntu 26.04.1 with GNOME Wayland and Xwayland. AMD64 package lifecycle checks covered Debian 12 and Ubuntu 24.04. Windows x64 GUI behavior was smoke-tested in GitHub Actions. Linux ARM64 CLI smoke checks used QEMU. [Validation details](docs/validation.md)

## Linux desktop

![ResetWatch’s GTK4 dashboard on Ubuntu GNOME](docs/linux-dashboard.png)

Run `resetwatch` or open **ResetWatch** from your app launcher. The dashboard groups reset timing, banked expirations and source health into four cards, with notification status and refresh controls in the footer. Select a recent announcement to open its details in History. History supports search, provider filters, source links and JSON or CSV export.

The dashboard labels estimates and unverified reports. Countdowns require explicitly announced timestamps. Dates and times display in the desktop’s local timezone.

Open Settings for the system, light or dark theme, polling interval, history retention, notification channels, provider filters, quiet hours and expiry reminders. The GTK window works with Wayland or X11. Tray support requires a StatusNotifierItem host, such as KDE Plasma or GNOME with AppIndicator support. If the tray host is unavailable, the dashboard remains accessible through the application launcher.

Start the systemd user service for monitoring independent of the dashboard. The dashboard connects to the running monitor through a private Unix socket. If the dashboard starts first, it can host the monitor until the standalone service takes over.

## Windows desktop

Extract the [portable ZIP][windows] and start `ResetWatch.exe`. Use the dashboard to filter announcements, read the selected item and open its original source. Closing the dashboard keeps the monitor in the system tray.

<details>
<summary>View the Windows dashboard</summary>

![ResetWatch on Windows with public reset history and a selected announcement](docs/windows-dashboard.png)

</details>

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

## Android preview

[Download the signed APK][android-apk] · [Preview notes and known limitations][android-preview] · [SHA-256][android-checksums]

<img src="docs/android-dashboard.png" width="310" alt="ResetWatch on Android showing a tracker estimate, banked expirations and feed status">

The Android app checks the five public feeds directly. It runs independently of a computer, an ntfy subscription or an AI account. Open the bell to enable local alerts and send a test. Tap **Sources** to check the last successful sync. Use **History** to search, filter or export announcements.

The app checks every five minutes while open and requests background checks every 15 minutes by default. Android can delay background work to save power. The preview targets 64-bit ARM and x86 devices running Android 8 or later. It is distributed separately from the v1.1.1 desktop downloads.

[Build, install and configure Android](docs/android.md) · [Device and emulator results](docs/validation-android.md)

## Phone alerts from a desktop or server

Install ntfy on your phone. In desktop ResetWatch Settings, enable mobile notifications and enter your ntfy server and topic. Subscribe to the same server and topic on the phone, save your ResetWatch settings, and send a test. Using both ntfy and the standalone Android app can produce two alerts for the same event. [ntfy for Android and iOS](https://ntfy.sh/) · [Configuration and ntfy setup](docs/configuration.md)

## Build from source

Install Go 1.27.5 or newer. GTK4 is loaded at runtime on Linux, so the desktop build does not require GTK development headers. Keep the GTK runtime installed for graphical use.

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

[release]: https://github.com/travismills82/resetwatch-linux/releases/tag/v1.1.1
[checksums]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/SHA256SUMS
[deb-amd64]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-linux-amd64.deb
[deb-arm64]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-linux-arm64.deb
[appimage]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-linux-x86_64.AppImage
[linux-amd64]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-linux-amd64.tar.gz
[linux-arm64]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-linux-arm64.tar.gz
[headless-amd64]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-headless-linux-amd64.tar.gz
[headless-arm64]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-headless-linux-arm64.tar.gz
[windows]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.1/ResetWatch-v1.1.1-win-x64.zip
[android-preview]: https://github.com/travismills82/resetwatch-linux/releases/tag/v1.1.0-android.3
[android-apk]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.0-android.3/ResetWatch-v1.1.0-android.3-preview.apk
[android-checksums]: https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.0-android.3/SHA256SUMS
