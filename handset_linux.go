// Android also selects Go's linux build tag. Host tests exercise this adapter
// against the same private, atomic file store used inside the app sandbox.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type handsetRequest struct {
	Directory, Operation, Zone string
	OffsetSeconds              int
	Settings                   Config
}

type handsetSource struct {
	Name, Status string
	Last, Retry  int64
}

type handsetResponse struct {
	Events, Alerts                           []Event
	Sources                                  []handsetSource
	LastSuccess, LastAttempt, LastBackground int64
	ActiveSchedule, Notice, Error            string
	Checked                                  bool
}

type handsetEngine struct {
	mu        sync.Mutex
	newPoller func() *FeedPoller
}

func unixMillis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func (r handsetRequest) settings() (Config, error) {
	cfg := r.Settings
	// This interface never reads a desktop profile or contacts a push server.
	cfg.Push, cfg.Topic, cfg.Server, cfg.TokenFile = false, "", "", ""
	cfg.Interval, cfg.Priority = defaultInterval, 4
	if r.OffsetSeconds < -18*3600 || r.OffsetSeconds > 18*3600 {
		return cfg, errors.New("invalid time zone offset")
	}
	location, err := time.LoadLocation(r.Zone)
	if r.Zone == "" || r.Zone == "Local" || err != nil {
		location = time.FixedZone("", r.OffsetSeconds)
	}
	cfg.location = location
	return cfg, validateConfig(cfg)
}

func handsetData(s State, cfg Config) handsetResponse {
	out := handsetResponse{Events: historyEvents(s), ActiveSchedule: s.Schedule, LastSuccess: unixMillis(latestSuccess(s))}
	if s.Checkpoint != nil {
		out.LastAttempt = unixMillis(s.Checkpoint.Attempt)
		out.LastBackground = unixMillis(s.Checkpoint.LastBackground)
	}
	for _, spec := range publicFeeds(cfg.News) {
		src := handsetSource{Name: spec.name, Status: "Waiting", Last: unixMillis(s.Last[spec.name])}
		if src.Last != 0 {
			src.Status = "Online"
		}
		if s.Checkpoint != nil {
			entry := s.Checkpoint.Sources[spec.name]
			if entry.Failure != "" {
				src.Status, src.Retry = entry.Failure, unixMillis(entry.RetryAt)
			}
		}
		out.Sources = append(out.Sources, src)
	}
	return out
}

func (h *handsetEngine) run(ctx context.Context, r handsetRequest) handsetResponse {
	h.mu.Lock()
	defer h.mu.Unlock()
	cfg, err := r.settings()
	if err != nil {
		return handsetResponse{Error: "Invalid monitoring settings"}
	}
	if !filepath.IsAbs(r.Directory) || prepareDir(r.Directory) != nil {
		return handsetResponse{Error: "Private storage unavailable"}
	}
	store := localStore{statePath: filepath.Join(r.Directory, "state.json")}
	state, notice, err := store.readState()
	if errors.Is(err, errFutureSchema) {
		return handsetResponse{Error: err.Error()}
	}
	if err != nil {
		return handsetResponse{Error: "Could not read saved history"}
	}
	if notice != "" {
		// Persist the recovery guard even for a read-only launch before a poll.
		state.Checkpoint = nil
		if store.writeState(state) != nil {
			return handsetResponse{Error: "Could not restore saved history"}
		}
	}

	poller := h.newPoller()
	start := poller.now().UTC()
	var gap time.Duration
	switch r.Operation {
	case "read":
		out := handsetData(state, cfg)
		out.Notice = notice
		return out
	case "refresh":
		gap = 15 * time.Second
	case "auto", "job":
		gap = pollInterval(cfg)
	default:
		return handsetResponse{Error: "Unknown monitoring action"}
	}

	previous := state.Checkpoint
	if previous != nil {
		if age := start.Sub(previous.Attempt); age >= 0 && age < gap {
			out := handsetData(state, cfg)
			if r.Operation == "refresh" {
				out.Notice = "Just checked. Try again in a few seconds."
			}
			return out
		}
		poller.restore(previous, cfg.RetentionDays)
	}
	if ctx.Err() != nil {
		return handsetResponse{Error: "Check stopped"}
	}
	results := (monitor{poller: poller}).poll(ctx, cfg, state, start)
	if ctx.Err() != nil {
		return handsetResponse{Error: "Check stopped"}
	}
	now := poller.now().UTC()
	cp := poller.checkpoint(start, cfg.RetentionDays)
	if previous != nil {
		cp.LastBackground = previous.LastBackground
		// This also covers a news source disabled during a retention change.
		for name, src := range cp.Sources {
			src.ImportBefore = previous.importBefore(name, cfg.RetentionDays)
			cp.Sources[name] = src
		}
	}
	var failures []Event
	for _, result := range results {
		if result.Err == nil {
			if !result.Unchanged {
				src := cp.Sources[result.Name]
				src.ImportBefore = time.Time{}
				cp.Sources[result.Name] = src
			}
			if r.Operation == "job" {
				cp.LastBackground = now
			}
			continue
		}
		// A host-level 429 can also defer sibling feeds without touching
		// their validators. Show that deferral in the status list.
		src := cp.Sources[result.Name]
		if !result.Deferred || src.Failure == "" || result.RetryAt.After(src.RetryAt) {
			src.Failure, src.RetryAt = sourceError(result.Err), result.RetryAt
		}
		cp.Sources[result.Name] = src
		if !result.Deferred && cfg.SourceFailures && previous != nil && state.Initialized[result.Name] && previous.Sources[result.Name].Failure == "" {
			failures = append(failures, Event{
				ID: "source:" + result.Name + ":" + now.Format(time.RFC3339Nano), Provider: result.Name,
				Kind: "Source failure", Text: src.Failure, Date: now,
			})
		}
	}
	state.Checkpoint = cp
	// A new installation may import banked resets already inside a
	// reminder window. The initial import must still be silent.
	initial := len(state.Initialized) == 0
	alerts := applyPoll(&state, cfg, results, now)
	// Store the entire expanded history and its deduplication IDs. Only
	// suppress archival imports, keeping live changes and expiry reminders.
	alerts = slices.DeleteFunc(alerts, func(event Event) bool {
		return event.Feed != "" && !event.Date.IsZero() && !event.Expiry.After(now) &&
			event.Date.Before(previous.importBefore(event.Feed, cfg.RetentionDays))
	})
	alerts = append(alerts, failures...)
	if initial || cfg.Paused || cfg.quiet(now) || notice != "" {
		alerts = nil
	}
	for _, e := range alerts {
		if e.Kind == "Banked expiry reminder" || e.Kind == "Source failure" {
			state.Events[e.ID] = e
		}
	}
	state.retainHistory(cfg.RetentionDays, now)
	if ctx.Err() != nil {
		return handsetResponse{Error: "Check stopped"}
	}
	// Send nothing until the deduplication identities are durable.
	if err := store.writeState(state); err != nil {
		return handsetResponse{Error: "Could not save history. Check available storage."}
	}
	out := handsetData(state, cfg)
	out.Alerts, out.Notice, out.Checked = alerts, notice, true
	return out
}

func (h *handsetEngine) request(ctx context.Context, data []byte) []byte {
	var req handsetRequest
	if len(data) > 64<<10 || json.Unmarshal(data, &req) != nil {
		return []byte(`{"Error":"Invalid monitor request"}`)
	}
	encoded, err := json.Marshal(h.run(ctx, req))
	if err != nil {
		return []byte(`{"Error":"Could not encode history"}`)
	}
	return encoded
}
