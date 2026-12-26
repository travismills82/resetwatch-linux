package main

import (
	"errors"
	"time"
)

// Short-lived jobs need the same rate limits and HTTP validators as a long-running
// desktop monitor. Commit them with the corresponding history, never ahead of it.
type pollCheckpoint struct {
	Attempt, LastBackground time.Time
	Sources                 map[string]sourceCheckpoint
	Blocked                 map[string]time.Time
	RetentionDays           int
}

type sourceCheckpoint struct {
	ETag, Modified string
	Failures       int
	Failure        string
	RetryAt        time.Time
	// A wider retention window may need to fetch older pages again. Keep
	// the old boundary until that particular source returns fresh data.
	ImportBefore time.Time `json:",omitzero"`
}

func (cp *pollCheckpoint) importBefore(name string, days int) time.Time {
	if cp == nil || name == "Schedule" {
		return time.Time{}
	}
	before := cp.Sources[name].ImportBefore
	if cp.RetentionDays > 0 && (days == 0 || days > cp.RetentionDays) {
		if cutoff := cp.Attempt.AddDate(0, 0, -cp.RetentionDays); cutoff.After(before) {
			before = cutoff
		}
	}
	return before
}

func (p *FeedPoller) restore(cp *pollCheckpoint, days int) {
	if cp == nil {
		return
	}
	for name, entry := range cp.Sources {
		cache := feedCache{failures: max(0, min(7, entry.Failures)), retryAt: entry.RetryAt}
		// Reimport previously excluded items when broadening retention.
		if cp.importBefore(name, days).IsZero() {
			cache.validators = feedValidators{etag: entry.ETag, modified: entry.Modified}
		}
		if entry.Failure != "" {
			cache.err = savedFailure(entry.Failure)
		} else {
			cache.retryAt = time.Time{}
		}
		p.cache[name] = cache
	}
	for host, until := range cp.Blocked {
		if until.After(p.now()) {
			p.blocked[host] = until
		}
	}
}

func (p *FeedPoller) checkpoint(start time.Time, days int) *pollCheckpoint {
	cp := &pollCheckpoint{Attempt: start.UTC(), RetentionDays: days, Sources: map[string]sourceCheckpoint{}, Blocked: p.blocked}
	for name, c := range p.cache {
		src := sourceCheckpoint{ETag: c.validators.etag, Modified: c.validators.modified, Failures: c.failures, RetryAt: c.retryAt}
		if c.err != nil {
			src.Failure = sourceError(c.err)
		}
		cp.Sources[name] = src
	}
	return cp
}

// Do not persist parser errors containing untrusted response fragments.
type savedFailure string

func (e savedFailure) Error() string { return string(e) }

func sourceError(err error) string {
	if restored, ok := err.(savedFailure); ok {
		return string(restored)
	}
	var status feedHTTPError
	if errors.As(err, &status) {
		return status.Error()
	}
	switch err.Error() {
	case "network request failed", "request timed out", "response exceeds size limit", "could not read feed response", "request canceled":
		return err.Error()
	default:
		return "Invalid feed response"
	}
}
