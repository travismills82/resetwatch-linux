//go:build linux && !headless && (amd64 || arm64)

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
