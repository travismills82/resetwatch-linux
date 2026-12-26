# Manual Windows smoke test

[View the Windows dashboard](windows-dashboard.png) captured from the verified
v1.1.0 ZIP on a GitHub-hosted Windows runner with an empty profile. The image
shows a snapshot of public feeds.

Run on Windows 11 x64 before publishing a release. CI exercises the native
dashboard launch, settings toggle, second launch and Quit command in an
isolated profile. Use this checklist for a full interactive review. Run
the CI smoke directly on Windows with PowerShell 7 and an active desktop.

```powershell
./scripts/windows-smoke-test.ps1 -Executable .\ResetWatch.exe
```

- [ ] Launch the EXE from a normal user account; verify the window and controls display correctly.
- [ ] Confirm initial sync populates both reset histories and source status without sending historical alerts (expiry reminders may still be sent).
- [ ] Upgrade an existing installation, refresh several times and restart; verify previously seen news is not replayed, including headline edits.
- [ ] Select events, use filters, and open an original announcement in the browser.
- [ ] Verify the current Codex schedule and news source data against their websites.
- [ ] Change settings, save, restart and verify the saved values persist.
- [ ] Use Send test alert for desktop notifications; allow notifications and disable Do Not Disturb if necessary.
- [ ] Subscribe to a private random ntfy topic, enable phone delivery, and verify the test alert and link on the phone.
- [ ] Close the window, restore it from the tray, test Refresh now, then quit completely.
- [ ] Enable startup, sign out and back in, verify tray startup, then disable startup and verify removal.
- [ ] Disconnect the network, confirm source errors are displayed and cached history remains; reconnect and refresh.
- [ ] Check display scaling (100%, 125%, 150%) and minimum window size.
- [ ] Verify the released ZIP checksum and extract/launch the release binary independently.

Do not include your ntfy topic or local configuration in screenshots or logs.
