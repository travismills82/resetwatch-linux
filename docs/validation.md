# Development and validation

This report records the Linux port and desktop v1.1.0 baseline. For the
maintenance release, see the [v1.1.1 release notes](https://github.com/travismills82/resetwatch-linux/releases/tag/v1.1.1)
and [CI runs](https://github.com/travismills82/resetwatch-linux/actions/workflows/ci.yml).

## Baseline

The GitHub fork preserves upstream history. The port was started from
`ad15577a6e28fe928ecbd5c15c439d61e2e7c868`, which reports version 1.0.2.
The upstream `v1.0.2` tag points to `ba8bb64d4f05ac08fe1c4de1d2909d6746e0d568`.

All 11 upstream tests passed before edits. On an exported copy of the baseline,
Linux race testing and vet passed. The upstream Linux build stopped because its
only application entry point was Windows-specific. The Windows GUI and test
executables cross-compiled from the exported baseline.

## Development checklist

- [x] Fork the project, preserve history and attribution, and record baseline results.
- [x] Share the Go poller, event classification, history, deduplication and scheduling.
- [x] Add GTK4 dashboard, tray, CLI, systemd user service, private IPC and XDG state.
- [x] Add freedesktop notifications and optional authenticated Linux ntfy delivery.
- [x] Exercise Linux builds, unit/race tests, static analysis and dependency checks.
- [x] Exercise all public sources using a separate opt-in live test.
- [x] Build and inspect Linux AMD64/ARM64 and Windows x64 artifacts.
- [x] Exercise Ubuntu GNOME Wayland and X11/Xwayland and Debian/Ubuntu package lifecycle.
- [x] Confirm Android ntfy notification receipt on the owner's phone.
- [ ] Qualify Windows interactive behavior on a user's Windows system.
- [ ] Qualify physical resume and reboot behavior when authorized.
- [x] Obtain owner approval for the first public Linux release.

## Local automation

Run the default checks on Linux and test the headless build separately.

```sh
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build ./...
go test -count=1 -tags headless ./...
go test -race -count=1 -tags headless ./...
go vet -tags headless ./...
go mod verify
govulncheck ./...
govulncheck -tags headless ./...
```

The Linux AMD64 checks and headless checks passed with Go 1.27.4.
The Windows AMD64 and Linux ARM64 applications cross-compiled. Windows vet and
reachable vulnerability scans for Linux, Linux headless and Windows passed
locally. Automated source and state tests use fixtures, including malformed
payloads, HTTP 304 and 429, timeouts, UTC conversion, corruption recovery,
old-news migration, retained deduplication identities and reminder scheduling.

The opt-in live check reached all five configured feeds. At the time of the
test the tracker supplied a Codex deadline estimate. ResetWatch preserved its
estimate status and omitted a countdown. [Data sources](data-sources.md)

## Linux host results

The physical test host was Ubuntu 26.04.1 LTS on AMD64 with GNOME, Wayland,
Xwayland and the AppIndicator tray host. The dashboard rendered 1,619 public
events in the integrated test. Reopening the application targeted the same
GTK instance. The tray could show, hide and restore the dashboard. Closing or
terminating the dashboard left the standalone monitor active. Desktop test
delivery returned success from GNOME's freedesktop notification daemon.

The redesigned dashboard rendered live public data on GNOME Wayland. Under
Xvfb, the dark and light palettes rendered at the reference window size.
Activating a recent announcement through GTK accessibility controls opened its
matching entry in History. The estimated Codex tracker time remained labeled
as an estimate.

The isolated systemd user unit completed scheduled checks, rejected a second
monitor, stopped cleanly, and preserved settings and public history through
restart. SIGHUP applied changed settings without changing the PID. A separate
test profile lost its network through a loopback test proxy and recovered all
five feeds during scheduled retries. Existing services and host network
settings stayed outside the test.

Measured after loading live history:

| Scenario | Observed |
| --- | --- |
| Monitor with dashboard closed, AMD64 | 29,536–31,888 KiB RSS across samples |
| Monitor 30-second interval between polls | 12.4 ms cgroup CPU time, about 0.04% of one core |
| GTK dashboard, GNOME Wayland, Cairo | 78,892 KiB RSS and 48,651 KiB PSS while open |

Memory fluctuates with synchronization and GUI rendering. The full live
history sometimes took the monitor slightly above the 30 MiB RSS target.
The Cairo renderer was selected by default after a same-host fixture
comparison and can be overridden through `GSK_RENDERER`.

## Packaging and platform scope

Disposable AMD64 Debian 12 and Ubuntu 24.04 environments exercised package
installation without Go, local upgrade, and removal. Configuration and
history hashes survived upgrade and removal. The desktop launcher, icon and
user service were present. GTK startup worked under Xvfb. The AMD64 AppImage
started its CLI in both FUSE and extract-and-run modes.

Linux ARM64 passed cross-compilation and CLI startup checks under QEMU
user-mode emulation. Hosted Windows x64 CI exercised dashboard startup,
settings, single-instance activation, and GUI exit. Native ARM64 desktop
hardware and desktop environments outside those listed above still need
testing. The Windows binary is unsigned.

On December 2, 2026, the packaged AMD64 headless build from commit
`cfc154d12ba9ac3a94ee735a59d99ad1c5ace517` sent an ntfy test notification.
The owner confirmed receipt on their Android phone.

Physical suspend, reboot and iOS receipt were outside this test. No lingering
or host startup settings were changed. The release workflow requires a manual
dispatch and a separate publish selection. The first public Linux release
requires owner testing and approval.
