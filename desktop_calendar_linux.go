//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"slices"
	"strings"
	"time"

	"github.com/go-gtk/gtk4"
)

type calendarEvent struct {
	when    time.Time
	caption string
}

func (d *desktopWindow) calendarPage() gtk4.Widget {
	d.calendar = gtk4.DateNew()
	d.calendarDetails = uiLabel("", "resetwatch-muted")
	gtkUI.labelWrap(d.calendarDetails, 1)
	gtkUI.labelSelectable(d.calendarDetails, 1)
	d.calendar.Connect("day-selected", d.renderCalendar)
	heading := uiBox(true, 12, uiLabel("Upcoming dates", "resetwatch-headline"),
		uiButton("Back to dashboard", func() { d.show("dashboard") }),
	)
	card := d.settings.card("Public reset schedules and banked reset expirations", d.calendar,
		uiLabel("Select a marked date to see announcements in your local timezone.", "resetwatch-caption", "resetwatch-muted"),
		d.calendarDetails,
	)
	body := uiBox(false, 12, heading, card)
	gtkUI.cssClass(body, "resetwatch-reading")
	return uiScroll(body)
}

func (d *desktopWindow) renderCalendar() {
	selected, err := time.ParseInLocation("2006-01-02", d.calendar.DateISO(), time.Local)
	if err != nil {
		return
	}
	now := time.Now()
	var dates []calendarEvent
	var timingNote string
	for _, event := range d.snapshot.Events {
		switch {
		case event.ID == d.snapshot.ActiveSchedule:
			switch {
			case event.Kind == "Reset forecast":
				timingNote = "The current tracker forecast is unverified."
				if !event.Expiry.IsZero() {
					timingNote += " The forecast validity ends " + desktopTime(event.Expiry) + "."
				}
			case event.ScheduledAt.After(now):
				status := "estimated"
				if event.TimingVerified {
					status = "confirmed"
				}
				dates = append(dates, calendarEvent{event.ScheduledAt.Local(), event.Provider + " reset (" + status + ")"})
			case event.ScheduledAt.IsZero():
				timingNote = "The current reset announcement has no verified timestamp."
			default:
				timingNote = "The time in the current tracker item has elapsed."
			}
		case event.Kind == "Banked reset" && event.Expiry.After(now):
			title := event.Provider + " banked reset expires"
			if event.Unverified {
				title += " (unverified tracker report)"
			}
			dates = append(dates, calendarEvent{event.Expiry.Local(), title})
		}
	}
	slices.SortFunc(dates, func(a, b calendarEvent) int { return a.when.Compare(b.when) })
	gtkUI.calendarClear(d.calendar)
	var items []string
	for _, date := range dates {
		if date.when.Year() == selected.Year() && date.when.Month() == selected.Month() {
			gtkUI.calendarMark(d.calendar, uint32(date.when.Day()))
			if date.when.Day() == selected.Day() {
				items = append(items, date.when.Format("15:04 MST")+"  "+date.caption)
			}
		}
	}
	if len(items) == 0 {
		items = append(items, "No upcoming reset times or banked expirations on this date.")
	}
	if timingNote != "" {
		items = append(items, timingNote)
	}
	gtkUI.labelText(d.calendarDetails, desktopText(strings.Join(items, "\n")))
}
