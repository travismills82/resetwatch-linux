package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func quietFeed([]byte) ([]Event, string, error) { return []Event{}, "", nil }

func TestFeedPollerConditionalAndBackoff(t *testing.T) {
	const etag = `"example-v1"`
	const modified = "Wed, 02 Dec 2026 08:00:00 GMT"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch requests.Add(1) {
		case 1:
			w.Header().Set("ETag", etag)
			w.Header().Set("Last-Modified", modified)
			fmt.Fprint(w, "valid response")
		case 2:
			if req.Header.Get("If-None-Match") != etag || req.Header.Get("If-Modified-Since") != modified {
				t.Errorf("missing conditional headers: %v", req.Header)
			}
			w.WriteHeader(http.StatusNotModified)
		case 3:
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
		case 4:
			w.WriteHeader(http.StatusOK)
		default:
			t.Error("made an extra request")
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	poller := NewFeedPoller()
	poller.now = func() time.Time { return now }
	check := func() FeedResult {
		return poller.poll(t.Context(), []feedSpec{{name: "test", url: server.URL, parse: quietFeed}}, false)[0]
	}

	if result := check(); result.Err != nil || result.Unchanged {
		t.Fatalf("initial poll: %+v", result)
	}
	if result := check(); result.Err != nil || !result.Unchanged {
		t.Fatalf("conditional poll: %+v", result)
	}
	retryAt := now.Add(10 * time.Minute)
	if result := check(); result.Err == nil || result.Err.Error() != "HTTP 429" || !result.RetryAt.Equal(retryAt) {
		t.Fatalf("rate limit: %+v", result)
	}
	now = now.Add(5 * time.Minute)
	if result := check(); result.Err == nil || requests.Load() != 3 {
		t.Fatalf("rate limit bypassed: %+v, requests=%d", result, requests.Load())
	}
	sibling := feedSpec{name: "same host", url: server.URL + "/another-route", parse: quietFeed}
	result := poller.poll(t.Context(), []feedSpec{sibling}, false)[0]
	if result.Err == nil || !result.RetryAt.Equal(retryAt) || requests.Load() != 3 {
		t.Fatalf("same host bypassed rate limit: %+v, requests=%d", result, requests.Load())
	}
	now = retryAt
	if result := check(); result.Err != nil || requests.Load() != 4 {
		t.Fatalf("rate limit recovery: %+v, requests=%d", result, requests.Load())
	}
}

func TestFeedPollerKeepsLastValidValidators(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		reqNum := requests.Add(1)
		if reqNum > 1 && req.Header.Get("If-None-Match") != `"good"` {
			t.Error("invalid response replaced the working ETag")
		}
		if reqNum == 2 {
			w.Header().Set("ETag", `"bad"`)
			fmt.Fprint(w, "bad")
			return
		}
		w.Header().Set("ETag", `"good"`)
		fmt.Fprint(w, "good")
	}))
	defer server.Close()

	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	poller := NewFeedPoller()
	poller.now = func() time.Time { return now }
	spec := feedSpec{name: "test", url: server.URL, parse: func(body []byte) ([]Event, string, error) {
		if string(body) == "bad" {
			return nil, "", errors.New("malformed response")
		}
		return nil, "", nil
	}}
	poll := func() FeedResult { return poller.poll(t.Context(), []feedSpec{spec}, false)[0] }
	if result := poll(); result.Err != nil {
		t.Fatal(result.Err)
	}
	if result := poll(); result.Err == nil || !result.RetryAt.Equal(now.Add(30*time.Second)) {
		t.Fatalf("expected backoff for malformed response: %+v", result)
	}
	now = now.Add(time.Minute)
	if result := poll(); result.Err != nil {
		t.Fatal(result.Err)
	}
}

func TestFeedPollerResponseLimitAndCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.(http.Flusher).Flush()
		fmt.Fprint(w, strings.Repeat("x", maxFeedBytes+1))
	}))
	defer server.Close()

	poller := NewFeedPoller()
	results := poller.poll(t.Context(), []feedSpec{
		{name: "first", url: server.URL, parse: quietFeed},
		{name: "second", url: server.URL, parse: quietFeed},
	}, false)
	for _, result := range results {
		if result.Err == nil || result.Err.Error() != "response exceeds size limit" {
			t.Fatalf("accepted oversized response: %+v", result)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	result := poller.poll(ctx, []feedSpec{{name: "canceled", url: server.URL, parse: quietFeed}}, false)[0]
	if result.Err == nil || result.Err.Error() != "request canceled" {
		t.Fatalf("canceled request: %+v", result)
	}
}

func TestFeedPollerBoundedPagination(t *testing.T) {
	const cursor = "ABC+=/?"
	var pages atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		page := pages.Add(1)
		if page > 1 && req.URL.Query().Get("cursor") != cursor {
			t.Errorf("incorrectly encoded cursor: %v", req.URL.Query())
		}
		fmt.Fprintf(w, `{"data":[{"id":"%d","reset_type":"regular","announced_at":"2026-12-02T04:44:12Z"}],"pagination":{"has_more":true,"next_cursor":%q}}`, page, cursor)
	}))
	defer server.Close()
	poller := NewFeedPoller()
	poll := func(full bool) FeedResult {
		return poller.poll(t.Context(), []feedSpec{{name: "Codex", url: server.URL, parse: parseCodex, paged: true}}, full)[0]
	}
	if result := poll(false); result.Err != nil || len(result.Events) != 1 || pages.Load() != 1 {
		t.Fatalf("incremental page: %+v (%d requests)", result, pages.Load())
	}
	pages.Store(0)
	if result := poll(true); result.Err == nil || result.Err.Error() != "repeated pagination cursor" || pages.Load() != 2 {
		t.Fatalf("repeated cursor: %+v (%d requests)", result, pages.Load())
	}
}

func TestPublicSourcesLive(t *testing.T) {
	if os.Getenv("RESETWATCH_LIVE_TEST") != "1" {
		t.Skip("set RESETWATCH_LIVE_TEST=1 for one live poll")
	}
	poller := NewFeedPoller()
	for _, result := range poller.Poll(t.Context(), defaults(), false) {
		if result.Err != nil {
			t.Errorf("%s: %v", result.Name, result.Err)
			continue
		}
		if result.Name != "Schedule" && len(result.Events) == 0 {
			t.Errorf("%s: received no validated announcements", result.Name)
		}
		t.Logf("%s: %d validated records", result.Name, len(result.Events))
		for _, event := range result.Events {
			if event.Feed == "Schedule" && !event.ScheduledAt.IsZero() {
				t.Logf("%s: scheduled time %s, published exact timing %t", event.Provider, event.ScheduledAt.Format(time.RFC3339), event.TimingVerified)
			}
		}
	}
}
