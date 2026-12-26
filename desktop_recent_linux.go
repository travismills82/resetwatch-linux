//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-gtk/gtk4"
)

type desktopRecent struct {
	widget, empty gtk4.Widget
	rows          [4]recentAnnouncementRow
}

type recentAnnouncementRow struct {
	button, icon, provider, headline, age gtk4.Widget
	event                                 Event
	accent, ageText                       string
}

func newDesktopRecent(open func(Event)) *desktopRecent {
	recent := &desktopRecent{
		widget: uiBox(false, 0),
		empty:  uiLabel("No recent announcements", "resetwatch-muted"),
	}
	gtkUI.cssClass(recent.widget, "resetwatch-recent")
	recent.widget.Append(recent.empty)
	for i := range recent.rows {
		row := &recent.rows[i]
		row.icon = gtkUI.imageFromIconName("preferences-system-notifications-symbolic")
		gtkUI.cssClass(row.icon, "resetwatch-recent-icon")
		gtkUI.valign(row.icon, 3)
		row.provider = uiLabel("", "resetwatch-value")
		row.headline = uiLabel("", "resetwatch-caption")
		gtkUI.labelEllipsize(row.provider, 3)
		gtkUI.labelEllipsize(row.headline, 3)
		description := uiBox(false, 3, row.provider, row.headline)
		gtkUI.hexpand(description, 1)
		row.age = uiLabel("", "resetwatch-caption", "resetwatch-recent-time")
		row.button = uiButton("", func() {
			if row.event.ID != "" {
				open(row.event)
			}
		})
		gtkUI.cssClass(row.button, "resetwatch-recent-row")
		row.button.SetButtonChild(uiBox(true, 10, row.icon, description, row.age))
		gtkUI.labelMnemonic(row.provider, row.button)
		gtkUI.labelMnemonic(row.headline, row.button)
		row.button.SetVisible(false)
		recent.widget.Append(row.button)
	}
	return recent
}

// The service snapshot orders announcements from newest to oldest.
func (r *desktopRecent) render(events []Event, now time.Time) {
	count := 0
	for _, event := range events {
		if event.ID == "" || event.Kind == "Source failure" {
			continue
		}
		r.rows[count].render(event, now)
		count++
		if count == len(r.rows) {
			break
		}
	}
	for i := count; i < len(r.rows); i++ {
		row := &r.rows[i]
		if row.event.ID != "" {
			row.button.SetVisible(false)
			row.event = Event{}
		}
	}
	r.empty.SetVisible(count == 0)
}

func (r *recentAnnouncementRow) render(event Event, now time.Time) {
	if r.event != event {
		accent := recentProviderAccent(event.Provider)
		if r.accent != accent {
			if r.accent != "" {
				gtkUI.removeCSSClass(r.icon, r.accent)
			}
			if accent != "" {
				gtkUI.cssClass(r.icon, accent)
			}
			r.accent = accent
		}
		provider := desktopText(event.Provider)
		headline := desktopText(recentHeadline(event))
		gtkUI.labelText(r.provider, provider)
		gtkUI.labelText(r.headline, headline)
		r.button.SetTooltip(provider + " • " + headline + "\n" + desktopTime(event.Date))
		r.button.SetVisible(true)
		r.event = event
	}
	age := recentAnnouncementAge(event.Date, now)
	if r.ageText != age {
		gtkUI.labelText(r.age, age)
		r.ageText = age
	}
}

func recentProviderAccent(provider string) string {
	switch provider {
	case "Codex":
		return "resetwatch-codex"
	case "Claude":
		return "resetwatch-claude"
	case "OpenAI":
		return "resetwatch-openai"
	case "Anthropic":
		return "resetwatch-anthropic"
	}
	return ""
}

func recentHeadline(e Event) string {
	headline := strings.Join(strings.Fields(e.Text), " ")
	if headline == "" || strings.EqualFold(headline, e.Kind) {
		return e.Kind
	}
	if e.Kind == "" {
		return headline
	}
	return e.Kind + " • " + headline
}

func recentAnnouncementAge(at, now time.Time) string {
	age := now.Sub(at)
	switch {
	case at.IsZero():
		return "—"
	case age < 0:
		return at.Local().Format("Jan 2, 15:04")
	case age < time.Minute:
		return "Just now"
	case age < 2*time.Minute:
		return "1 minute ago"
	case age < time.Hour:
		return fmt.Sprintf("%d minutes ago", age/time.Minute)
	case age < 2*time.Hour:
		return "1 hour ago"
	case age < 24*time.Hour:
		return fmt.Sprintf("%d hours ago", age/time.Hour)
	case age < 48*time.Hour:
		return "1 day ago"
	case age < 7*24*time.Hour:
		return fmt.Sprintf("%d days ago", age/(24*time.Hour))
	default:
		return at.Local().Format("Jan 2, 2006")
	}
}
