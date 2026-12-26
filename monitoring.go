package main

import (
	"context"
	"sort"
	"strings"
	"time"
)

// The desktop and service use the same poller and history transition.
type monitor struct {
	poller *FeedPoller
}

func newMonitor() monitor { return monitor{poller: NewFeedPoller()} }

func (m monitor) poll(ctx context.Context, cfg Config, state State, now time.Time) []FeedResult {
	full := !state.Initialized["Codex"] || now.Sub(state.Last["Codex"]) > 24*time.Hour ||
		!state.Checkpoint.importBefore("Codex", cfg.RetentionDays).IsZero()
	return m.poller.Poll(ctx, cfg, full)
}

func applyPoll(state *State, cfg Config, results []FeedResult, now time.Time) []Event {
	var alerts []Event
	now = now.UTC()
	for _, result := range results {
		alerts = append(alerts, state.apply(result, cfg, now)...)
	}
	alerts = append(alerts, state.reminders(cfg, now)...)
	sort.SliceStable(alerts, func(i, j int) bool { return alerts[i].Date.Before(alerts[j].Date) })
	return alerts
}

func pollInterval(cfg Config) time.Duration {
	return time.Duration(cfg.Interval) * time.Second
}

func historyEvents(state State) []Event {
	events := make([]Event, 0, len(state.Events))
	for _, event := range state.Events {
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].Date.Equal(events[j].Date) {
			return events[i].ID < events[j].ID
		}
		return events[i].Date.After(events[j].Date)
	})
	return events
}

func upcomingEvents(events []Event, now time.Time, active string) []Event {
	out := make([]Event, 0)
	for _, event := range events {
		if event.Feed == "Schedule" && event.ID != active {
			continue
		}
		if event.ID == active && active != "" && event.Kind != "Reset forecast" || event.ScheduledAt.After(now) || event.Expiry.After(now) {
			out = append(out, event)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		when := func(e Event) time.Time {
			if !e.ScheduledAt.IsZero() {
				return e.ScheduledAt
			}
			return e.Expiry
		}
		return when(out[i]).Before(when(out[j]))
	})
	return out
}

func latestSuccess(state State) time.Time {
	var last time.Time
	for _, at := range state.Last {
		if at.After(last) {
			last = at
		}
	}
	return last
}

func (s *State) normalize() {
	fresh := newState()
	if s.Events == nil {
		s.Events = fresh.Events
	}
	if s.Seen == nil {
		s.Seen = fresh.Seen
	}
	if s.Initialized == nil {
		s.Initialized = fresh.Initialized
	}
	if s.Last == nil {
		s.Last = fresh.Last
	}
	if s.Pending == nil {
		s.Pending = fresh.Pending
	}
	s.Schema = fresh.Schema
	for id, event := range s.Events {
		previous := event.fingerprint()
		event.Date, event.Expiry, event.ScheduledAt = event.Date.UTC(), event.Expiry.UTC(), event.ScheduledAt.UTC()
		s.Events[id] = event
		if s.Seen[id] == previous {
			s.Seen[id] = event.fingerprint()
		}
	}
	for name, at := range s.Last {
		s.Last[name] = at.UTC()
	}
}

func (s *State) retainHistory(days int, now time.Time) {
	if days == 0 {
		return
	}
	cutoff := now.AddDate(0, 0, -days)
	for id, event := range s.Events {
		if !event.Date.IsZero() && event.Date.Before(cutoff) && !event.Expiry.After(now) && id != s.Schedule {
			delete(s.Events, id)
		}
	}
	for id, value := range s.Seen {
		if value == "sent" && strings.HasPrefix(id, "expiry:") && len(id) >= len("2006-01-02T15:04:05Z") {
			at, err := time.Parse(time.RFC3339, id[len(id)-len("2006-01-02T15:04:05Z"):])
			if err == nil && at.Before(cutoff) {
				delete(s.Seen, id)
			}
		}
	}
}
