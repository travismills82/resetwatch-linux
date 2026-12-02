# Public data sources

| Source | What ResetWatch reads |
| --- | --- |
| [Codex Resets](https://codex-resets.com/) | The tracker's [documented JSON API](https://codex-resets.com/api/docs) supplies reset history and current reset status. This includes publicly announced regular resets, banked resets, and pending announcements or forecasts. |
| [Claude Resets](https://claude-resets.com/) | The [JSON feed](https://claude-resets.com/api/resets) supplies announcements, limit changes, and published banked-reset expirations. |
| [OpenAI News](https://openai.com/news/) | The first-party [RSS feed](https://openai.com/news/rss.xml) supplies company news and model releases. |
| [Anthropic News](https://www.anthropic.com/news) | The [Alan Turing Institute mirror](https://github.com/alan-turing-institute/ai-rss-feeds) supplies RSS items linking to Anthropic's newsroom. Mirror updates can lag the newsroom. |

New installations import each feed's first successful batch quietly. A first
Codex synchronization retrieves up to ten history pages. Routine polls request
the newest page. Each request has a 20-second timeout and a 4 MiB response
limit, and each source has a 40-second deadline per poll. ResetWatch reuses
ETag and Last-Modified validators in the running monitor when offered by the
server. The next eligible attempt after an error uses exponential backoff from
30 seconds to 30 minutes. A later server-specified Retry-After time takes
precedence, including on manual refresh. Source checks, retry times and
failures are visible in application status.

The Codex structured status feed is the primary source of the upcoming view.
If the status endpoint returns HTTP 404 or 410, ResetWatch checks the legacy
homepage banner. A pending reset remains pending until the tracker removes
or replaces it. The tracker can supply a deadline based on a statement such
as “by end of day.” ResetWatch displays that deadline as an estimate. A
countdown requires a matching explicit timestamp in the announcement or a
valid published banked-reset expiration. The watch item's own expiration
describes how long the forecast is active. All event timestamps are stored in
UTC and displayed in local time.

Where the feed identifies an observation or an unverified report, the event
carries that status. Every reset record and reminder concerns public
announcements. Eligibility and reset availability are specific to each account.
News filters classify model releases using explicit feed categories or
conservative headline patterns. Article links are the stable identity for
news, so RSS edits and tracking parameters do not replay old notifications.

## Other announcement feeds examined

The [Claude Platform release notes RSS feed](https://platform.claude.com/docs/en/release-notes/feed.xml)
returned valid RSS on December 2, 2026. It covers API, SDK and console updates
beyond the [Anthropic newsroom](https://www.anthropic.com/news), which does
not advertise its own feed. Many release-note items link to different anchors
on the same page. A future adapter would need to preserve each item's
permalink anchor to avoid collapsing announcements. Public newsroom monitoring
continues through the upstream mirror. The [OpenAI API changelog](https://developers.openai.com/api/docs/changelog)
also covers developer changes and is independent of the existing newsroom RSS.
The [Claude Resets calendar and RSS feeds](https://claude-resets.com/) cover much
of the existing JSON history. ResetWatch uses one Claude tracker feed for
events.

## Personal usage

Personal account monitoring is unavailable in this version. Public monitoring
uses the sources listed above and needs no AI account credentials.

- The local Codex app-server documents a read-only `account/rateLimits/read` RPC
  for ChatGPT rate-limit windows and `account/usage/read` for token activity.
  An opt-in adapter can exchange JSON-RPC with its own user-approved local
  session without handling account credentials in ResetWatch. The installed
  Codex CLI exposes `codex app-server`. Authenticated usage was outside the
  public-feed validation. [Codex app-server account protocol](https://learn.chatgpt.com/docs/app-server)
- Claude Code's `/usage` command shows the user's plan and session usage. The
  documented status-line hook can deliver five-hour and seven-day usage and
  reset timestamps from an active, eligible Claude Code session. Fields can
  be absent before an API response or after a window expires, and the user
  would need to opt into a local hook. [Claude Code usage](https://code.claude.com/docs/en/costs#using-the-usage-command), [Status-line input](https://code.claude.com/docs/en/statusline#rate-limit-usage)

## Validation

The regular tests use local HTTP fixtures. To make one live check of the
configured public endpoints, run from a system with network access. Leave at
least one normal five-minute polling interval between repetitions.

```bash
RESETWATCH_LIVE_TEST=1 go test -count=1 -run '^TestPublicSourcesLive$' -v ./...
```

On December 2, 2026, the Ubuntu test host parsed 20 Codex reset records,
22 Claude records, 1,435 OpenAI stories, 88 Anthropic stories, and one Codex
schedule. The schedule's tracker time was December 3 at 08:00 UTC. The source
said the reset would happen by end of day and gave no exact time, so the test
reported verified timing as false.
