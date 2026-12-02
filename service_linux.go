package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type SourceStatus struct {
	State                string
	LastSuccess, RetryAt time.Time
}

type Snapshot struct {
	Events                           []Event
	Sources                          map[string]SourceStatus
	LastSuccess, NextSync            time.Time
	Busy, Paused                     bool
	DesktopEnabled, MobileConfigured bool
	DesktopDelivery, MobileDelivery  string
	Storage, ActiveSchedule          string
}

type desktopOperations struct {
	Snapshot   func() (Snapshot, error)
	Refresh    func() error
	Config     func() (Config, error)
	SaveConfig func(Config) error
	Pause      func(bool) error
	Test       func() error
}

type service struct {
	mu         sync.Mutex
	cfg        Config
	state      State
	store      *localStore
	monitor    monitor
	source     map[string]SourceStatus
	next       time.Time
	lastStart  time.Time
	busy       bool
	storage    string
	desktopLog string
	mobileLog  string
	refresh    chan struct{}
	wake       chan struct{}
	desktop    desktopNotifier
}

func newService(store *localStore) (*service, error) {
	cfg, state, issue, err := store.load()
	if err != nil {
		return nil, err
	}
	s := &service{
		cfg: cfg, state: state, store: store, storage: issue, monitor: newMonitor(),
		source: make(map[string]SourceStatus), next: time.Now().UTC(),
		refresh: make(chan struct{}, 1), wake: make(chan struct{}, 1),
	}
	for _, name := range []string{"Codex", "Claude", "Schedule", "OpenAI news", "Anthropic news"} {
		s.source[name] = SourceStatus{State: "Waiting", LastSuccess: state.Last[name]}
	}
	for id, pending := range s.state.Pending {
		if pending.InFlight {
			delete(s.state.Pending, id)
			s.mobileLog = "Previous delivery unconfirmed"
		}
	}
	if err := store.writeState(s.state); err != nil {
		return nil, err
	}
	return s, nil
}

func notifyLoop(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (s *service) requestRefresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Coalesce repeated clicks and enforce a small lower bound across clients.
	if !s.busy && time.Since(s.lastStart) >= 15*time.Second {
		notifyLoop(s.refresh)
	}
}

func (s *service) snapshot(includeHistory bool) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	sources := make(map[string]SourceStatus, len(s.source))
	for key, value := range s.source {
		sources[key] = value
	}
	if !s.cfg.News {
		for _, name := range []string{"OpenAI news", "Anthropic news"} {
			sources[name] = SourceStatus{State: "Disabled", LastSuccess: s.state.Last[name]}
		}
	}
	var events []Event
	if includeHistory {
		events = historyEvents(s.state)
	}
	return Snapshot{
		Events: events, Sources: sources, ActiveSchedule: s.state.Schedule,
		LastSuccess: latestSuccess(s.state), NextSync: s.next, Busy: s.busy, Paused: s.cfg.Paused,
		DesktopEnabled: s.cfg.Desktop, MobileConfigured: s.cfg.Push,
		DesktopDelivery: s.desktopLog, MobileDelivery: s.mobileLog, Storage: s.storage,
	}
}

func (s *service) config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *service) setConfig(cfg Config) error {
	if err := validateConfig(cfg); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setConfigLocked(cfg, true)
}

func (s *service) setConfigLocked(cfg Config, persist bool) error {
	old := s.cfg
	if persist {
		if err := s.store.writeConfig(cfg); err != nil {
			return errors.New("could not save configuration")
		}
	}
	if old.Interval != cfg.Interval && !s.lastStart.IsZero() {
		s.next = s.lastStart.Add(pollInterval(cfg))
	}
	s.cfg = cfg
	// An alert queued for one destination must never be delivered to another.
	if !cfg.Push || old.Server != cfg.Server || old.Topic != cfg.Topic || old.TokenFile != cfg.TokenFile {
		clear(s.state.Pending)
		if err := s.store.writeState(s.state); err != nil {
			s.storage = "Could not save notification queue"
			return errors.New("settings saved; could not save notification queue")
		}
	}
	s.storage = ""
	notifyLoop(s.wake)
	return nil
}

func (s *service) setPause(paused bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.cfg
	cfg.Paused = paused
	return s.setConfigLocked(cfg, true)
}

func (s *service) reload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.store.readConfig()
	if err != nil {
		s.storage = readIssue("Configuration")
		return
	}
	_ = s.setConfigLocked(cfg, false)
}

func (s *service) sendDesktop(ctx context.Context, cfg Config, event Event) error {
	err := s.desktop.send(ctx, cfg, event)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.desktopLog = "Delivered"
	if err != nil {
		s.desktopLog = err.Error()
	}
	return err
}

func (s *service) test(ctx context.Context, channel string) error {
	cfg := s.config()
	event := Event{Provider: "ResetWatch", Kind: "Test notification", Text: "This is a ResetWatch notification test."}
	var issues []string
	if channel == "desktop" || channel == "" && cfg.Desktop {
		if err := s.sendDesktop(ctx, cfg, event); err != nil {
			issues = append(issues, err.Error())
		}
	}
	if channel == "mobile" && !cfg.Push {
		return errors.New("mobile notifications are disabled")
	}
	if (channel == "" || channel == "mobile") && cfg.Push {
		err := publishMobile(ctx, mobileClient, cfg, event.title(), event.Text, "")
		s.mu.Lock()
		s.mobileLog = "Test notification accepted"
		if err != nil {
			s.mobileLog = err.Error()
			issues = append(issues, err.Error())
		}
		s.mu.Unlock()
	}
	if channel == "" && !cfg.Desktop && !cfg.Push {
		return errors.New("enable a notification channel first")
	}
	if len(issues) != 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func retryEnrollment(cfg Config) string {
	return digest(cfg.Server + "\n" + cfg.Topic + "\n" + cfg.TokenFile)
}

func (s *service) synchronize(ctx context.Context) {
	s.mu.Lock()
	start := time.Now().UTC()
	cfg := s.cfg
	s.busy, s.lastStart, s.next = true, start, start.Add(pollInterval(cfg))
	// The poller reads only initialization and last-success maps; these are
	// mutated by this loop alone.
	state := s.state
	s.mu.Unlock()
	results := s.monitor.poll(ctx, cfg, state, start)
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	desktopAvailable := notificationAvailable(probe)
	cancel()
	now := time.Now().UTC()
	s.mu.Lock()
	if ctx.Err() != nil {
		s.busy = false
		s.mu.Unlock()
		return
	}
	cfg = s.cfg
	if !desktopAvailable {
		s.desktopLog = "Desktop notification service is unavailable"
	} else if s.desktopLog == "Desktop notification service is unavailable" {
		s.desktopLog = ""
	}
	var failures []Event
	for _, result := range results {
		prev := s.source[result.Name]
		status := SourceStatus{State: "Online", LastSuccess: now, RetryAt: result.RetryAt}
		if result.Err != nil {
			status.State, status.LastSuccess = result.Err.Error(), state.Last[result.Name]
			if cfg.SourceFailures && (prev.State == "Online" || prev.State == "Waiting") {
				failures = append(failures, Event{
					ID: "source:" + result.Name + ":" + now.Format(time.RFC3339Nano), Provider: result.Name,
					Kind: "Source failure", Text: status.State, Date: now,
				})
			}
		}
		s.source[result.Name] = status
	}
	alerts := applyPoll(&s.state, cfg, results, now)
	alerts = append(alerts, failures...)
	s.retention(now)
	desktop := s.saveAlertsLocked(cfg, alerts, now)
	s.busy = false
	s.mu.Unlock()
	if desktop != nil {
		_ = s.sendDesktop(ctx, cfg, *desktop)
	}
}

func (s *service) saveAlertsLocked(cfg Config, alerts []Event, now time.Time) *Event {
	if cfg.Paused || cfg.quiet(now) {
		alerts = nil
	}
	for _, event := range alerts {
		if event.Kind == "Banked expiry reminder" || event.Kind == "Source failure" {
			s.state.Events[event.ID] = event
		}
	}
	if cfg.Push {
		for _, event := range alerts {
			if len(s.state.Pending) >= 1000 {
				s.mobileLog = "Notification queue is full"
				break
			}
			key := digest(event.ID + event.fingerprint())
			s.state.Pending[key] = mobileDelivery{Event: event, Added: now, Next: now, Destination: retryEnrollment(cfg)}
		}
	}
	if err := s.store.writeState(s.state); err != nil {
		s.storage = "Could not save monitoring history"
		return nil
	}
	if s.storage == "Could not save monitoring history" {
		s.storage = ""
	}
	if cfg.Desktop && len(alerts) != 0 {
		// Windows uses the same summary when several records arrive together.
		first := alerts[0]
		if len(alerts) > 1 {
			last := alerts[len(alerts)-1]
			first = Event{Provider: "ResetWatch", Kind: fmt.Sprintf("%d new or updated events", len(alerts)),
				Text: last.title() + ": " + last.Text, URL: last.URL}
		}
		return &first
	}
	return nil
}

func (s *service) runReminders(ctx context.Context, now time.Time) {
	s.mu.Lock()
	cfg := s.cfg
	desktop := s.saveAlertsLocked(cfg, s.state.reminders(cfg, now), now)
	s.mu.Unlock()
	if desktop != nil {
		_ = s.sendDesktop(ctx, cfg, *desktop)
	}
}

func (s *service) retention(now time.Time) {
	if s.cfg.RetentionDays == 0 {
		return
	}
	cutoff := now.AddDate(0, 0, -s.cfg.RetentionDays)
	for id, event := range s.state.Events {
		if !event.Date.IsZero() && event.Date.Before(cutoff) && !event.Expiry.After(now) && id != s.state.Schedule {
			delete(s.state.Events, id)
		}
	}
	for id, value := range s.state.Seen {
		if value == "sent" && strings.HasPrefix(id, "expiry:") && len(id) >= len("2006-01-02T15:04:05Z") {
			at, err := time.Parse(time.RFC3339, id[len(id)-len("2006-01-02T15:04:05Z"):])
			if err == nil && at.Before(cutoff) {
				delete(s.state.Seen, id)
			}
		}
	}
}

func (s *service) takeMobile(now time.Time) (string, mobileDelivery, Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.cfg
	var choices []string
	for id, job := range s.state.Pending {
		if now.Sub(job.Added) > 24*time.Hour || job.Destination != retryEnrollment(cfg) || !cfg.Push {
			delete(s.state.Pending, id)
			continue
		}
		if !job.Next.After(now) {
			choices = append(choices, id)
		}
	}
	if !cfg.Push || cfg.Paused || cfg.quiet(now) || len(choices) == 0 {
		return "", mobileDelivery{}, cfg
	}
	sort.Slice(choices, func(i, j int) bool {
		a, b := s.state.Pending[choices[i]], s.state.Pending[choices[j]]
		if a.Next.Equal(b.Next) {
			return choices[i] < choices[j]
		}
		return a.Next.Before(b.Next)
	})
	id := choices[0]
	job := s.state.Pending[id]
	job.InFlight = true
	s.state.Pending[id] = job
	if err := s.store.writeState(s.state); err != nil {
		job.InFlight = false
		job.Next = now.Add(time.Minute)
		s.state.Pending[id] = job
		s.storage = "Could not save notification queue"
		return "", mobileDelivery{}, cfg
	}
	return id, job, cfg
}

func (s *service) deliverMobile(ctx context.Context, id string, job mobileDelivery, cfg Config) {
	err := publishMobile(ctx, mobileClient, cfg, job.Event.title(), job.Event.Text, job.Event.URL)
	s.mu.Lock()
	defer s.mu.Unlock()
	if live, ok := s.state.Pending[id]; !ok || live != job {
		return
	}
	delete(s.state.Pending, id)
	s.mobileLog = "Accepted by ntfy"
	if err != nil {
		s.mobileLog = err.Error()
		var failure pushFailure
		if errors.As(err, &failure) && failure.retry && job.Attempts < 4 {
			job.Attempts++
			job.Next = time.Now().UTC().Add(time.Duration(1<<job.Attempts) * 15 * time.Second)
			if failure.retryAt.After(job.Next) {
				job.Next = failure.retryAt
			}
			job.InFlight = false
			s.state.Pending[id] = job
			s.mobileLog += " (retry scheduled)"
		}
	}
	if writeErr := s.store.writeState(s.state); writeErr != nil {
		s.storage = "Could not save notification queue"
	}
}

func (s *service) nextAction(now time.Time) (at, nextSync, nextReminder time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, nextSync = s.next, s.next
	cfg := s.cfg
	if cfg.Paused || (!cfg.Desktop && !cfg.Push) {
		return at, nextSync, nextReminder
	}
	quietEnd := cfg.quietEndAfter(now)
	if cfg.Push {
		for _, job := range s.state.Pending {
			due := job.Next
			if quietEnd.After(due) {
				due = quietEnd
			}
			if due.Before(at) {
				at = due
			}
		}
	}
	for _, event := range s.state.Events {
		if !canRemind(cfg, event, now) {
			continue
		}
		for _, hours := range cfg.ReminderHours {
			if _, done := s.state.Seen[reminderID(event, hours)]; done {
				continue
			}
			due := event.Expiry.Add(-time.Duration(hours) * time.Hour)
			if quietEnd.After(due) {
				due = quietEnd
			}
			if due.Before(event.Expiry) && (nextReminder.IsZero() || due.Before(nextReminder)) {
				nextReminder = due
			}
		}
	}
	if !nextReminder.IsZero() && nextReminder.Before(at) {
		at = nextReminder
	}
	return at, nextSync, nextReminder
}

func (s *service) run(ctx context.Context) {
	defer s.desktop.close()
	go watchResume(ctx, func() { notifyLoop(s.wake) })
	for ctx.Err() == nil {
		now := time.Now().UTC()
		at, next, reminder := s.nextAction(now)
		if !now.Before(next) {
			s.synchronize(ctx)
			continue
		}
		if !reminder.IsZero() && !now.Before(reminder) {
			s.runReminders(ctx, now)
			continue
		}
		if id, job, cfg := s.takeMobile(now); id != "" {
			s.deliverMobile(ctx, id, job, cfg)
			continue
		}
		// takeMobile can postpone delivery if persistence is unavailable.
		at, _, _ = s.nextAction(now)
		timer := time.NewTimer(max(10*time.Millisecond, time.Until(at)))
		select {
		case <-ctx.Done():
		case <-timer.C:
		case <-s.wake:
		case <-s.refresh:
			s.synchronize(ctx)
		}
		timer.Stop()
	}
}

func serviceLog(message string) {
	fmt.Fprintln(os.Stderr, "ResetWatch:", message)
}
