package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

var version = "1.1.0"

const defaultInterval = 300

type Config struct {
	location                                             *time.Location // Optional local clock for hosts such as Android where Go defaults to UTC.
	Interval                                             int
	Desktop, Push, News, Regular, Banked, Other, Startup bool
	Server, Topic                                        string
	Paused, MinimizeToTray, SourceFailures, Sound        bool
	QuietStart, QuietEnd, SoundName, TokenFile, Theme    string
	Urgency, Priority, RetentionDays                     int
	ReminderHours                                        []int
	Providers                                            map[string]bool
}

func defaults() Config {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return Config{Interval: defaultInterval, Urgency: 1, Priority: 4, ReminderHours: []int{1, 24}, Desktop: true, News: true, Regular: true, Banked: true, Other: true, Server: "https://ntfy.sh", Topic: "resetwatch-" + hex.EncodeToString(b)}
}

type Event struct {
	ID, Feed, Provider, Kind, Text, Scope, URL string
	Date, Expiry, ScheduledAt                  time.Time
	TimingVerified, Unverified                 bool
}
type State struct {
	Schema      int
	Checkpoint  *pollCheckpoint `json:",omitempty"`
	Pending     map[string]mobileDelivery
	Events      map[string]Event
	Seen        map[string]string
	Initialized map[string]bool
	Last        map[string]time.Time
	Schedule    string
}

func newState() State {
	return State{
		Schema: 1, Events: map[string]Event{}, Seen: map[string]string{},
		Initialized: map[string]bool{}, Last: map[string]time.Time{}, Pending: map[string]mobileDelivery{},
	}
}
func dataDir() string {
	p := os.Getenv("LOCALAPPDATA")
	if p == "" {
		p, _ = os.UserConfigDir()
	}
	return filepath.Join(p, "ResetWatch")
}
func load(name string, v any) {
	b, e := os.ReadFile(filepath.Join(dataDir(), name))
	if e == nil {
		_ = json.Unmarshal(b, v)
	}
}
func save(name string, v any) error {
	p := dataDir()
	if e := os.MkdirAll(p, 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	tmp := filepath.Join(p, name+".tmp")
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, filepath.Join(p, name))
}
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func (e Event) fingerprint() string {
	payload := e.Kind + "\n" + e.Text + "\n" + e.Scope + "\n" + e.Expiry.String()
	if !e.ScheduledAt.IsZero() {
		payload += "\n" + e.ScheduledAt.UTC().Format(time.RFC3339Nano)
	}
	return digest(payload)
}
func (e Event) title() string {
	title := e.Provider + " - " + e.Kind
	if e.Unverified {
		title += " (unverified)"
	}
	return title
}
func (e Event) enabled(c Config) bool {
	if on, ok := c.Providers[e.Provider]; ok && !on {
		return false
	}
	switch e.Kind {
	case "Usage reset":
		return c.Regular
	case "Banked reset", "Banked expiry reminder":
		return c.Banked
	case "Company news", "Model release":
		return c.News
	default:
		return c.Other
	}
}

// Upgrade saved news from v1.0/v1.0.1 without replaying already seen articles.
// Keep the canonical record if it exists; otherwise migrate a cached record.
func (s *State) migrateNews(feed string) {
	for id, e := range s.Events {
		if !isNews(e) || e.Feed != feed || !validURL(e.URL) {
			continue
		}
		canonical := newsID(e.Feed, e.URL)
		if id == canonical {
			continue
		}
		e.ID = canonical
		if existing, ok := s.Events[canonical]; !ok || existing.Date.Before(e.Date) {
			s.Events[canonical] = e
		}
		s.Seen[canonical] = s.Events[canonical].fingerprint()
		delete(s.Events, id)
		delete(s.Seen, id)
	}
}

func (s *State) apply(r FeedResult, c Config, now time.Time) []Event {
	if r.Err != nil {
		return nil
	}
	alerts := []Event{}
	s.Last[r.Name] = now.UTC()
	if r.Unchanged {
		return nil
	}
	// Migrate only the relevant feed, and process each identity once per poll.
	for _, e := range r.Events {
		if isNews(e) {
			s.migrateNews(r.Name)
			break
		}
	}
	processed := make(map[string]bool, len(r.Events))
	for _, e := range r.Events {
		if isNews(e) && validURL(e.URL) {
			e.ID = newsID(e.Feed, e.URL)
		}
		if c.RetentionDays > 0 && e.Feed != "Schedule" && !e.Date.IsZero() &&
			e.Date.Before(now.AddDate(0, 0, -c.RetentionDays)) && !e.Expiry.After(now) {
			continue
		}
		if processed[e.ID] {
			continue
		}
		processed[e.ID] = true
		old, exists := s.Seen[e.ID]
		e.Date, e.Expiry, e.ScheduledAt = e.Date.UTC(), e.Expiry.UTC(), e.ScheduledAt.UTC()
		if e.Date.IsZero() && e.Feed == "Schedule" {
			e.Date = now.UTC()
		}
		fp := e.fingerprint()
		// Headline edits are not new articles. Reset and schedule edits still
		// matter, for example when a banked reset expiry changes.
		changed := !exists || (!isNews(e) && old != fp)
		if s.Initialized[r.Name] && changed && e.Kind != "Reset forecast" && e.enabled(c) {
			alerts = append(alerts, e)
		}
		if e.Feed == "Schedule" && exists {
			e.Date = s.Events[e.ID].Date
			if e.Date.IsZero() {
				e.Date = now
			}
		}
		s.Seen[e.ID] = fp
		s.Events[e.ID] = e
	}
	if r.Name == "Schedule" {
		s.Schedule = ""
		if len(r.Events) > 0 {
			s.Schedule = r.Events[0].ID
		}
	}
	s.Initialized[r.Name] = true
	return alerts
}
func reminderID(event Event, hours int) string {
	return fmt.Sprintf("expiry:%s:%d:%s", event.ID, hours, event.Expiry.UTC().Format(time.RFC3339))
}

func canRemind(cfg Config, event Event, now time.Time) bool {
	return event.Kind == "Banked reset" && !event.Unverified && event.enabled(cfg) && event.Expiry.After(now)
}

func (s *State) reminders(c Config, now time.Time) []Event {
	if !c.Banked || c.Paused || c.quiet(now) || len(c.ReminderHours) == 0 {
		return nil
	}
	hours := append([]int(nil), c.ReminderHours...)
	sort.Ints(hours)
	var out []Event
	for _, e := range s.Events {
		if !canRemind(c, e, now) {
			continue
		}
		for i, h := range hours {
			if e.Expiry.Sub(now) > time.Duration(h)*time.Hour {
				continue
			}
			id := reminderID(e, h)
			_, alreadySent := s.Seen[id]
			for _, passed := range hours[i:] {
				s.Seen[reminderID(e, passed)] = "sent"
			}
			if alreadySent {
				break
			}
			out = append(out, Event{
				ID: id, Provider: e.Provider, Kind: "Banked expiry reminder",
				Text: fmt.Sprintf("A publicly announced banked reset expires %s. Check whether you still have it.", c.localTime(e.Expiry).Format("2 Jan 15:04 MST")),
				URL:  e.URL, Date: now.UTC(), Expiry: e.Expiry,
			})
			break
		}
	}
	return out
}
