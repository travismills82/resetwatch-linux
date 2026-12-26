package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxFeedBytes = 4 << 20
const maxResetPages = 10

type FeedResult struct {
	Name      string
	Events    []Event
	Err       error
	Unchanged bool
	Deferred  bool // Retry delay, without a new request to the source.
	RetryAt   time.Time
}

type feedSpec struct {
	name  string
	url   string
	parse func([]byte) ([]Event, string, error)
	paged bool
}

type feedValidators struct {
	etag, modified string
}

type feedCache struct {
	validators feedValidators
	failures   int
	retryAt    time.Time
	err        error
}

// FeedPoller retains HTTP validators only after a response passes parsing.
// Calls are serialized so manual refreshes and scheduled polls use the same
// source backoff and never overlap.
type FeedPoller struct {
	mu      sync.Mutex
	client  *http.Client
	now     func() time.Time
	cache   map[string]feedCache
	blocked map[string]time.Time
}

func feedHostname(u *url.URL) string {
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func NewFeedPoller() *FeedPoller {
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			origin := via[0].URL
			if len(via) >= 4 || req.URL.Scheme != "https" || req.URL.User != nil ||
				feedHostname(req.URL) != feedHostname(origin) || req.URL.Port() != origin.Port() {
				return errors.New("disallowed feed redirect")
			}
			return nil
		},
	}
	return &FeedPoller{
		client: client, now: time.Now,
		cache: make(map[string]feedCache), blocked: make(map[string]time.Time),
	}
}

func singlePage(parse func([]byte) ([]Event, error)) func([]byte) ([]Event, string, error) {
	return func(body []byte) ([]Event, string, error) {
		events, err := parse(body)
		return events, "", err
	}
}

func publicFeeds(news bool) []feedSpec {
	specs := []feedSpec{
		{name: "Codex", url: codexAPI, parse: parseCodex, paged: true},
		{name: "Claude", url: claudeAPI, parse: singlePage(parseClaude)},
		{name: "Schedule", url: codexStatusAPI, parse: singlePage(parseCodexStatus)},
	}
	if news {
		specs = append(specs,
			feedSpec{name: "OpenAI news", url: openaiRSS, parse: singlePage(func(body []byte) ([]Event, error) {
				return parseRSS(body, "OpenAI news", "OpenAI")
			})},
			feedSpec{name: "Anthropic news", url: anthropicRSS, parse: singlePage(func(body []byte) ([]Event, error) {
				return parseRSS(body, "Anthropic news", "Anthropic")
			})},
		)
	}
	return specs
}

func (p *FeedPoller) Poll(ctx context.Context, c Config, full bool) []FeedResult {
	return p.poll(ctx, publicFeeds(c.News), full)
}

func (p *FeedPoller) poll(ctx context.Context, specs []feedSpec, full bool) []FeedResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	results := make(chan feedCacheUpdate, len(specs))
	for _, spec := range specs {
		cache := p.cache[spec.name]
		origin := spec.url
		if u, err := url.Parse(spec.url); err == nil {
			origin = feedHostname(u)
		}
		blockedUntil := p.blocked[origin]
		go func() {
			update := p.fetch(ctx, spec, cache, full, blockedUntil)
			update.origin = origin
			results <- update
		}()
	}
	out := make([]FeedResult, 0, len(specs))
	for range specs {
		update := <-results
		r := update.result
		p.cache[r.Name] = update.cache
		if r.Err == feedHTTPError(http.StatusTooManyRequests) && r.RetryAt.After(p.blocked[update.origin]) {
			p.blocked[update.origin] = r.RetryAt
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (p *FeedPoller) fetch(ctx context.Context, spec feedSpec, cache feedCache, full bool, blockedUntil time.Time) feedCacheUpdate {
	result := FeedResult{Name: spec.name}
	now := p.now().UTC()
	if now.Before(blockedUntil) && blockedUntil.After(cache.retryAt) {
		result.Deferred = true
		result.Err, result.RetryAt = feedHTTPError(http.StatusTooManyRequests), blockedUntil
		return feedCacheUpdate{result: result, cache: cache}
	}
	if now.Before(cache.retryAt) {
		result.Deferred = true
		result.Err, result.RetryAt = cache.err, cache.retryAt
		return feedCacheUpdate{result: result, cache: cache}
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()

	validators := cache.validators
	if full && spec.paged {
		validators = feedValidators{}
	}
	seenCursors := make(map[string]bool)
	var newValidators feedValidators
	endpoint := spec.url
	for page := 0; page < maxResetPages; page++ {
		body, responseValidators, status, retry, err := p.get(ctx, endpoint, validators)
		if err != nil {
			return p.failed(result, cache, retry, err)
		}
		if status == http.StatusNotModified {
			result.Unchanged = true
			return feedCacheUpdate{result: result, cache: feedCache{validators: cache.validators}}
		}
		parse := spec.parse
		// The tracker historically exposed its schedule as an HTML banner.
		// Use it only if the structured route no longer exists. Surface
		// transport errors and rate limits from the API directly.
		if spec.url == codexStatusAPI && (status == http.StatusNotFound || status == http.StatusGone) {
			body, _, status, retry, err = p.get(ctx, codexSite, feedValidators{})
			if err != nil {
				return p.failed(result, cache, retry, err)
			}
			responseValidators = feedValidators{}
			parse = singlePage(parseSchedule)
		}
		if status != http.StatusOK {
			return p.failed(result, cache, retry, feedHTTPError(status))
		}
		items, cursor, err := parse(body)
		if err != nil {
			return p.failed(result, cache, time.Time{}, fmt.Errorf("invalid feed: %w", err))
		}
		result.Events = append(result.Events, items...)
		if page == 0 {
			newValidators = responseValidators
		}
		if !spec.paged || !full || cursor == "" {
			break
		}
		if seenCursors[cursor] {
			return p.failed(result, cache, time.Time{}, errors.New("repeated pagination cursor"))
		}
		seenCursors[cursor] = true
		endpoint = spec.url + "?cursor=" + url.QueryEscape(cursor)
		validators = feedValidators{}
	}
	return feedCacheUpdate{result: result, cache: feedCache{validators: newValidators}}
}

type feedCacheUpdate struct {
	result FeedResult
	cache  feedCache
	origin string
}

type feedHTTPError int

func (e feedHTTPError) Error() string { return fmt.Sprintf("HTTP %d", e) }

func (p *FeedPoller) failed(result FeedResult, cache feedCache, retry time.Time, err error) feedCacheUpdate {
	cache.failures = min(cache.failures+1, 7)
	wait := min(30*time.Second<<uint(cache.failures-1), 30*time.Minute)
	cache.retryAt = p.now().UTC().Add(wait)
	if retry.After(cache.retryAt) {
		cache.retryAt = retry
	}
	cache.err = err
	result.Events = nil
	result.Err, result.RetryAt = err, cache.retryAt
	return feedCacheUpdate{result: result, cache: cache}
}

func (p *FeedPoller) get(ctx context.Context, endpoint string, validators feedValidators) ([]byte, feedValidators, int, time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, feedValidators{}, 0, time.Time{}, errors.New("invalid feed endpoint")
	}
	req.Header.Set("User-Agent", "ResetWatch/"+version+" (public announcement monitoring)")
	req.Header.Set("Accept", "application/json, application/rss+xml, text/html, */*")
	if validators.etag != "" {
		req.Header.Set("If-None-Match", validators.etag)
	}
	if validators.modified != "" {
		req.Header.Set("If-Modified-Since", validators.modified)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			err = errors.New("request canceled")
		case errors.Is(err, context.DeadlineExceeded):
			err = errors.New("request timed out")
		default:
			err = errors.New("network request failed")
		}
		return nil, feedValidators{}, 0, time.Time{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified && validators == (feedValidators{}) {
		return nil, feedValidators{}, 0, time.Time{}, errors.New("unexpected HTTP 304")
	}
	if resp.StatusCode != http.StatusOK {
		retry := retryAfter(resp.Header.Get("Retry-After"), p.now().UTC())
		return nil, feedValidators{}, resp.StatusCode, retry, nil
	}

	if resp.ContentLength > maxFeedBytes {
		return nil, feedValidators{}, resp.StatusCode, time.Time{}, errors.New("response exceeds size limit")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil {
		return nil, feedValidators{}, resp.StatusCode, time.Time{}, errors.New("could not read feed response")
	}
	if len(body) > maxFeedBytes {
		return nil, feedValidators{}, resp.StatusCode, time.Time{}, errors.New("response exceeds size limit")
	}
	return body, feedValidators{
		etag:     resp.Header.Get("ETag"),
		modified: resp.Header.Get("Last-Modified"),
	}, resp.StatusCode, time.Time{}, nil
}

func retryAfter(value string, now time.Time) time.Time {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		return now.Add(time.Duration(seconds) * time.Second)
	}
	if until, err := http.ParseTime(value); err == nil {
		return until.UTC()
	}
	return time.Time{}
}
