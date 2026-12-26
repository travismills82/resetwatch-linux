# Changelog

## Unreleased

- Build desktop releases with Go 1.27.5 and include the platform screenshots referenced by the packaged guides.

## v1.1.0-android.3

- Add a standalone Android preview with a Kotlin dashboard, native Android alerts and a shared Go monitor for ARM64 and x86-64 devices.
- Save feed validators, retry deadlines and the last successful background check across Android process restarts.
- Add phone search, provider and event filters, local-time schedules, quiet hours, expiry reminders, automatic theme selection, and JSON and CSV export.
- Import older announcements quietly when expanding the Android history window, including after a network failure.

## v1.1.0

- Add the native GTK4 Linux dashboard, StatusNotifierItem tray and freedesktop notifications.
- Organize the dashboard around compact reset and source cards, recent announcements, and a notification status footer. Open announcements directly in the searchable History view. Follow the system theme or select Light or Dark.
- Share public feed polling, reset classification, history and reminder logic with the Win32 application.
- Add a Linux headless monitor, systemd user service, private local IPC and command-line history and diagnostics.
- Add conditional feed requests, bounded retries, structured schedule parsing, estimated-time labels and model announcements.
- Add authenticated Linux ntfy delivery, durable retry state, notification controls and quiet hours.
- Add AMD64 and ARM64 Linux packaging, preserve the Windows x64 ZIP and make GitHub release publication manual.

## v1.0.2

- Fix repeated company-news notifications when RSS headlines are edited or duplicate items appear.
- Normalise article URLs to ignore tracking parameters and equivalent link variations; migrate existing news history without replaying cached articles.
- Continue notifying on genuine changes to reset and schedule records; ignore duplicate records within a single poll.
- Add regression tests for repeated news, URL variants, migration and persisted history.

## v1.0.1

- Prepare the application for public distribution with MIT licensing, documentation, automated tests and GitHub Releases packaging.
- Increase the default polling interval to five minutes for new installations to reduce load on independent trackers. Existing valid settings are retained.

## v1.0.0

- Initial Windows x64 dashboard, system tray, reset history, banked expiry reminders, company news, duplicate suppression, startup and optional ntfy delivery.
