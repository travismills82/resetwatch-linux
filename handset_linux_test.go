package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type phoneFixture struct {
	now               time.Time
	revision, status  int
	oldRecord         bool
	hits, conditional atomic.Int32
}

func (f *phoneFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	f.hits.Add(1)
	header := make(http.Header)
	status, body := http.StatusOK, ""
	if req.Header.Get("If-None-Match") != "" {
		f.conditional.Add(1)
	}
	header.Set("ETag", fmt.Sprintf(`"revision-%d"`, f.revision))
	switch req.URL.String() {
	case codexAPI:
		if f.status != 0 {
			status = f.status
			header.Set("Retry-After", "1200")
		}
		body = fmt.Sprintf(`{"data":[{"id":"%d","announced_at":"2026-12-03T01:00:00Z","reset_type":"regular","text":"Public event 🗓️"}]}`, f.revision)
		if f.oldRecord {
			body = strings.TrimSuffix(body, "]}") + `,{"id":"old","announced_at":"2026-01-02T01:00:00Z","reset_type":"regular","text":"Archive"}]}`
		}
	case codexStatusAPI:
		body = `{"data":{"scheduled_reset":null,"active_watch":null}}`
	case claudeAPI:
		body = `{"providers":{"claude":{"events":[]}}}`
	default:
		return nil, fmt.Errorf("unexpected request")
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func (f *phoneFixture) poller() *FeedPoller {
	p := NewFeedPoller()
	p.now = func() time.Time { return f.now }
	p.client.Transport = f
	return p
}

func newPhoneTest(t *testing.T) (*handsetEngine, *phoneFixture, handsetRequest) {
	t.Helper()
	f := &phoneFixture{now: time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)}
	req := handsetRequest{
		Directory: filepath.Join(t.TempDir(), "monitor"), Operation: "auto", Zone: "America/Chicago",
		Settings: Config{Regular: true, Banked: true, Other: true, SourceFailures: true},
	}
	return &handsetEngine{newPoller: f.poller}, f, req
}

func TestHandsetPersistentSyncAndExclusion(t *testing.T) {
	engine, f, req := newPhoneTest(t)
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var first handsetResponse
	if err := json.Unmarshal(engine.request(t.Context(), data), &first); err != nil {
		t.Fatal(err)
	}
	if !first.Checked || len(first.Events) != 1 || len(first.Alerts) != 0 || len(first.Sources) != 3 || first.Events[0].Text != "Public event 🗓️" {
		t.Fatalf("first check %+v", first)
	}
	if got := engine.run(t.Context(), req); got.Checked || got.LastSuccess != first.LastSuccess {
		t.Fatal("auto throttle", got)
	}
	file := filepath.Join(req.Directory, "state.json")
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("history mode", info, err)
	}
	f.now = f.now.Add(6 * time.Minute)
	f.revision++
	engine = &handsetEngine{newPoller: f.poller}
	var wg sync.WaitGroup
	var total atomic.Int32
	for _, op := range []string{"job", "auto", "refresh"} {
		wg.Go(func() {
			r := req
			r.Operation = op
			resp := engine.run(t.Context(), r)
			if resp.Error != "" {
				t.Error(resp.Error)
			}
			total.Add(int32(len(resp.Alerts)))
		})
	}
	wg.Wait()
	if total.Load() != 1 || f.hits.Load() != 6 || f.conditional.Load() != 3 {
		t.Fatal("overlap", total.Load(), f.hits.Load(), f.conditional.Load())
	}
	req.Operation = "read"
	if got := engine.run(t.Context(), req); len(got.Events) != 2 || got.Checked || f.hits.Load() != 6 {
		t.Fatal("offline history", got)
	}
}

func TestHandsetBackoffSurvivesRestart(t *testing.T) {
	engine, f, req := newPhoneTest(t)
	engine.run(t.Context(), req)
	f.status = 429
	f.now = f.now.Add(5 * time.Minute)
	failed := engine.run(t.Context(), req)
	if len(failed.Alerts) != 1 || failed.Alerts[0].Kind != "Source failure" || failed.Sources[0].Status != "HTTP 429" {
		t.Fatal(failed)
	}
	f.status = 0
	f.now = f.now.Add(5 * time.Minute)
	engine = &handsetEngine{newPoller: f.poller}
	held := engine.run(t.Context(), req)
	if f.hits.Load() != 7 || len(held.Alerts) != 0 || held.Sources[2].Status != "HTTP 429" || held.Sources[0].Status != "HTTP 429" {
		t.Fatal("host hold", f.hits.Load(), held)
	}
	f.now = f.now.Add(16 * time.Minute)
	recovered := engine.run(t.Context(), req)
	if f.hits.Load() != 10 || len(recovered.Alerts) != 0 || recovered.Sources[0].Status != "Online" {
		t.Fatal("recovery", recovered)
	}
}

func TestHandsetLocalClockSilenceAndReminder(t *testing.T) {
	engine, f, req := newPhoneTest(t)
	engine.run(t.Context(), req)
	req.Settings.QuietStart, req.Settings.QuietEnd = "22:00", "07:00"
	f.now = f.now.Add(6 * time.Minute)
	f.revision++
	quiet := engine.run(t.Context(), req)
	if len(quiet.Alerts) != 0 || len(quiet.Events) != 2 {
		t.Fatal("local time quiet hours", quiet)
	}
	f.now = f.now.Add(10 * time.Hour)
	if got := engine.run(t.Context(), req); len(got.Alerts) != 0 {
		t.Fatal("quiet event replay", got)
	}
	cfg, err := req.settings()
	if err != nil {
		t.Fatal(err)
	}
	cfg.ReminderHours = []int{1}
	state := newState()
	event := Event{ID: "banked", Kind: "Banked reset", Provider: "Claude", Expiry: f.now.Add(30 * time.Minute)}
	state.Events[event.ID] = event
	first := state.reminders(cfg, f.now)
	if len(first) != 1 || !strings.Contains(first[0].Text, "08:36 CST") || len(state.reminders(cfg, f.now)) != 0 {
		t.Fatal("local reminder", first)
	}
}

func TestHandsetCancellationRecoveryAndFutureSchema(t *testing.T) {
	engine, f, req := newPhoneTest(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := engine.run(ctx, req); got.Error == "" || f.hits.Load() != 0 {
		t.Fatal("cancellation", got)
	}
	engine.run(t.Context(), req)
	f.now = f.now.Add(6 * time.Minute)
	f.revision++
	engine.run(t.Context(), req)
	path := filepath.Join(req.Directory, "state.json")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	req.Operation = "read"
	got := engine.run(t.Context(), req)
	if got.Notice == "" || len(got.Events) != 1 {
		t.Fatal("corrupt recovery", got)
	}
	req.Operation = "job"
	got = engine.run(t.Context(), req)
	if len(got.Alerts) != 0 || len(got.Events) != 2 {
		t.Fatal("recovery replay", got)
	}
	future := `{"Schema":1000}`
	if err := os.WriteFile(path, []byte(future), 0600); err != nil {
		t.Fatal(err)
	}
	got = engine.run(t.Context(), req)
	raw, err := os.ReadFile(path)
	if err != nil || got.Error == "" || string(raw) != future {
		t.Fatal("future schema", got, err)
	}
}

// A payload comparable to the largest public feed exercises several garbage
// collections while parsing, normalizing and writing the phone history. This
// test is also runnable on an Android emulator with go test -c.
func TestHandsetLargeNewsImport(t *testing.T) {
	var rss strings.Builder
	rss.WriteString("<rss><channel>")
	for i := 0; i < 1600; i++ {
		fmt.Fprintf(&rss, `<item><title>Fixture %d 🗓️</title><pubDate>Wed, 02 Dec 2026 08:00:00 GMT</pubDate><link>https://example.org/news/%d</link><description>%s</description></item>`, i, i, strings.Repeat("f", 480))
	}
	rss.WriteString("</channel></rss>")
	body := []byte(rss.String())
	store := localStore{statePath: filepath.Join(t.TempDir(), "state.json")}
	s := newState()
	cfg := Config{News: true, RetentionDays: 365}
	now := time.Date(2026, 12, 25, 21, 0, 0, 0, time.UTC)
	for iteration := 0; iteration < 3; iteration++ {
		events, err := parseRSS(body, "OpenAI news", "OpenAI")
		if err != nil || len(events) != 1600 {
			t.Fatalf("parse %d: %v, %d events", iteration, err, len(events))
		}
		alerts := applyPoll(&s, cfg, []FeedResult{{Name: "OpenAI news", Events: events}}, now.Add(time.Duration(iteration)*time.Hour))
		if len(alerts) != 0 {
			t.Fatal("replayed a news headline")
		}
		if err := store.writeState(s); err != nil {
			t.Fatal(err)
		}
		s, _, err = store.readState()
		if err != nil || len(s.Events) != 1600 {
			t.Fatal("reload", err, len(s.Events))
		}
		out := handsetData(s, cfg)
		encoded, err := json.Marshal(out)
		if err != nil || len(encoded) < 100000 {
			t.Fatal("snapshot", err, len(encoded))
		}
	}
}

func TestHandsetBackgroundStatusRequiresSuccess(t *testing.T) {
	engine, f, req := newPhoneTest(t)
	first := engine.run(t.Context(), req)
	req.Operation = "job"
	if immediate := engine.run(t.Context(), req); immediate.Checked || immediate.LastBackground != 0 || first.LastBackground != 0 {
		t.Fatal("a coalesced or interactive poll counted as background work")
	}
	f.now = f.now.Add(15 * time.Minute)
	checked := engine.run(t.Context(), req)
	if !checked.Checked || checked.LastBackground != f.now.UnixMilli() {
		t.Fatal("missing successful background time")
	}
	req.Operation = "read"
	restarted := (&handsetEngine{newPoller: f.poller}).run(t.Context(), req)
	if restarted.LastBackground != checked.LastBackground {
		t.Fatal("lost background time on restart")
	}
	f.now = f.now.Add(15 * time.Minute)
	req.Operation = "job"
	failed := &handsetEngine{newPoller: func() *FeedPoller {
		p := f.poller()
		p.client.Transport = offlineTransport{}
		return p
	}}
	offline := failed.run(t.Context(), req)
	if !offline.Checked || offline.LastBackground != checked.LastBackground {
		t.Fatal("an offline check replaced the successful time")
	}
}

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("offline")
}

func TestHandsetExpandedHistoryImportsQuietlyAfterFailure(t *testing.T) {
	engine, f, req := newPhoneTest(t)
	req.Settings.RetentionDays = 30
	f.oldRecord = true
	first := engine.run(t.Context(), req)
	if len(first.Events) != 1 || len(first.Alerts) != 0 {
		t.Fatal("initial window", first)
	}
	req.Settings.RetentionDays = 0
	req.Settings.SourceFailures = false
	f.now = f.now.Add(6 * time.Minute)
	f.status = 503
	engine.run(t.Context(), req)
	f.status = 0
	f.now = f.now.Add(30 * time.Minute)
	f.revision++
	// A newly discovered live item and an old article arrive in one batch.
	restart := &handsetEngine{newPoller: f.poller}
	got := restart.run(t.Context(), req)
	if len(got.Events) != 3 || len(got.Alerts) != 1 || got.Alerts[0].ID != "codex:1" {
		t.Fatalf("imported %d, alerts %v", len(got.Events), got.Alerts)
	}
	f.now = f.now.Add(6 * time.Minute)
	if got := restart.run(t.Context(), req); len(got.Alerts) != 0 {
		t.Fatal("backfill replay", got.Alerts)
	}
}
