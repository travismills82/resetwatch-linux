//go:build linux && !headless && (amd64 || arm64)

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ebitengine/purego"
	"github.com/go-gtk/gtk4"
)

const desktopBuilt = true

const desktopID = "io.github.travismills82.ResetWatch"

var dashboardProviders = []string{"All providers", "Codex", "Claude", "OpenAI", "Anthropic"}
var dashboardKinds = []string{"All events", "Usage reset", "Banked reset", "Banked expiry reminder", "Upcoming reset", "Reset forecast", "Limit change", "Announcement", "Company news", "Model release", "Source failure"}

type desktopWindow struct {
	ctx                       context.Context
	app                       uintptr
	ops                       desktopOperations
	window, stack             gtk4.Widget
	summary                   [3]gtk4.Widget
	latestResets              [2][2]Event
	status, sources           gtk4.Widget
	flash, counter            gtk4.Widget
	search                    gtk4.Widget
	provider, kind            gtk4.Widget
	pause, refresh            gtk4.Widget
	settings                  *desktopSettings
	detailTitle               gtk4.Widget
	detailText, source        gtk4.Widget
	copy                      gtk4.Widget
	updateNotes, releaseLink  gtk4.Widget
	calendar, calendarDetails gtk4.Widget
	exportDialog              uintptr
	exportFormat              string
	history                   *gtk4.ColumnView
	snapshot                  Snapshot
	filtered                  []Event
	selected                  int
	windowShown               bool
	trayAvailable             bool
	minimizeToTray            bool
	updating                  bool
	view                      string
	ticks                     int
	tickerCallback            uintptr
	lastDashboardError        string
}

const dashboardCSS = `
.resetwatch-dashboard { padding: 18px 22px 14px; }
.resetwatch-card {
  border: 1px solid alpha(currentColor, 0.18);
  border-radius: 12px;
  background-color: alpha(currentColor, 0.035);
  padding: 12px 14px;
}
.resetwatch-accent {
  border-color: alpha(@theme_selected_bg_color, .65);
  background-color: alpha(@theme_selected_bg_color, .10);
}
.resetwatch-muted { opacity: .80; }
.resetwatch-caption { font-size: 0.91em; }
.resetwatch-section { font-weight: 700; font-size: 1.16em; }
.resetwatch-value { font-size: 1.02em; font-weight: 600; }
.resetwatch-headline { font-size: 1.65em; font-weight: 750; }
.resetwatch-history {
  border: 1px solid alpha(currentColor, 0.16);
  border-radius: 9px;
  background-color: alpha(currentColor, 0.025);
}
.resetwatch-reading { padding: 15px 20px; }
`

func runDesktop(parent context.Context, ops desktopOperations, background bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// The Cairo renderer keeps the lightweight dashboard from initializing a
	// GPU pipeline and allocating graphics caches. A user-selected GSK renderer
	// remains available for systems where it has better rendering performance.
	if _, set := os.LookupEnv("GSK_RENDERER"); !set {
		_ = os.Setenv("GSK_RENDERER", "cairo")
	}
	ok, err := gtk4.Init()
	if err != nil {
		return fmt.Errorf("GTK4 desktop initialization: %w", err)
	}
	if !ok {
		return errors.New("GTK4 could not open a display")
	}
	if err := loadGTKBridge(); err != nil {
		return err
	}
	app := gtkUI.applicationNew(desktopID, 0)
	defer gtkUI.unref(app)
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	var ui *desktopWindow
	var activateErr error
	gtkUI.onSignal(app, "activate", purego.NewCallback(func(_, _ uintptr) {
		if ui != nil {
			ui.show("dashboard")
			return
		}
		ui = &desktopWindow{ctx: ctx, app: app, ops: ops, selected: -1, view: "dashboard"}
		if activateErr = ui.build(); activateErr != nil {
			gtkUI.applicationQuit(app)
			return
		}
		gtkUI.applicationHold(app)
		go func() {
			<-ctx.Done()
			if parent.Err() != nil {
				onGTK(ui.quit)
			}
		}()
		go watchDesktopTray(ctx, func() { ui.show("dashboard") }, ui.trayEntries(), func(available bool) {
			onGTK(func() {
				ui.trayAvailable = available
				if !ui.windowShown && !available {
					ui.show("dashboard")
				}
			})
		})
		ui.fetchConfig()
		ui.fetchSnapshot()
		if !background {
			ui.show("dashboard")
		}
	}), 0, 0, 0)

	code := gtkUI.applicationRun(app, 0, 0)
	if ui != nil && ui.window != 0 {
		ui.destroy()
	}
	if activateErr != nil {
		return activateErr
	}
	if code != 0 {
		return fmt.Errorf("GTK application exited with status %d", code)
	}
	return nil
}

func (d *desktopWindow) build() error {
	provider := gtkUI.cssNew()
	gtkUI.cssLoad(provider, dashboardCSS, -1)
	gtkUI.cssAdd(gtkUI.publisherDisplay(), provider, 600)
	gtkUI.unref(provider)
	d.window = gtkUI.windowNew(d.app)
	d.window.SetTitle("ResetWatch")
	d.window.SetDefaultSize(1060, 760)
	d.window.SetSizeRequest(690, 525)
	gtkUI.windowSetIcon(d.window, desktopID)
	d.window.OnCloseRequest(func() bool {
		if d.trayAvailable && d.minimizeToTray {
			d.windowShown = false
			d.window.SetVisible(false)
		} else {
			d.quit()
		}
		return true
	})
	header := gtkUI.headerNew()
	gtkUI.headerTitle(header, uiLabel("ResetWatch", "resetwatch-value"))
	gtkUI.headerPackEnd(header, uiButton("About", func() { d.show("about") }))
	gtkUI.headerPackEnd(header, uiButton("Settings", d.showSettings))
	gtkUI.headerPackEnd(header, uiButton("Calendar", func() { d.show("calendar") }))
	gtkUI.windowSetTitlebar(d.window, header)
	d.stack = gtkUI.stackNew()
	d.window.SetChild(d.stack)
	d.history = gtk4.ColumnViewNew([]string{"Published (local)", "Provider", "Event", "Announcement"})
	if d.history == nil {
		return errors.New("GTK4 history view could not be initialized")
	}
	gtkUI.stackAdd(d.stack, d.dashboard(), "dashboard")
	d.settings = d.buildSettings()
	gtkUI.stackAdd(d.stack, d.settings.page, "settings")
	gtkUI.stackAdd(d.stack, d.about(), "about")
	gtkUI.stackAdd(d.stack, d.calendarPage(), "calendar")
	gtkUI.stackShow(d.stack, d.view)
	return nil
}

func desktopSubtitle() gtk4.Widget {
	subtitle := uiLabel("Usage resets, banked resets and news from Codex, Claude, OpenAI and Anthropic.", "resetwatch-muted")
	gtkUI.labelWrap(subtitle, 1)
	return subtitle
}

func (d *desktopWindow) dashboard() gtk4.Widget {
	heading := uiBox(false, 3,
		uiLabel("Public announcements", "resetwatch-headline"),
		desktopSubtitle(),
	)
	gtkUI.hexpand(heading, 1)
	d.refresh = uiButton("Refresh now", d.requestRefresh)
	gtkUI.cssClass(d.refresh, "suggested-action")
	gtkUI.valign(d.refresh, 3) // center
	top := uiBox(true, 10, heading, d.refresh)

	cards := uiBox(true, 10)
	gtkUI.homogeneous(cards, 1)
	for i, title := range []string{"Codex", "Claude", "Upcoming reset"} {
		d.summary[i] = uiLabel("Waiting for synchronization", "resetwatch-muted")
		gtkUI.labelWrap(d.summary[i], 1)
		card := uiBox(false, 5, uiLabel(title, "resetwatch-section"), d.summary[i])
		gtkUI.cssClass(card, "resetwatch-card")
		if i == 2 {
			gtkUI.cssClass(card, "resetwatch-accent")
		}
		cards.Append(card)
	}

	d.status = uiLabel("Connecting to monitoring service…", "resetwatch-caption")
	d.sources = uiLabel("", "resetwatch-caption", "resetwatch-muted")
	gtkUI.labelWrap(d.sources, 1)
	credits := uiBox(true, 2,
		uiLabel("Reset tracker data", "resetwatch-caption", "resetwatch-muted"),
		gtkUI.linkNew(codexSite, "Codex Resets"),
		gtkUI.linkNew(claudeSite, "Claude Resets"),
	)

	d.search = gtk4.EntryNew()
	gtkUI.searchPlaceholder(d.search, "Search announcements")
	gtkUI.hexpand(d.search, 1)
	d.provider = gtk4.PopUpNew(dashboardProviders)
	d.kind = gtk4.PopUpNew(dashboardKinds)
	d.pause = uiButton("Pause alerts", func() { d.requestPause(!d.snapshot.Paused) })
	searchLabel := uiLabel("Search")
	gtkUI.labelMnemonic(searchLabel, d.search)
	filters := uiBox(true, 7, searchLabel, d.search, d.provider, d.kind, d.pause)
	d.search.Connect("changed", d.renderHistory)
	d.provider.Connect("notify::selected", d.renderHistory)
	d.kind.Connect("notify::selected", d.renderHistory)
	d.history.OnSelect(d.renderDetail)
	table := d.history.Widget()
	gtkUI.cssClass(table, "resetwatch-history")
	gtkUI.vexpand(table, 1)
	table.SetSizeRequest(-1, 135)

	d.detailTitle = uiLabel("Announcement details", "resetwatch-section")
	d.detailText = uiLabel("Choose an announcement to read more.", "resetwatch-muted")
	gtkUI.labelWrap(d.detailText, 1)
	gtkUI.labelSelectable(d.detailText, 1)
	details := uiScroll(d.detailText)
	details.SetSizeRequest(-1, 53)
	d.source = gtkUI.linkNew("", "Open original source")
	d.copy = uiButton("Copy source link", func() {
		if e, ok := d.selectedEvent(); ok && validURL(e.URL) {
			gtkUI.clipboardText(gtkUI.clipboard(d.window), e.URL)
			d.message("Announcement source copied.")
		}
	})
	gtkUI.sensitive(d.source, 0)
	gtkUI.sensitive(d.copy, 0)
	space := uiBox(true, 0)
	gtkUI.hexpand(space, 1)
	detailCard := uiBox(false, 5, d.detailTitle, details, uiBox(true, 6, d.source, d.copy, space,
		uiButton("Export JSON", func() { d.exportHistory("json") }),
		uiButton("Export CSV", func() { d.exportHistory("csv") }),
	))
	gtkUI.cssClass(detailCard, "resetwatch-card")

	d.counter = uiLabel("0 announcements", "resetwatch-caption", "resetwatch-muted")
	gtkUI.hexpand(d.counter, 1)
	d.flash = uiLabel("", "resetwatch-caption")
	gtkUI.labelEllipsize(d.flash, 3)
	footer := uiBox(true, 8, d.counter, d.flash, credits)
	content := uiBox(false, 10, top, cards, d.status, d.sources, filters, table, detailCard, footer)
	gtkUI.cssClass(content, "resetwatch-dashboard")
	return content
}

func (d *desktopWindow) show(view string) {
	wasHidden := !d.windowShown
	changedView := view != d.view
	d.windowShown = true
	d.view = view
	gtkUI.stackShow(d.stack, view)
	d.window.Present()
	if d.ticks == 0 {
		d.startTimer()
	}
	switch view {
	case "dashboard":
		if wasHidden || changedView {
			d.renderSummary()
			d.renderHistory()
			d.fetchSnapshot()
		}
	case "calendar":
		d.renderCalendar()
		d.fetchSnapshot()
	}
}

func (d *desktopWindow) startTimer() {
	var elapsed int
	if d.tickerCallback == 0 {
		d.tickerCallback = purego.NewCallback(func(_ uintptr) int32 {
			if !d.windowShown {
				d.ticks = 0
				return 0
			}
			elapsed++
			if d.window.Mapped() && !d.minimized() && (d.view == "dashboard" || d.view == "calendar") {
				if elapsed%8 == 0 {
					d.fetchSnapshot()
				}
				if d.view == "dashboard" {
					now := time.Now()
					for i, pair := range d.latestResets {
						if banked := pair[1]; !banked.Unverified && banked.Expiry.After(now) {
							d.renderResetCard(i, pair, now)
						}
					}
					if next, _ := d.nextScheduled(); next.TimingVerified {
						d.renderCountdown(next)
					}
				}
			}
			return 1
		})
	}
	d.ticks = int(gtkUI.timeoutAddSeconds(1, d.tickerCallback, 0))
}

func (d *desktopWindow) minimized() bool {
	if native := gtkUI.widgetNative(d.window); native != 0 {
		if surface := gtkUI.surface(native); surface != 0 {
			return gtkUI.toplevelState(surface)&(1<<0) != 0 // GDK_TOPLEVEL_STATE_MINIMIZED
		}
	}
	return false
}

func (d *desktopWindow) quit() {
	gtkUI.applicationQuit(d.app)
}

func (d *desktopWindow) destroy() {
	if d.ticks != 0 {
		gtkUI.sourceRemove(uint32(d.ticks))
	}
	if d.exportDialog != 0 {
		gtkUI.unref(d.exportDialog)
	}
	if d.history != nil {
		d.history.Destroy()
	}
	gtkUI.windowDestroy(d.window)
}

func (d *desktopWindow) fetchSnapshot() {
	if d.updating {
		return
	}
	d.updating = true
	go func() {
		snapshot, err := d.ops.Snapshot()
		onGTK(func() {
			d.updating = false
			if err != nil {
				d.lastDashboardError = "Monitoring service unavailable. Retry with Refresh now."
				d.renderSummary()
				return
			}
			changed := !slices.Equal(snapshot.Events, d.snapshot.Events) || snapshot.ActiveSchedule != d.snapshot.ActiveSchedule
			d.snapshot = snapshot
			d.lastDashboardError = ""
			if d.windowShown {
				d.renderSummary()
				if changed {
					d.renderHistory()
					if d.view == "calendar" {
						d.renderCalendar()
					}
				}
			}
		})
	}()
}

func (d *desktopWindow) fetchConfig() {
	go func() {
		cfg, err := d.ops.Config()
		if err == nil {
			onGTK(func() { d.applyDesktopConfig(cfg) })
		}
	}()
}

func (d *desktopWindow) applyDesktopConfig(cfg Config) {
	d.minimizeToTray = cfg.MinimizeToTray
	settings := gtkUI.gtkSettings()
	if settings == 0 {
		return
	}
	if cfg.Theme == "light" {
		gtkUI.setSetting(settings, "gtk-theme-name", "Adwaita", 0)
	} else if cfg.Theme == "dark" {
		gtkUI.setSetting(settings, "gtk-theme-name", "Adwaita-dark", 0)
	} else {
		gtkUI.gtkResetProperty(settings, "gtk-theme-name")
	}
}

func (d *desktopWindow) requestRefresh() {
	d.message("Requesting synchronization…")
	d.perform(d.ops.Refresh, "Synchronization requested.")
}

func (d *desktopWindow) requestPause(pause bool) {
	message := "Notifications resumed."
	if pause {
		message = "Notifications paused."
	}
	d.perform(func() error { return d.ops.Pause(pause) }, message)
}

func (d *desktopWindow) perform(run func() error, success string) {
	go func() {
		err := run()
		onGTK(func() {
			if err != nil {
				d.message(err.Error())
			} else {
				d.message(success)
			}
			d.fetchSnapshot()
		})
	}()
}

func (d *desktopWindow) message(message string) {
	gtkUI.labelText(d.flash, desktopText(message))
}

func (d *desktopWindow) trayEntries() []trayEntry {
	return []trayEntry{
		{"Open dashboard", func() { d.show("dashboard") }},
		{"Codex reset information", func() { d.displayFilter("Codex", "All events") }},
		{"Claude reset information", func() { d.displayFilter("Claude", "All events") }},
		{"Upcoming resets", func() { d.show("calendar") }},
		{"Refresh now", d.requestRefresh},
		{"Settings", func() { d.showSettings() }},
		{"Pause notifications", func() { d.requestPause(true) }},
		{"Resume notifications", func() { d.requestPause(false) }},
		{"Send test notification", func() { d.perform(d.ops.Test, "Test notification requested.") }},
		{"About ResetWatch", func() { d.show("about") }},
		{"Quit", d.quit},
	}
}

func (d *desktopWindow) displayFilter(provider, kind string) {
	d.show("dashboard")
	d.search.SetText("")
	d.provider.SetSelected(slices.Index(dashboardProviders, provider))
	d.kind.SetSelected(slices.Index(dashboardKinds, kind))
	d.renderHistory()
}

func (d *desktopWindow) nextScheduled() (Event, bool) {
	if d.snapshot.ActiveSchedule != "" {
		for _, event := range d.snapshot.Events {
			if event.ID == d.snapshot.ActiveSchedule {
				return event, true
			}
		}
	}
	return Event{}, false
}

func (d *desktopWindow) renderSummary() {
	var latest [2][2]Event
	for _, e := range d.snapshot.Events {
		provider := slices.Index(dashboardProviders[1:3], e.Provider)
		if provider < 0 {
			continue
		}
		switch e.Kind {
		case "Usage reset":
			if latest[provider][0].ID == "" {
				latest[provider][0] = e
			}
		case "Banked reset":
			if latest[provider][1].ID == "" {
				latest[provider][1] = e
			}
		}
	}
	d.latestResets = latest
	now := time.Now()
	for i, pair := range latest {
		d.renderResetCard(i, pair, now)
	}
	if next, ok := d.nextScheduled(); ok {
		d.renderCountdown(next)
	} else {
		gtkUI.labelText(d.summary[2], "No publicly announced upcoming time.")
	}

	status := "Last sync  " + desktopTime(d.snapshot.LastSuccess) + "     Next sync  " + desktopTime(d.snapshot.NextSync)
	if d.snapshot.Busy {
		status += "     Synchronizing…"
	}
	if d.lastDashboardError != "" {
		status = d.lastDashboardError
	}
	if d.snapshot.Storage != "" {
		status += "     " + d.snapshot.Storage
	}
	gtkUI.labelText(d.status, desktopText(status))

	var sourceHealth []string
	var keys []string
	for key := range d.snapshot.Sources {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		sourceHealth = append(sourceHealth, key+"  "+d.snapshot.Sources[key].State)
	}
	sourceHealth = append(sourceHealth,
		deliveryText("Desktop", d.snapshot.DesktopEnabled, d.snapshot.DesktopDelivery),
		deliveryText("Mobile", d.snapshot.MobileConfigured, d.snapshot.MobileDelivery))
	gtkUI.labelText(d.sources, desktopText(strings.Join(sourceHealth, "   •   ")))
	gtkUI.sensitive(d.refresh, boolGTK(!d.snapshot.Busy))
	if d.snapshot.Paused {
		d.pause.SetLabel("Resume alerts")
	} else {
		d.pause.SetLabel("Pause alerts")
	}
}

func (d *desktopWindow) renderResetCard(index int, pair [2]Event, now time.Time) {
	text := "Last reset   " + trackerTime(pair[0]) + "\nBanked   " + trackerTime(pair[1])
	banked := pair[1]
	if !banked.Expiry.IsZero() {
		switch {
		case banked.Expiry.Before(now):
			text += "\nExpired   " + desktopTime(banked.Expiry)
		case banked.Unverified:
			text += "\nReported expiry   " + desktopTime(banked.Expiry)
		default:
			text += "\nExpires   " + desktopTime(banked.Expiry) + "\n" + countdown(banked.Expiry.Sub(now).Round(time.Second))
		}
	}
	gtkUI.labelText(d.summary[index], text)
}

func trackerTime(event Event) string {
	when := desktopTime(event.Date)
	if event.Unverified {
		when += " (unverified)"
	}
	return when
}

func (d *desktopWindow) renderCountdown(e Event) {
	var text string
	switch {
	case e.Kind == "Reset forecast":
		text = "Unverified tracker forecast"
		if !e.Expiry.IsZero() {
			caption := "Forecast expires "
			if !e.Expiry.After(time.Now()) {
				caption = "Forecast elapsed "
			}
			text += "\n" + caption + desktopTime(e.Expiry)
		}
	case e.ScheduledAt.IsZero():
		text = "Announcement available\nTime unverified"
	case !e.TimingVerified:
		caption := "Estimated time"
		if !e.ScheduledAt.After(time.Now()) {
			caption = "Estimated time elapsed"
		}
		text = desktopTime(e.ScheduledAt) + "\n" + caption
	case !e.ScheduledAt.After(time.Now()):
		text = desktopTime(e.ScheduledAt) + "\nAnnounced time elapsed"
	default:
		remaining := time.Until(e.ScheduledAt).Round(time.Second)
		if remaining < 0 {
			remaining = 0
		}
		text = desktopTime(e.ScheduledAt) + "\nConfirmed  •  " + countdown(remaining)
	}
	gtkUI.labelText(d.summary[2], text)
}

func countdown(remaining time.Duration) string {
	seconds := int64(remaining / time.Second)
	days := seconds / 86400
	clock := fmt.Sprintf("%02d:%02d:%02d", seconds/3600%24, seconds/60%60, seconds%60)
	if days > 0 {
		return fmt.Sprintf("%dd %s", days, clock)
	}
	return clock
}

func deliveryText(name string, on bool, delivery string) string {
	switch {
	case !on:
		return name + " off"
	case delivery == "":
		return name + " enabled"
	default:
		return name + " " + delivery
	}
}

func (d *desktopWindow) renderHistory() {
	old, _ := d.selectedEvent()
	d.filtered = nil
	provider, kind := d.provider.Selected(), d.kind.Selected()
	query := strings.ToLower(strings.TrimSpace(d.search.Text()))
	var rows [][]string
	selected := 0
	for _, event := range d.snapshot.Events {
		if provider > 0 && provider < len(dashboardProviders) && event.Provider != dashboardProviders[provider] {
			continue
		}
		if kind > 0 && kind < len(dashboardKinds) && event.Kind != dashboardKinds[kind] {
			continue
		}

		if query != "" && !strings.Contains(strings.ToLower(event.Text+" "+event.Scope+" "+event.Provider+" "+event.Kind), query) {
			continue
		}
		if old.ID == event.ID {
			selected = len(rows)
		}
		summary := []rune(strings.Join(strings.Fields(event.Text), " "))
		if len(summary) > 140 {
			summary = append(summary[:139], '…')
		}
		rows = append(rows, []string{desktopTime(event.Date), desktopText(event.Provider), desktopText(event.Kind), desktopText(string(summary))})
		d.filtered = append(d.filtered, event)
	}
	d.history.SetRows(rows)
	count := fmt.Sprintf("%d announcements", len(rows))
	if len(rows) == 1 {
		count = "1 announcement"
	}
	gtkUI.labelText(d.counter, count)
	if len(rows) == 0 {
		selected = -1
	}
	d.history.SetSelected(selected)
	d.renderDetail(selected)
}

func (d *desktopWindow) selectedEvent() (Event, bool) {
	if d.selected >= 0 && d.selected < len(d.filtered) {
		return d.filtered[d.selected], true
	}
	return Event{}, false
}

func (d *desktopWindow) renderDetail(index int) {
	d.selected = index
	e, ok := d.selectedEvent()
	hasURL := ok && validURL(e.URL)
	gtkUI.sensitive(d.source, boolGTK(hasURL))
	gtkUI.sensitive(d.copy, boolGTK(hasURL))
	if !ok {
		gtkUI.labelText(d.detailTitle, "Announcement details")
		gtkUI.labelText(d.detailText, "No announcements match the current filters.")
		return
	}
	gtkUI.labelText(d.detailTitle, desktopText(e.Provider+"  •  "+e.Kind))
	info := []string{"Published " + desktopTime(e.Date)}
	if e.Scope != "" {
		label := "Eligibility "
		if e.Kind == "Reset forecast" {
			label = "Tracker forecast window "
		}
		info = append(info, label+e.Scope)
	}
	if !e.Expiry.IsZero() {
		label := "Usable until "
		if e.Kind == "Reset forecast" {
			label = "Forecast expires "
		}
		info = append(info, label+desktopTime(e.Expiry))
	}
	if e.Feed == "Schedule" {
		if e.ID == d.snapshot.ActiveSchedule {
			info = append(info, "Current tracker item")
		} else {
			info = append(info, "Historical tracker item")
		}
	}
	if e.Unverified {
		info = append(info, "Unverified tracker report")
	}
	if !e.ScheduledAt.IsZero() {
		caption := "Estimated reset time"
		if e.TimingVerified {
			caption = "Confirmed reset time"
		}
		info = append(info, caption+" "+desktopTime(e.ScheduledAt))
	}
	gtkUI.labelText(d.detailText, desktopText(strings.Join(info, "   •   ")+"\n"+e.Text))
	if hasURL {
		gtkUI.linkSetURI(d.source, e.URL)
	}
}

func desktopTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("Jan 02, 2006 15:04 MST")
}

func desktopText(text string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "�")
}

func boolGTK(value bool) int32 {
	if value {
		return 1
	}
	return 0
}
