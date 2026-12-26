//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-gtk/gtk4"
)

type desktopCard struct {
	widget, caption, value, note gtk4.Widget
}

func newDesktopCard(title, icon, accent string) desktopCard {
	heading := uiLabel(title, "resetwatch-card-title")
	if icon != "" {
		mark := gtkUI.imageFromIconName(icon)
		gtkUI.cssClass(mark, accent)
		heading = uiBox(true, 7, mark, heading)
	}
	card := desktopCard{
		caption: uiLabel("", "resetwatch-caption", "resetwatch-muted"),
		value:   uiLabel("—", "resetwatch-key-value"),
		note:    uiLabel("", "resetwatch-caption", "resetwatch-muted"),
	}
	for _, line := range []gtk4.Widget{card.value, card.caption, card.note} {
		gtkUI.labelWrap(line, 1)
	}
	card.widget = uiBox(false, 4, heading, card.caption, card.value, card.note)
	gtkUI.cssClass(card.widget, "resetwatch-card")
	return card
}

func (card desktopCard) update(caption, value, note, accent string) {
	gtkUI.labelText(card.caption, caption)
	gtkUI.labelText(card.value, value)
	gtkUI.labelText(card.note, note)
	card.caption.SetVisible(caption != "")
	card.note.SetVisible(note != "")
	setWidgetClass(card.value, "resetwatch-healthy", accent == "healthy")
	setWidgetClass(card.value, "resetwatch-warning", accent == "warning")
}

func (d *desktopWindow) dashboard() gtk4.Widget {
	d.status = uiLabel("Connecting to the monitor…", "resetwatch-value")
	d.polling = uiLabel("", "resetwatch-caption", "resetwatch-muted")
	gtkUI.labelXalign(d.polling, 1)
	gtkUI.hexpand(d.polling, 1)
	d.syncTimes = uiLabel("", "resetwatch-caption", "resetwatch-muted")
	gtkUI.labelWrap(d.syncTimes, 1)
	monitor := uiBox(false, 4, uiBox(true, 8, d.status, d.polling), d.syncTimes)
	gtkUI.cssClass(monitor, "resetwatch-monitor")

	d.summary = [4]desktopCard{
		newDesktopCard("Codex", "utilities-terminal-symbolic", "resetwatch-codex"),
		newDesktopCard("Claude", "starred-symbolic", "resetwatch-claude"),
		newDesktopCard("Banked reset expirations", "", ""),
		newDesktopCard("Data sources", "", ""),
	}
	summaries := uiBox(false, 8)
	gtkUI.cssClass(summaries, "resetwatch-summary")
	for i := 0; i < len(d.summary); i += 2 {
		row := uiBox(true, 8, d.summary[i].widget, d.summary[i+1].widget)
		gtkUI.homogeneous(row, 1)
		summaries.Append(row)
	}

	recentTitle := uiLabel("Recent announcements", "resetwatch-section")
	gtkUI.hexpand(recentTitle, 1)
	history := uiButton("View history", func() { d.show("history") })
	gtkUI.cssClass(history, "flat")
	recentHeading := uiBox(true, 8, recentTitle, history)
	d.recent = newDesktopRecent(d.openRecentEvent)

	credits := uiBox(true, 2,
		uiLabel("Reset tracker data", "resetwatch-caption", "resetwatch-muted"),
		gtkUI.linkNew(codexSite, "Codex Resets"),
		gtkUI.linkNew(claudeSite, "Claude Resets"),
	)
	content := uiBox(false, 9, monitor, summaries, recentHeading, d.recent.widget, credits)
	gtkUI.cssClass(content, "resetwatch-dashboard")
	scroll := uiScroll(content)
	gtkUI.vexpand(scroll, 1)

	d.mobile = uiLabel("Mobile notifications", "resetwatch-caption")
	d.desktopAlerts = uiLabel("Desktop notifications", "resetwatch-caption", "resetwatch-muted")
	phone := gtkUI.imageFromIconName("phone-symbolic")
	gtkUI.cssClass(phone, "resetwatch-indicator")
	alerts := uiBox(true, 6, phone, d.mobile)
	gtkUI.valign(phone, 3)
	d.refresh = uiButton("Refresh", d.requestRefresh)
	d.pause = uiButton("Pause alerts", func() { d.requestPause(!d.snapshot.Paused) })
	for _, button := range []gtk4.Widget{d.refresh, d.pause} {
		gtkUI.cssClass(button, "flat")
	}
	settings := uiButton("Settings", d.showSettings)
	gtkUI.cssClass(settings, "flat")
	spacer := uiBox(true, 0)
	gtkUI.hexpand(spacer, 1)
	actions := uiBox(true, 5, alerts, spacer, d.pause, settings, d.refresh)
	d.flash = uiLabel("", "resetwatch-caption")
	gtkUI.labelWrap(d.flash, 1)
	d.flash.SetVisible(false)
	footer := uiBox(false, 3, d.flash, actions, d.desktopAlerts)
	gtkUI.cssClass(footer, "resetwatch-footer")
	d.renderPollingInterval()
	return uiBox(false, 0, scroll, footer)
}

func (d *desktopWindow) openRecentEvent(event Event) {
	d.displayFilter("All providers", "All events")
	for i, match := range d.filtered {
		if match.ID == event.ID {
			d.history.SetSelected(i)
			d.renderDetail(i)
			return
		}
	}
}

func (d *desktopWindow) renderPollingInterval() {
	seconds := d.pollSeconds
	if seconds <= 0 {
		seconds = defaultInterval
	}
	var interval string
	switch {
	case seconds%3600 == 0:
		interval = fmt.Sprintf("%d hr", seconds/3600)
	case seconds%60 == 0:
		interval = fmt.Sprintf("%d min", seconds/60)
	default:
		interval = fmt.Sprintf("%d sec", seconds)
	}
	gtkUI.labelText(d.polling, "Polling every "+interval)
}

func (d *desktopWindow) renderSummary() {
	now := time.Now()
	var latest [2][2]Event
	var upcoming int
	d.nearestExpiry = Event{}
	for _, event := range d.snapshot.Events {
		switch event.Kind {
		case "Usage reset":
			if provider := slices.Index(dashboardProviders[1:3], event.Provider); provider >= 0 && latest[provider][0].ID == "" {
				latest[provider][0] = event
			}
		case "Banked reset":
			if provider := slices.Index(dashboardProviders[1:3], event.Provider); provider >= 0 && latest[provider][1].ID == "" {
				latest[provider][1] = event
			}
			if !event.Unverified && event.Expiry.After(now) {
				upcoming++
				if d.nearestExpiry.Expiry.IsZero() || event.Expiry.Before(d.nearestExpiry.Expiry) {
					d.nearestExpiry = event
				}
			}
		}
	}
	d.latestResets = latest
	d.nextReset, _ = d.nextScheduled()
	for i := range d.latestResets {
		d.renderProvider(i, now)
	}
	banked := d.summary[2]
	switch {
	case d.snapshot.LastSuccess.IsZero():
		banked.update("", "—", "Waiting for synchronization", "")
	case upcoming == 0:
		banked.update("", "0", "No verified upcoming expirations", "")
	default:
		banked.update("", fmt.Sprint(upcoming), "Upcoming expirations", "healthy")
		d.renderExpiry(now)
	}
	d.renderSourceHealth()
	d.recent.render(d.snapshot.Events, now)
	d.renderAlerts()
}

func (d *desktopWindow) renderProvider(index int, now time.Time) {
	card := d.summary[index]
	provider := dashboardProviders[index+1]
	caption, value, accent := "Next publicly announced reset", "No time announced", ""
	if d.snapshot.LastSuccess.IsZero() {
		value = "Waiting for sync"
	}
	event := d.nextReset
	note := ""
	if event.ID != "" && event.Provider == provider {
		value, note, accent = resetTimeDisplay(event, now)
	}

	usage, banked := d.latestResets[index][0], d.latestResets[index][1]
	lastSeen := ""
	if usage.ID != "" {
		lastSeen = "Last reset " + dashboardTime(usage.Date)
		if usage.Unverified {
			lastSeen += " (reported)"
		}
	}
	bankedText := ""
	switch {
	case banked.ID == "":
	case banked.Expiry.After(now) && !banked.Unverified:
		bankedText = "Banked expires in " + countdown(banked.Expiry.Sub(now).Round(time.Second))
	case banked.Expiry.After(now):
		bankedText = "Reported banked expiry " + dashboardTime(banked.Expiry)
	case !banked.Expiry.IsZero():
		bankedText = "Banked expired " + dashboardTime(banked.Expiry)
	default:
		bankedText = "Banked announced " + dashboardTime(banked.Date)
	}
	if note == "" {
		if banked.Expiry.After(now) || lastSeen == "" {
			note = bankedText
		} else {
			note = lastSeen
		}
	}
	gtkUI.tooltip(card.widget, strings.TrimSpace(lastSeen+"\n"+bankedText))
	card.update(caption, value, note, accent)
}

func resetTimeDisplay(event Event, now time.Time) (value, note, accent string) {
	switch {
	case event.Kind == "Reset forecast":
		value, note, accent = "Tracker forecast", "Unverified timing", "warning"
		if !event.Expiry.IsZero() {
			if event.Expiry.After(now) {
				note = "Unverified • forecast expires " + dashboardTime(event.Expiry)
			} else {
				note = "Unverified • forecast elapsed " + dashboardTime(event.Expiry)
			}
		}
	case event.ScheduledAt.IsZero():
		value, note, accent = "Time unverified", "Public announcement available", "warning"
	case !event.TimingVerified || event.Unverified:
		value, note, accent = dashboardTime(event.ScheduledAt), "Estimated tracker time", "warning"
		if !event.ScheduledAt.After(now) {
			note = "Estimated time elapsed"
		}
	case !event.ScheduledAt.After(now):
		value, note = dashboardTime(event.ScheduledAt), "Announced time elapsed"
	default:
		value, note, accent = countdown(event.ScheduledAt.Sub(now).Round(time.Second)), "Announced for "+dashboardTime(event.ScheduledAt), "healthy"
	}
	return
}

func dashboardTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("Jan 02, 15:04 MST")
}

func (d *desktopWindow) renderExpiry(now time.Time) {
	e := d.nearestExpiry
	text := "Next expiry " + e.Provider + " • " + dashboardTime(e.Expiry)
	if e.Expiry.After(now) {
		text += " (" + countdown(e.Expiry.Sub(now).Round(time.Second)) + ")"
	}
	gtkUI.labelText(d.summary[2].note, text)
	d.summary[2].note.SetVisible(true)
}

func (d *desktopWindow) renderTimers(now time.Time) {
	for i, pair := range d.latestResets {
		if (d.nextReset.TimingVerified && d.nextReset.Provider == dashboardProviders[i+1]) ||
			(!pair[1].Unverified && pair[1].Expiry.After(now)) {
			d.renderProvider(i, now)
		}
	}
	if d.nearestExpiry.Expiry.After(now) {
		d.renderExpiry(now)
	}
}

func (d *desktopWindow) renderSourceHealth() {
	var keys []string
	for name := range d.snapshot.Sources {
		keys = append(keys, name)
	}
	slices.Sort(keys)
	var details []string
	online, enabled := 0, 0
	for _, name := range keys {
		state := d.snapshot.Sources[name].State
		details = append(details, name+": "+state)
		if state != "Disabled" {
			enabled++
		}
		if state == "Online" {
			online++
		}
	}

	status, note, value, accent := "Waiting for synchronization", "Checking public feeds", "—", ""
	switch {
	case d.lastDashboardError != "":
		status, note, accent = "Monitoring service unavailable", "Showing cached announcements", "warning"
	case d.snapshot.Busy:
		status = "Synchronizing…"
		if enabled > 0 {
			value = fmt.Sprintf("%d / %d", online, enabled)
		}
	case enabled > 0 && online == enabled:
		status, note, value, accent = "Monitoring active", "Sources operational", fmt.Sprintf("%d / %d", online, enabled), "healthy"
	case enabled > 0 && !d.snapshot.NextSync.IsZero():
		status, note, value, accent = "Some sources unavailable", "See source details", fmt.Sprintf("%d / %d", online, enabled), "warning"
	}
	gtkUI.labelText(d.status, "● "+status)
	setWidgetClass(d.status, "resetwatch-healthy", accent == "healthy")
	setWidgetClass(d.status, "resetwatch-warning", accent == "warning")
	sync := "Last sync " + dashboardTime(d.snapshot.LastSuccess) + "     Next sync " + dashboardTime(d.snapshot.NextSync)
	if d.snapshot.Storage != "" {
		sync += "     " + desktopText(d.snapshot.Storage)
	}
	gtkUI.labelText(d.syncTimes, sync)
	d.summary[3].update("", value, note, accent)
	gtkUI.tooltip(d.summary[3].widget, desktopText(strings.Join(details, "\n")))
	gtkUI.sensitive(d.refresh, boolGTK(!d.snapshot.Busy))
}

func (d *desktopWindow) renderAlerts() {
	mobile := deliveryText("Mobile notifications", d.snapshot.MobileConfigured, "")
	desktop := deliveryText("Desktop notifications", d.snapshot.DesktopEnabled, "")
	if d.snapshot.Paused {
		mobile = "Mobile alerts paused"
		desktop = "Desktop alerts paused"
		d.pause.SetLabel("Resume alerts")
	} else {
		d.pause.SetLabel("Pause alerts")
	}
	gtkUI.labelText(d.mobile, mobile)
	gtkUI.labelText(d.desktopAlerts, desktop)
	gtkUI.tooltip(d.mobile, desktopText(deliveryText("Mobile", d.snapshot.MobileConfigured, d.snapshot.MobileDelivery)))
	gtkUI.tooltip(d.desktopAlerts, desktopText(deliveryText("Desktop", d.snapshot.DesktopEnabled, d.snapshot.DesktopDelivery)))
	setWidgetClass(d.mobile, "resetwatch-healthy", d.snapshot.MobileConfigured && !d.snapshot.Paused)
}
