# Configuration and notifications

## Linux files

| Purpose | Path with XDG overrides | Default |
| --- | --- | --- |
| Configuration | `$XDG_CONFIG_HOME/resetwatch/config.json` | `~/.config/resetwatch/config.json` |
| History and queued notifications | `$XDG_STATE_HOME/resetwatch/state.json` | `~/.local/state/resetwatch/state.json` |
| User data directory | `$XDG_DATA_HOME/resetwatch/` | `~/.local/share/resetwatch/` |
| Cache directory | `$XDG_CACHE_HOME/resetwatch/` | `~/.cache/resetwatch/` |

ResetWatch uses only absolute XDG overrides. The Linux application creates private directories and writes settings and history with mode `0600`. Change settings in the dashboard, or edit the file with a local editor and run `resetwatch --reload`. If JSON is rejected, check `resetwatch --doctor` and repair the file. The monitor uses safe defaults at startup and keeps its current configuration on a failed reload.

A valid history file from upstream can be copied to the state directory as `state.json` while the monitor is stopped. Copy the old configuration separately and set both files to mode `0600`. Linux migrates old state on read, keeps a previous persisted state, and preserves damaged history separately during recovery. A history file from a newer schema requires a compatible build. On Windows, existing settings and history remain under `%LOCALAPPDATA%\ResetWatch`.

| Setting | Meaning |
| --- | --- |
| `Interval` | Seconds between polls, 300 by default. |
| `Desktop`, `Push` | Enable Linux desktop or ntfy alerts independently. |
| `Regular`, `Banked`, `Other`, `News` | Toggle reset, banked, schedule/limit and company/model alerts. The last setting also controls news feed polling. |
| `Providers` | Optional map of provider names to booleans. Missing providers are enabled. |
| `SourceFailures` | Report a source's transition from working to unavailable. |
| `ReminderHours` | Whole hours before a banked reset expires. Default thresholds are 24 and 1. Set `[]` to disable. |
| `RetentionDays` | Visible history retention in whole days. Zero keeps history. |
| `Paused` | Pause automatic notifications while continuing to synchronize. |
| `QuietStart`, `QuietEnd` | A local `HH:MM` range. Leave both empty to disable. |
| `Urgency`, `Sound`, `SoundName` | Desktop urgency from 0 to 2 and freedesktop sound hints. Support varies by desktop. |
| `Theme`, `MinimizeToTray` | System, light or dark theme and optional close-to-tray. |
| `Server`, `Topic`, `Priority`, `TokenFile` | ntfy destination, priority from 1 to 5, and optional private token file. |

Quiet hours and paused mode suppress new automatic alerts. Previously queued ntfy retries wait until alerts resume or the queue item expires. Desktop and mobile test alerts run on demand. First synchronization imports existing events quietly apart from eligible expiry reminders.

## Android and iOS

1. Install [ntfy](https://ntfy.sh/) on the phone.
2. Enable mobile notifications in ResetWatch Settings and enter the server URL, normally `https://ntfy.sh`.
3. Keep the generated random topic, or enter a topic configured by your server administrator. Subscribe to it in ntfy using the same server. Treat the topic like a password.
4. Save and send a test. On a headless host, run `resetwatch --test-notification --channel mobile`. Confirm the result on your phone. The service's accepted status confirms server acknowledgment.
5. Allow notification permissions on the device. For self-hosted iOS delivery, check the [ntfy server documentation](https://docs.ntfy.sh/config/#ios-instant-notifications).

On a headless Linux installation, start your service once to generate the configuration. Set `Push` to true in the local JSON, and set `Server` and `Topic` as needed. Use a local editor so private values stay out of command arguments and shell history. Reload the service and send the test.

## Self-hosted ntfy and access tokens

Linux supports HTTPS servers with or without a bearer token. For local unauthenticated testing, HTTP is accepted on loopback. Configure your remote self-hosted server with HTTPS. Issue a token scoped for publishing to the topic and use a subscriber credential on the phone as appropriate.

Store the token in a private regular file you own. Set `TokenFile` to its absolute path. Use a private editor or enter it using Bash's silent prompt.

```bash
umask 077
config_dir="${XDG_CONFIG_HOME:-$HOME/.config}/resetwatch"
mkdir -p "$config_dir"
read -rsp 'ntfy access token: ' resetwatch_token
printf '\n'
printf '%s\n' "$resetwatch_token" > "$config_dir/ntfy-token"
unset resetwatch_token
chmod 600 "$config_dir/ntfy-token"
```

Keep the token file and configuration out of version control and diagnostics. Automatic Linux mobile delivery retries connection failures and explicit throttling or unavailable responses with bounded backoff. A delivery that may already have reached ntfy is reported as unconfirmed. Alerts queued for one server/topic are discarded when that destination changes. Windows keeps the original unauthenticated ntfy settings UI.

## Troubleshooting

- **Dashboard cannot contact the monitor.** Run `resetwatch --doctor` and check `systemctl --user status resetwatch`. The service and desktop must share the state directory and runtime environment.
- **Missing tray icon.** Run `resetwatch --doctor` from the graphical session. Install or enable your desktop's StatusNotifierItem implementation if desired. Open the dashboard from the launcher regardless of tray availability.
- **Desktop test fails.** A logged-in graphical session with a freedesktop notification service is required. Check notification permissions and Do Not Disturb.
- **Mobile test fails.** Check that mobile is enabled, the endpoint uses the correct host and TLS, the token file is private, and the token can publish. A successful server response and phone receipt are separate checks.
- **Source unavailable.** Check source health and its retry time with `resetwatch --status`. Monitoring keeps the cached history. The tracker or feed may be rate limited or temporarily unavailable.
- **Dashboard starts with no announcements.** Wait for the first synchronization to complete and check source health. No personal quotas or reset times are inferred.
