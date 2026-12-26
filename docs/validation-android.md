# Android preview validation

Tests ran on December 25, 2026 in America/Chicago. The Android implementation is commit `8400c3faa5888fccf1c9f6bf1c85de138f54dda8` on `development/android-port`, based on desktop v1.1.0 at `bd504c5e5812b97b0dc775e9346de8cfedce7ee0`. The desktop release is unchanged.

## Candidate

| Item | Result |
| --- | --- |
| Version | `1.1.0-android.3`, version code `1010003` |
| App ID | `io.github.travismills82.resetwatch.preview` |
| Package | `dist/android/ResetWatch-v1.1.0-android.3-preview.apk`, 17,908,243 bytes |
| Local build SHA-256 | `ad8b09fa0e9455b6d0568c02b8ccaa6331d14932997d8973838d68df2faccbf5` |
| Local certificate SHA-256 | `cd83063af231fa860482fd887ac0cf96cd462d38a20fff0d9d9cdf620ae3a141` |
| Signature and archive | APK v2 and v3 signatures verified. Non-debuggable. ZIP alignment verified with `zipalign -c -P 16 4`. |
| Native libraries | ARM64 and x86-64. Every load segment of both libresetwatch and AndroidX graphics.path aligned to 16 KB. |
| Toolkit | Go 1.27.5, OpenJDK 25, Android Gradle Plugin 9.3.1, Gradle 9.7.0, Android SDK 37.0, build-tools 36.0.0, NDK r27d |
| Platform range | Min SDK 26, target SDK 37. Only the devices and images below were exercised. |

This certificate belongs to the local preview. Other developers’ local builds use different keys. The GitHub preview uses this certificate. There is no Google Play distribution.

A clean checkout of the staged implementation and a second build from the committed files produced identical signed APKs with the same local key. An earlier preview 3 build had different Kotlin source-line metadata because of trailing blank lines removed before commit. Comparing the two builds showed identical native libraries and DEX instructions. The R8 map identifiers, checksums, associated baseline profile and signatures changed. The final checksum above matches the APK installed on the handset and the copy in Downloads.

## Physical OnePlus 15

OnePlus 15 CPH2749, Android 17, API 37, ARM64, 4 KB pages. Checks used an individually selected ADB transport and the primary Android user. No other connected device received an install or input.

- Confirmed no pre-existing preview, installed preview 1, and checked the SHA-256 of Android’s installed base APK. Repeated the hash comparison before and after each in-place upgrade. Every installed build matched its local APK.
- Preview 1 opened in 219 ms on one cold launch measured by Android’s activity manager. The first live sync reached Codex, Claude, Codex schedule, OpenAI news and Anthropic news. It loaded 834 announcements with the default retention. The active tracker estimate was labeled and had no verified countdown.
- Used the Android permission prompt, enabled notifications and tapped **Send test**. Android’s notification manager listed the app’s test notification. Checked Pause and Resume. Device registration is evidence of posting. It does not establish human receipt or audible output.
- Exercised the dashboard, sources, settings, upcoming schedule and announcement details. History showed 834 items. The Claude provider filter returned 25, the banked reset filter returned 4 and a text search for Claude returned 36. Clearing filters restored the list. Counts describe that snapshot.
- Closed the dashboard. Android recorded an unforced periodic job at 18:04:00, after the initial run at 17:48:39. Reopened the dashboard and confirmed the per-source success time was 18:04 for all five sources.
- Updated in place to preview 2. Android reported a 180 ms cold activity launch. All 834 items, the 18:04 sync times, notification grant and persisted periodic job were retained. Preview 3 kept the same package, signer, grant and scheduled job.
- Left preview 3 unopened after the update. Verified the old process had exited. At 18:19:14 Android recorded a second unforced job and launched a new process. After a 61-second idle sample, opened the dashboard in that process in 133 ms. **Sources** and **Settings** both showed the 18:19 background sync. All five feeds were online and all 834 records were present. Checked the Upcoming estimate again.
- Tapped **Send test** in the initial preview 3 build and confirmed one active test notification belonging to the preview. Returned to the launcher. Package exit history showed the expected updates with no crashes or application-not-responding exits. The process log had no fatal exceptions, native aborts, panics or JNI load errors.
- Installed the final reproducible APK and again left the dashboard closed. Android started a fresh process and ran the third unforced job at 18:34:00. After an idle measurement, the dashboard opened in 148 ms. Both the Sources and Settings screens reported a background sync at 18:34. Checked all five feeds online, 834 history items, active notifications and the 15-minute setting. Returned to the launcher. The final exit records contained only package updates. The signed app was left installed with monitoring enabled.
- At 18:48:52 a fourth unforced job completed with the dashboard closed. The same process handled both jobs on the final APK. No update, manual refresh or forced job occurred between them. A warm launch took 99 ms. **Sources** showed the last background sync at 18:48 and all five feeds online with individual success times of 18:48. Confirmed the installed APK matched the Downloads copy byte for byte. Left the dashboard closed with notification permission granted and one persisted 15-minute job. No crash or application-not-responding exit was recorded during the hour of monitoring.
- No reboot, clock adjustment, network interruption, browser launch or clipboard write was performed on the handset.

### Resource samples

| Preview 3 state | Proportional memory (PSS) | Resident memory (RSS) |
| --- | ---: | ---: |
| Final APK after background job, before first dashboard launch | 36,647 KiB | 142,776 KiB |
| Final APK with dashboard open | 84,328 KiB | 226,682 KiB |
| Final APK about ten minutes after closing the dashboard | 54,748 KiB | 192,288 KiB |
| Final APK after the second scheduled run on this build | 59,962 KiB | 199,252 KiB |
| Earlier preview 3 after background job | 35,931 KiB | 142,296 KiB |
| Earlier preview 3 with settings open after test notification | 82,663 KiB | 226,561 KiB |

These are point samples from `dumpsys meminfo`. RSS includes shared mappings. For the final APK, user and system time in `/proc/PID/stat` remained at 37 and 19 ticks from 18:34:12 to 18:35:15. At 100 ticks per second, no additional CPU time was recorded in that 63-second idle sample. After closing the dashboard, the same process used 0.07 CPU seconds from 18:44:25 to 18:45:32, about 0.10% of one core. The earlier build used 0.01 CPU seconds in 61 seconds. These intervals exclude synchronization work and are insufficient for a battery-life estimate.

During a short sample covering launch and navigation, Android reported 5 janky frames out of 60 and a 95th-percentile frame time of 32 ms. This sample includes startup and does not measure sustained scrolling performance.

## Automated verification

- `go mod verify`, `go test -count=1 ./...`, `go test -count=1 -tags=headless ./...`, `go test -race -count=1 ./...`, `go vet ./...` and `go build ./...` passed. Android ARM64 vet passed. Linux ARM64, Linux headless and Windows x64 cross-builds passed. The Windows UI was not rerun in this Android session.
- Seven handset tests exercise quiet initial import, single-monitor exclusion, UTC/local time, reminders, persistence and recovery, rate limits, cancellation, background timestamps, history expansion across a network failure and repeated 1,600-item RSS imports. A new test reproduced an archive alert on history expansion and passed after the fix.
- Go vulnerability checks on Linux and Android ARM64 reported no reachable vulnerabilities. The production Android Go dependency set contained only the app and the Go standard library. That scan does not cover the Android runtime or Maven artifacts.
- Five Kotlin unit tests passed. Android lint reported zero errors and ten dependency version warnings. The optimized preview, debug app and instrumentation APKs built successfully.
- Both packaged Go libraries matched their debug counterparts byte for byte. The packaged MIT license matched the repository copy.

## Emulator coverage

Android 8.0 x86-64, API 26 with 4 KB pages, passed all 21 Go runs and five instrumentation tests. The signed preview started offline and scheduled a persisted 15-minute job. Tested pause, resume and test notification delivery. Read the notification title and body in the system shade and tapped it to return to the app. At 150% font scaling the dashboard switched to a single column, with all four navigation destinations still visible. After reconnecting, manual refresh reached all five feeds and loaded 834 items.

Android 15 x86-64 with 4 KB pages passed the 21 repeated Go checks and five instrumentation tests. In the signed APK, denied notifications and turned off background checks. Android no longer listed the job. The preferences survived a cold process restart. With no active background job or notification permission, manual refresh after network recovery showed five of five feeds and 834 announcements. With the emulator disconnected, **Open source** launched the system URL handler and Back returned to the details dialog. The destination web page was not loaded.

Android 16 x86-64 with 4 KB pages exercised an offline first launch, recovery to five healthy live feeds, light and dark modes, process restart, cached history, and loss of connectivity after import. The virtual device’s network was restored. This was a separate test environment.

On Android 16 x86-64 with 16 KB pages, all seven Go tests ran three times (21 passes). All five Android instrumentation tests passed, including five 1,200-record snapshots through JNI, non-BMP text, file permissions, newer state preservation, request size limits, license assets and notification delivery with a source action. The signed preview started offline and showed zero of five sources instead of inventing schedules. A 30-minute selection replaced the periodic job with one matching interval. Light mode and the 22:00–07:00 quiet controls rendered correctly.

After stopping just the background app process in this disposable emulator, the 30-minute job remained scheduled. The final preview retained the interval and quiet times on upgrade. After restoring the virtual network, refresh reached five of five feeds. The [dashboard screenshot](android-dashboard.png) comes from this run. From History, the Claude provider filter selected 25 records. Exported both JSON and CSV through the Android document picker and read the files back. Each contained 25 distinct IDs, the expected provider and UTC announcement times.

The Android 17 16 KB emulator repeatedly aborted its own `surfaceflinger` process with a `GoldfishMapper` readback assertion before APK installation. Two graphics configurations reproduced the failure. Native Go tests ran there, but this image did not complete instrumentation or graphical validation. The physical Android 17 result used the phone's 4 KB kernel.

### Android 15 experimental 16 KB image

**Failed live import.** The API 35 x86-64 Google APIs 16 KB image, revision 5, showed crashes in unrelated system processes and a native app abort while checking live feeds. An early debug run also experienced timeouts during rendering and job startup. A fresh virtual device on emulator 37.3.10 with one virtual CPU passed 21 mock Go checks and all five instrumentation tests, then reproduced a Go runtime abort in the signed app during a live import. The failures included `releasep: invalid p state` and `found pointer to free object`.

This image used the October 2024 6.6.50 kernel. Android later documented [an incompatibility between x86-64 page-size emulation and userfaultfd](https://android.googlesource.com/kernel/common/+/38447e018c92f6ae182067a02a6954fa92b33a73). A controlled trial of [Android's alternate collector](https://android.googlesource.com/platform/art/+/8222aa2d2df6273da689f0edd3913e8370c0c1c2) on that disposable emulator confirmed the collector changed from CMC to CC. The virtual system server and UI then crashed before tests could complete. The exact cause of the app abort is unresolved. Use the Android 16 image for 16 KB testing. No collector or system setting was changed on the handset.

## Release limits

The APK is a development preview. A local signature does not establish a production signing policy. Reboot persistence, long-term Doze and battery behavior, real-time arrival of a new public reset, and human receipt on the handset remain unverified. This report covers the tests performed before publishing the APK as a GitHub prerelease. Review [the setup guide](android.md) before distributing a new build.
