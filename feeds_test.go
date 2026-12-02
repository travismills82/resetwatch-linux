package main

import (
	"fmt"
	"testing"
	"time"
)

func TestCodexStatusTiming(t *testing.T) {
	for _, tc := range []struct {
		name, timing, text, sourceType string
		hasTime, verified              bool
	}{
		{"estimate", "2026-12-03T08:00:00Z", "We reset again tomorrow by EOD.", "x_post", true, false},
		{"by deadline", "2026-12-03T08:00:00Z", "Reset by end of day. Tracker target at 2026-12-03T08:00:00Z.", "x_post", true, false},
		{"exact", "2026-12-03T00:00:00-08:00", "Reset at 2026-12-03T08:00:00Z.", "x_post", true, true},
		{"wording uncertain", "2026-12-03T08:00:00Z", "Aim to reset at 2026-12-03T08:00:00Z.", "x_post", true, false},
		{"different timestamp", "2026-12-03T08:00:00Z", "Reset at 2026-12-03T09:00:00Z.", "x_post", true, false},
		{"unverified source", "2026-12-03T08:00:00Z", "Reset at 2026-12-03T08:00:00Z.", "observed", true, false},
		{"no clock information", "", "Reset announced.", "x_post", false, false},
		{"date only", "2026-12-03", "Reset announced.", "x_post", false, false},
		{"before announcement", "2026-12-01T08:00:00Z", "Reset announced.", "x_post", false, false},
		{"invalid offset", "2026-12-03T08:00:00+00:60", "Reset announced.", "x_post", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"data":{"scheduled_reset":{"id":"4321","status":"scheduled","announced_at":"2026-12-02T01:02:03Z","scheduled_for":%q,"text":%q,"source":{"type":%q,"url":"https://x.com/thsottiaux/status/4321"}},"active_watch":null}}`, tc.timing, tc.text, tc.sourceType)
			events, err := parseCodexStatus([]byte(body))
			if err != nil || len(events) != 1 {
				t.Fatalf("schedule response: %+v, %v", events, err)
			}
			event := events[0]
			if event.ID != "schedule:https://x.com/thsottiaux/status/4321" || event.Kind != "Upcoming reset" ||
				event.ScheduledAt.IsZero() == tc.hasTime || event.TimingVerified != tc.verified {
				t.Fatalf("schedule data: %+v", event)
			}
			if tc.hasTime && (event.ScheduledAt.Location() != time.UTC || event.ScheduledAt.Hour() != 8) {
				t.Fatalf("expected UTC midnight+8h: %v", event.ScheduledAt)
			}
		})
	}
}

func TestCodexStatusWatchAndEmpty(t *testing.T) {
	const watch = `{"data":{"scheduled_reset":null,"active_watch":{"level":"elevated","observed_at":"2026-12-02T01:02:03Z","expires_at":"2026-12-03T07:00:00Z","text":"Possible reset","forecast_window":"One day","source":{"url":"https://x.com/thsottiaux/status/4321"}}}}`
	events, err := parseCodexStatus([]byte(watch))
	if err != nil || len(events) != 1 || events[0].Kind != "Reset forecast" ||
		events[0].Expiry.IsZero() || !events[0].ScheduledAt.IsZero() || events[0].TimingVerified || !events[0].Unverified {
		t.Fatalf("forecast: %+v, %v", events, err)
	}
	events, err = parseCodexStatus([]byte(`{"data":{"scheduled_reset":null,"active_watch":null}}`))
	if err != nil || len(events) != 0 {
		t.Fatalf("empty status: %+v, %v", events, err)
	}
	if _, err := parseCodexStatus([]byte(`{"data":{}}`)); err == nil {
		t.Fatal("missing status fields were silently accepted")
	}
	const scheduled = `{"data":{"latest_reset":null,"scheduled_reset":{"id":"1234","status":"scheduled","reset_type":"regular","announced_at":"2026-12-02T04:00:00Z","scheduled_for":null,"text":"More details tomorrow","source":{"type":"x_post","author":"thsottiaux","url":"https://x.com/thsottiaux/status/1234"}},"active_watch":null,"stats":{"total":10,"last_reset_at":null,"days_since_last":null,"avg_interval_days":null}},"meta":{"api_version":"v1","generated_at":"2026-12-02T09:00:00Z"}}`
	events, err = parseCodexStatus([]byte(scheduled))
	if err != nil || len(events) != 1 || events[0].Kind != "Upcoming reset" ||
		!events[0].ScheduledAt.IsZero() || events[0].TimingVerified {
		t.Errorf("published upcoming reset with no time: %+v, %v", events, err)
	}
}

func TestCodexObservedReset(t *testing.T) {
	const body = `{"data":[
		{"id":"observed-8","reset_type":"regular","announced_at":"2026-12-02T08:00:00Z","text":"Counters changed","source":{"type":"observed"}},
		{"id":"bad-date","reset_type":"regular","announced_at":"2026-12-02T8:00:00Z","source":{"type":"observed"}}
	],"pagination":{"has_more":false,"next_cursor":null},"meta":{"api_version":"v1","generated_at":"2026-12-02T09:00:00Z"}}`
	events, cursor, err := parseCodex([]byte(body))
	if err != nil || cursor != "" || len(events) != 1 || events[0].URL != codexSite || !events[0].Unverified {
		t.Errorf("observed reset: %+v, %q, %v", events, cursor, err)
	}
}

func TestClaudeExpiryAndTrust(t *testing.T) {
	const body = `{"providers":{"claude":{"events":[
		{"id":"valid","date":"2026-11-10T01:00:00Z","kind":"reset","resetType":"banked","usableUntil":"2026-12-10T14:00:00-08:00","verification":"curated"},
		{"id":"no-zone","date":"2026-11-10T01:00:00Z","kind":"reset","resetType":"banked","usableUntil":"2026-12-10T14:00:00"},
		{"id":"unverified","date":"2026-11-10T01:00:00Z","kind":"reset","resetType":"banked","usableUntil":"2026-12-10T22:00:00Z","verification":"detected","url":"https://user:secret@example.invalid"},
		{"id":"expired-first","date":"2026-11-10T01:00:00Z","kind":"reset","resetType":"banked","usableUntil":"2026-10-10T22:00:00Z"}
	]}}}`
	events, err := parseClaude([]byte(body))
	if err != nil || len(events) != 4 {
		t.Fatalf("events: %+v %v", events, err)
	}
	if events[0].Expiry.Location() != time.UTC || events[0].Expiry.Hour() != 22 {
		t.Errorf("incorrect UTC expiry: %v", events[0].Expiry)
	}
	if !events[1].Expiry.IsZero() || !events[2].Expiry.IsZero() || !events[3].Expiry.IsZero() {
		t.Errorf("ineligible expiry: %+v", events)
	}
	if !events[2].Unverified || events[2].URL != claudeSite {
		t.Errorf("untrusted record metadata: %+v", events[2])
	}
}

func TestRSSModelReleaseClassification(t *testing.T) {
	for _, tc := range []struct{ title, kind string }{
		{"Introducing GPT‑6.2 Astra and Sol", "Model release"},
		{"Introducing Claude Sonnet 5.5", "Model release"},
		{"Claude Opus 4.1", "Model release"},
		{"GPT-6 models demonstrate new capabilities", "Company news"},
		{"Introducing GPT-5 System Card", "Company news"},
		{"Introducing GPT-5 in Codex", "Company news"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			body := fmt.Sprintf(`<rss><channel><item><title>%s</title><link>https://example.org/news</link><pubDate>Wed, 02 Dec 2026 08:00:00 GMT</pubDate></item></channel></rss>`, tc.title)
			events, err := parseRSS([]byte(body), "OpenAI news", "OpenAI")
			if err != nil || len(events) != 1 || events[0].Kind != tc.kind {
				t.Fatalf("release classification: %+v %v", events, err)
			}
		})
	}
}
