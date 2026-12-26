//go:build !android

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func testStore(t *testing.T) *localStore {
	t.Helper()
	dir := t.TempDir()
	return &localStore{configPath: filepath.Join(dir, "config.json"), statePath: filepath.Join(dir, "state.json")}
}

func TestStateRecoveryPreservesHistory(t *testing.T) {
	store := testStore(t)
	legacy := []byte(`{"Events":{"reset":{"ID":"reset","Date":"2026-12-02T14:00:00-06:00"}},"Seen":{"reset":"fingerprint"}}`)
	if err := os.WriteFile(store.statePath, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	state, issue, err := store.readState()
	if err != nil || issue != "" || state.Schema != 1 || state.Events["reset"].Date.Location() != time.UTC {
		t.Fatal(state, issue, err)
	}
	if err := store.writeState(state); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.statePath, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	recovered, issue, err := store.readState()
	if err != nil || issue == "" || recovered.Seen["reset"] != "fingerprint" || len(recovered.Events) != 1 {
		t.Fatal(recovered, issue, err)
	}
	quarantine, err := filepath.Glob(store.statePath + ".corrupt-*")
	if err != nil || len(quarantine) != 1 {
		t.Fatal(quarantine, err)
	}
	if err := os.WriteFile(store.statePath, []byte(`{"Schema":999}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.readState(); err != errFutureSchema {
		t.Fatal(err)
	}
}

func TestConfigRecoveryAndQuietHours(t *testing.T) {
	store := testStore(t)
	if err := os.WriteFile(store.configPath, []byte(`{"Interval":1,"Topic":"private-test","Push":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, _, issue, err := store.load()
	if err != nil || issue == "" || cfg.Push || cfg.Interval != defaultInterval || strings.Contains(issue, "private-test") {
		t.Fatal(issue, err)
	}
	cfg.QuietStart, cfg.QuietEnd = "22:00", "06:30"
	if err := validateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.quiet(time.Date(2026, 12, 2, 23, 0, 0, 0, time.Local)) ||
		!cfg.quiet(time.Date(2026, 12, 3, 4, 0, 0, 0, time.Local)) ||
		cfg.quiet(time.Date(2026, 12, 3, 6, 30, 0, 0, time.Local)) {
		t.Fatal("incorrect overnight quiet hours")
	}
}

func TestAuthenticatedMobileAndRetryClassification(t *testing.T) {
	dir := t.TempDir()
	token := filepath.Join(dir, "test-token")
	if err := os.WriteFile(token, []byte("test-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing authentication")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil ||
			body["priority"] != float64(2) || body["topic"] != "private-test" {
			t.Error("wrong payload")
		}
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "test-token private-test")
	}))
	defer server.Close()
	cfg := defaults()
	cfg.Server, cfg.Topic, cfg.TokenFile, cfg.Priority = server.URL, "private-test", token, 2
	err := publishMobile(t.Context(), server.Client(), cfg, "Title", "Body", "https://example.org/")
	failure, ok := err.(pushFailure)
	if !ok || !failure.retry || time.Until(failure.retryAt) < time.Minute || err.Error() != "ntfy HTTP 429" {
		t.Fatal(err)
	}
	if err := os.Chmod(token, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := protectedToken(token); err == nil {
		t.Fatal("public token file accepted")
	}
}

func TestMobileQueueInFlightRecoveryAndDestination(t *testing.T) {
	store := testStore(t)
	cfg := defaults()
	cfg.Push = true
	if err := store.writeConfig(cfg); err != nil {
		t.Fatal(err)
	}
	state := newState()
	now := time.Now().UTC()
	state.Pending["in-flight"] = mobileDelivery{InFlight: true, Added: now, Next: now, Destination: retryEnrollment(cfg)}
	state.Pending["ready"] = mobileDelivery{Added: now, Next: now, Destination: retryEnrollment(cfg)}
	if err := store.writeState(state); err != nil {
		t.Fatal(err)
	}
	s, err := newService(store)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.state.Pending) != 1 || s.mobileLog != "Previous delivery unconfirmed" {
		t.Fatal("in-flight delivery was replayed")
	}
	id, job, _ := s.takeMobile(now)
	if id != "ready" || !job.InFlight {
		t.Fatal("queue failed to mark in-flight")
	}
	cfg.Topic = "other-topic"
	if err := s.setConfig(cfg); err != nil || len(s.state.Pending) != 0 {
		t.Fatal("changing destination must clear queue", err)
	}
}

func TestStatusRoutesAndConfigurationValidation(t *testing.T) {
	s, err := newService(testStore(t))
	if err != nil {
		t.Fatal(err)
	}
	h := serviceRoutes(s, false, nil)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	if w := call(http.MethodPut, "/configuration", `{"Interval":10}`); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code)
	}
	if w := call(http.MethodPut, "/configuration", `{"Interval":300} {}`); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code)
	}
	if w := call(http.MethodPost, "/pause", ""); w.Code != http.StatusNoContent {
		t.Fatal(w.Code)
	}
	if w := call(http.MethodGet, "/snapshot", ""); !strings.Contains(w.Body.String(), `"Paused":true`) ||
		strings.Contains(w.Body.String(), s.cfg.Topic) {
		t.Fatal("redacted snapshot did not reflect paused state")
	}
	if w := call(http.MethodPost, "/handoff", ""); w.Code != http.StatusBadRequest {
		t.Fatal("headless monitor allowed handoff")
	}
}

func TestSingleMonitorAndPrivateIPC(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", "")
	dirs, err := appDirectories()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{dirs.Config, dirs.State} {
		if err := prepareDir(dir); err != nil {
			t.Fatal(err)
		}
	}
	lockPath := filepath.Join(dirs.State, "monitor.lock")
	// Release the first monitor without making any real network requests.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	instance, err := launchService(ctx, dirs, false)
	if err != nil {
		t.Fatal(err)
	}
	instance.stop()
	mode, err := os.Stat(lockPath)
	if err != nil || mode.Mode().Perm() != 0600 {
		t.Fatal("monitor lock is not private", err)
	}
	held, err := privateOpen(lockPath, syscall.O_RDWR)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := launchService(t.Context(), dirs, true); err != errMonitorOwned {
		t.Fatal("second monitor acquired the state lock", err)
	}
	// A peer connection cannot bypass the endpoint directory permissions check.
	if err := os.Chmod(dirs.State, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := connectService(dirs).snapshot(); err != errServiceOffline {
		t.Fatal(err)
	}
}

func TestReminderDeadlineIndependentOfPollInterval(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	s, err := newService(testStore(t))
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.Interval = 86400
	s.next = now.Add(pollInterval(s.cfg))
	event := Event{ID: "banked", Kind: "Banked reset", Expiry: now.Add(25*time.Hour + time.Minute)}
	s.state.Events[event.ID] = event
	want := now.Add(time.Hour + time.Minute)
	at, sync, reminder := s.nextAction(now)
	if at != want || reminder != want || sync != s.next {
		t.Fatal(at, sync, reminder)
	}
	if alerts := s.state.reminders(s.cfg, want); len(alerts) != 1 {
		t.Fatal("missing 24-hour alert")
	}
	at, _, _ = s.nextAction(want)
	if at != s.next {
		t.Fatal("next alert precedes the synchronization time", at)
	}
	if alerts := s.state.reminders(s.cfg, now.Add(24*time.Hour+time.Minute)); len(alerts) != 1 {
		t.Fatal("missing 1-hour alert")
	}
	s.cfg.ReminderHours = append(s.cfg.ReminderHours, 6)
	if alerts := s.state.reminders(s.cfg, now.Add(24*time.Hour+time.Minute)); len(alerts) != 0 {
		t.Fatal("expired reminder threshold replayed")
	}
}

func TestVisibleRetentionPreservesDedup(t *testing.T) {
	store := testStore(t)
	s, err := newService(store)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	event := Event{Feed: "Codex", ID: "old-reset", Kind: "Usage reset", Date: now.AddDate(0, 0, -10)}
	result := FeedResult{Name: "Codex", Events: []Event{event}}
	s.state.apply(result, s.cfg, now)
	s.cfg.RetentionDays = 1
	s.retention(now)
	if len(s.state.Events) != 0 || s.state.Seen[event.ID] == "" {
		t.Fatal("retention should retain identity after removing visible history")
	}
	s.cfg.RetentionDays = 0
	if alerts := s.state.apply(result, s.cfg, now); len(alerts) != 0 || len(s.state.Events) != 1 {
		t.Fatal("old event replayed after broadening retention")
	}
}
