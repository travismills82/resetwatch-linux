//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestDesktopActiveSchedule(t *testing.T) {
	latest := Event{ID: "current", Kind: "Reset forecast", Unverified: true}
	history := Event{ID: "old", Kind: "Upcoming reset", TimingVerified: true, ScheduledAt: time.Now().Add(time.Hour)}
	window := desktopWindow{snapshot: Snapshot{Events: []Event{history, latest}, ActiveSchedule: latest.ID}}
	got, available := window.nextScheduled()
	if !available || got != latest {
		t.Fatalf("expected active forecast, got %v, %v", got, available)
	}
	window.snapshot.ActiveSchedule = ""
	if got, available := window.nextScheduled(); available || got.ID != "" {
		t.Fatalf("historic schedule escaped active selection: %v, %v", got, available)
	}
}

func TestDesktopTrayMenuLayout(t *testing.T) {
	menu := trayMenu{entries: []trayEntry{{"Open dashboard", func() {}}, {"Unavailable", nil}}}
	version, layout, err := menu.GetLayout(0, -1, nil)
	if err != nil || version != 1 || len(layout.Children) != 2 {
		t.Fatalf("unexpected tray menu root: %v, %v, %v", version, layout, err)
	}
	if sig := dbus.SignatureOf(layout).String(); sig != "(ia{sv}av)" {
		t.Fatalf("unexpected D-Bus menu signature %s", sig)
	}
	group, err := menu.GetGroupProperties([]int32{1, 2}, []string{"enabled"})
	if err != nil || len(group) != 2 || group[0].Properties["enabled"].Value() != true || group[1].Properties["enabled"].Value() != false {
		t.Fatalf("unexpected tray menu entry properties: %v, %v", group, err)
	}
}

func TestDesktopCountdown(t *testing.T) {
	if got := countdown(51*time.Hour + 48*time.Minute + 40*time.Second); got != "2d 03:48:40" {
		t.Fatalf("unexpected countdown %q", got)
	}
}

func TestResetTimeDisplayOnlyCountsDownVerifiedSchedule(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	event := Event{Kind: "Upcoming reset", ScheduledAt: now.Add(2*time.Hour + 30*time.Minute)}
	if value, note, accent := resetTimeDisplay(event, now); value == "02:30:00" || note != "Estimated tracker time" || accent != "warning" {
		t.Fatalf("estimate displayed as a confirmed countdown: %q, %q, %q", value, note, accent)
	}
	event.TimingVerified = true
	if value, _, accent := resetTimeDisplay(event, now); value != "02:30:00" || accent != "healthy" {
		t.Fatalf("verified reset missing countdown: %q, %q", value, accent)
	}
	event.Unverified = true
	if value, _, _ := resetTimeDisplay(event, now); value == "02:30:00" {
		t.Fatal("unverified tracker event received a countdown")
	}
}

func TestRecentAnnouncementAge(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for offset, want := range map[time.Duration]string{
		30 * time.Second: "Just now",
		time.Minute:      "1 minute ago",
		2 * time.Hour:    "2 hours ago",
		24 * time.Hour:   "1 day ago",
	} {
		if got := recentAnnouncementAge(now.Add(-offset), now); got != want {
			t.Fatalf("unexpected age for %s: got %q, want %q", offset, got, want)
		}
	}
}
