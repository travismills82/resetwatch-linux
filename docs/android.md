# ResetWatch for Android

ResetWatch checks [five public feeds](data-sources.md) on your phone using the same Go parser, change detection and reminder rules as the desktop application. The Kotlin interface uses Jetpack Compose. The app has no sign-in, embedded browser, telemetry or dependency on a running desktop.

The APK targets ARM64 and x86-64 with a minimum of Android 8 (API 26). Physical testing used a OnePlus 15 running Android 17. For 16 KB page-size tests, use the Android 16 image. Android 15 and 17 experimental x86-64 images had [documented test failures](validation-android.md#emulator-coverage). The APK has its own preview release and checksum, separate from the desktop packages.

## Install and update

1. Download [the signed Preview 3 APK](https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.0-android.3/ResetWatch-v1.1.0-android.3-preview.apk) and its [SHA-256 manifest](https://github.com/travismills82/resetwatch-linux/releases/download/v1.1.0-android.3/SHA256SUMS). Compare the digest with the [release notes](https://github.com/travismills82/resetwatch-linux/releases/tag/v1.1.0-android.3) before installation.
2. Open the APK on your phone and review Android’s installation prompt. If Android requests permission to install apps from this source, you can revoke it again after installation.
3. Launch **ResetWatch**. The initial download fills History quietly. Open **Sources** for the status of each feed.
4. Tap the bell, choose **Enable notifications**, and allow Android notifications. Tap **Send test**. This posts locally without sending a message to ntfy. The Android settings link controls channel sound, vibration and visibility.

For an ADB install from a local build, set `DEVICE_SERIAL` to the serial of the intended device shown by `adb devices -l`. The `-r` flag keeps application data on a compatible upgrade.

```sh
cd dist/android
sha256sum --check SHA256SUMS
adb -s "${DEVICE_SERIAL:?Select a device from adb devices -l}" install -r --user 0 ResetWatch-v1.1.0-android.3-preview.apk
```

The preview identifies itself as `io.github.travismills82.resetwatch.preview`. Debug and production packages use distinct application IDs. To update the preview, keep the same signing identity and use a nondecreasing Android version code. If Android reports incompatible signatures, recover the original key or obtain a matching build. Uninstalling removes settings and private history. Export wanted history before uninstalling. Exports are for reading and analysis, with no import function.

## Use the app

- **Home** shows Codex and Claude reset information, active public banked expirations and the last known feed health. Tap a card to see details. The refresh button requests a check and respects active rate limits.
- **Upcoming** shows the active tracker schedule and future public expirations. Estimates are labeled. Only verified deadlines have countdowns. No personal balance or eligibility is inferred from public data.
- **History** searches local announcements. Combine text, provider and event filters, then use the menu next to the filters for JSON or CSV export. Android’s document picker lets you choose the destination. Timestamps in exports are UTC. The dashboard uses the phone’s time zone.
- **Details** offers text selection, copy and a validated HTTPS source link when available. Opening the link hands it to an external app.
- **Settings** adjusts background checks, news feeds, alert providers and event types, quiet hours, expiry windows, appearance and history retention. Muting a provider preserves its announcements. Turning off news stops the news requests. Existing news remains subject to your retention setting.

By default the app keeps 365 days of history, protects the active schedule and unexpired banked resets, and requests expiry alerts at 24 hours and one hour. Retention changes apply at the next check. Increasing the window fetches available older records without replaying those records as new announcements. Feed coverage can be shorter than your retention window.

## How background checks work

The dashboard checks on opening if due and then every five minutes while visible. Manual checks have a 15-second minimum gap and still respect server retry deadlines. The app persists the last attempt, successful sync, per-source health, HTTP validators, rate limits and duplicate prevention data.

Android’s [periodic job scheduler](https://developer.android.com/reference/android/app/job/JobInfo.Builder#setPeriodic(long)) schedules a single network-dependent job. Choose 15, 30, 60, 120 or 360 minutes. Android can defer jobs during sleep, low battery or manufacturer power restrictions. Reminders are evaluated during a check and can arrive late or be missed if the entire reminder window passes offline.

Closing the window leaves scheduled checks enabled. **Sources** and **Settings** show the last successful background sync once a scheduled check has reached at least one source. A check coalesced with a recent foreground refresh does not advance that timestamp. The app requests persisted scheduling across reboots. Reopen it after a force stop or if Android removes the job.

To stop background network traffic, turn off **Background checks**. **Pause** silences automatic notifications while checking continues. Quiet hours use your device clock, including windows across midnight. New announcements received silently remain in History. Resuming alerts does not replay them.

For server-based delivery, the [Linux service and ntfy](configuration.md) can run independently. The two monitors have separate histories. Enable alerts from one path per phone to avoid receiving both.

## Privacy and troubleshooting

- The app needs network access, network state, persisted jobs and [permission to post notifications](https://developer.android.com/develop/ui/compose/notifications/notification-permission). It requests no contacts, location, shared storage or AI account credentials.
- Requests go directly to the public sources. Their operators can see the network address and normal HTTP request information. No desktop profile, ntfy topic or token is imported. History and preferences reside in the app sandbox with backup disabled. Only explicit export, link opening or copy actions move content outside the app.
- If checks fail, open **Sources** to see individual errors, retry times and last successes. Cached history survives connection loss. After reconnecting, allow the retry deadline to pass and refresh. A stale source does not establish a reset time.
- If notifications are missing, check the bell, Android notification permission, the announcements channel, Do Not Disturb, quiet hours, provider settings and the last background sync. The bell’s **Android settings and sounds** link also works after Android stops displaying permission prompts.
- For installation issues, confirm the device has a supported 64-bit ABI. A matching application ID alone does not establish that an update came from the same signer.

## Build on Linux x86-64

Use Go 1.27.5 or newer, an Android-compatible JDK (tested with OpenJDK 25), Android SDK command-line tools, Android SDK Platform 37, build-tools 36.0.0, platform-tools, NDK r27d, OpenSSL, unzip and util-linux. The Gradle wrapper pins the Gradle distribution checksum. Native libraries are built by `scripts/android-native.sh` and checked for [16 KB page alignment](https://developer.android.com/guide/practices/page-sizes). The SDK installation uses the normal Android licenses.

```sh
export ANDROID_HOME="$HOME/Android/Sdk"
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$PATH"
sdkmanager 'platform-tools' 'platforms;android-37.0' 'build-tools;36.0.0' 'ndk;27.3.13750724'
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/27.3.13750724"
go version
go test -count=1 ./...
(cd android && ./gradlew :app:testDebugUnitTest :app:lintDebug)
scripts/package-android.sh
```

If r27d is installed directly in `$ANDROID_HOME/ndk`, point `ANDROID_NDK_HOME` there or leave it unset to use the script’s fallback. The build script accepts `ANDROID_BUILD_TOOLS` for an explicit build-tools directory. For a locally staged Go installation at `dist/_sdk/go`, run `export PATH="$PWD/dist/_sdk/go/bin:$PATH"` from the repository root before building.

Signing uses a local preview key generated on first use. Keep the files under `$XDG_DATA_HOME/resetwatch-android/signing` private. The default base is `~/.local/share`. Back up the key and password together in secure storage outside Git. Losing either prevents updates with the same identity. The signing script refuses missing counterparts or insecure permissions. No production key is embedded.

`scripts/package-android.sh` produces an optimized, non-debuggable signed APK and `SHA256SUMS` in `dist/android`. Run `scripts/verify-android.sh path/to/preview.apk` to recheck the signature, package identity, bundled licenses and alignment of the APK and every native library. Compare the signer’s SHA-256 fingerprint to a known good copy. Rebuilds using a different key have different checksums. The unsigned release variant has a separate package ID. Neither variant is published automatically.

## Run Android tests

Use a disposable emulator that has finished booting. The test command requires a specific emulator serial and refuses a physical phone. It installs the debug and instrumentation APKs on that emulator, grants the debug app notification permission on API 33 and later, runs the Go tests with mock feeds, exercises JNI and checks notification delivery. The synthetic notification is removed after the check. The preview and its history are separate.

```sh
scripts/test-android.sh emulator-5554
```

Avoid untargeted multi-device installation commands. Use the signed preview separately for live-source and upgrade testing.
