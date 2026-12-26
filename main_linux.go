//go:build !android

package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := runLinux(os.Args[1:]); err != nil {
		serviceLog(err.Error())
		os.Exit(1)
	}
}

func runLinux(args []string) error {
	flags := flag.NewFlagSet("resetwatch", flag.ContinueOnError)
	ver := flags.Bool("version", false, "print the application version")
	daemon := flags.Bool("daemon", false, "run the monitor in the foreground")
	status := flags.Bool("status", false, "report monitor and source status")
	refresh := flags.Bool("refresh", false, "request synchronization")
	history := flags.Bool("history", false, "show cached announcement history")
	upcoming := flags.Bool("upcoming", false, "show publicly announced upcoming resets and expiries")
	test := flags.Bool("test-notification", false, "send a test using configured notification channels")
	doctor := flags.Bool("doctor", false, "print redacted diagnostics")
	background := flags.Bool("background", false, "start minimized when a tray host is available")
	reload := flags.Bool("reload", false, "read configuration from disk again")
	pause := flags.Bool("pause", false, "pause alerts while continuing to monitor")
	resume := flags.Bool("resume", false, "resume alerts")
	asJSON := flags.Bool("json", false, "emit JSON for status, doctor, history, or upcoming")
	asCSV := flags.Bool("csv", false, "export history as CSV")
	channel := flags.String("channel", "", "test channel (desktop, mobile, or both when omitted)")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), "Usage: resetwatch [option]\n\nOpen the GTK dashboard with no options.\n\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	count := 0
	for _, set := range []*bool{ver, daemon, status, refresh, history, upcoming, test, doctor, background, reload, pause, resume} {
		if *set {
			count++
		}
	}
	if flags.NArg() != 0 || count > 1 || (*asCSV && (!*history || *asJSON)) ||
		(*asJSON && !(*status || *doctor || *history || *upcoming)) ||
		(*channel != "" && (!*test || (*channel != "desktop" && *channel != "mobile"))) {
		return errors.New("invalid options; see resetwatch --help")
	}
	if *ver {
		fmt.Printf("ResetWatch %s\n", version)
		return nil
	}
	dirs, err := appDirectories()
	if err != nil {
		return err
	}
	client := connectService(dirs)
	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	switch {
	case *daemon:
		return runDaemon(sigCtx, dirs, client)
	case *doctor, *status:
		s, err := client.status()
		if *doctor {
			return printDoctor(dirs, s, err == nil, *asJSON)
		}
		if err != nil {
			return err
		}
		return printStatus(s, *asJSON)
	case *history, *upcoming:
		s, err := client.snapshot()
		if errors.Is(err, errServiceOffline) {
			store := &localStore{statePath: dirs.State + "/state.json"}
			data, readErr := readData(store.statePath, maxStateBytes)
			if readErr != nil {
				return errors.New("no readable history; start the monitor to synchronize")
			}
			state, decodeErr := decodeState(data)
			if decodeErr != nil {
				return decodeErr
			}
			s.Events, s.ActiveSchedule = historyEvents(state), state.Schedule
		} else if err != nil {
			return err
		}
		events := s.Events
		if *upcoming {
			events = upcomingEvents(events, time.Now(), s.ActiveSchedule)
		}
		return printEvents(events, *asJSON, *asCSV)
	case *refresh:
		return client.operations().Refresh()
	case *test:
		return client.call(http.MethodPost, "/test?channel="+*channel, nil, nil)
	case *pause, *resume:
		return client.operations().Pause(*pause)
	case *reload:
		return client.call(http.MethodPost, "/reload", nil, nil)
	default:
		if !desktopBuilt {
			return errors.New("this build has no graphical interface; use --daemon or --help")
		}
		if _, err := client.status(); errors.Is(err, errServiceOffline) {
			embedded, err := launchService(sigCtx, dirs, true)
			if err != nil && !errors.Is(err, errMonitorOwned) {
				return err
			}
			if embedded != nil {
				defer embedded.stop()
			}
		}
		return runDesktop(sigCtx, client.operations(), *background)
	}
}

func runDaemon(ctx context.Context, dirs directories, client serviceClient) error {
	s, err := launchService(ctx, dirs, false)
	if errors.Is(err, errMonitorOwned) {
		if err := client.call(http.MethodPost, "/handoff", nil, nil); err != nil {
			return errMonitorOwned
		}
		deadline := time.Now().Add(3 * time.Second)
		for errors.Is(err, errMonitorOwned) && time.Now().Before(deadline) && ctx.Err() == nil {
			time.Sleep(50 * time.Millisecond)
			s, err = launchService(ctx, dirs, false)
		}
	}
	if err != nil {
		return err
	}
	reloads := make(chan os.Signal, 1)
	signal.Notify(reloads, syscall.SIGHUP)
	defer signal.Stop(reloads)
	serviceLog("monitor started")
	for {
		select {
		case <-s.done:
			serviceLog("monitor stopped")
			return nil
		case <-reloads:
			s.s.reload()
		case <-ctx.Done():
			s.stop()
			serviceLog("monitor stopped")
			return nil
		}
	}
}

type statusReport struct {
	Sources                          map[string]SourceStatus
	LastSuccess, NextSync            time.Time
	Busy, Paused                     bool
	DesktopEnabled, MobileConfigured bool
	DesktopDelivery, MobileDelivery  string
	Storage                          string
}

func publicStatus(s Snapshot) statusReport {
	return statusReport{
		Sources: s.Sources, LastSuccess: s.LastSuccess, NextSync: s.NextSync, Busy: s.Busy,
		Paused: s.Paused, DesktopEnabled: s.DesktopEnabled, MobileConfigured: s.MobileConfigured,
		DesktopDelivery: s.DesktopDelivery, MobileDelivery: s.MobileDelivery, Storage: s.Storage,
	}
}

func jsonOutput(value any) error {
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(value)
}

func localTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04:05 MST")
}

func printStatus(s Snapshot, jsonMode bool) error {
	if jsonMode {
		return jsonOutput(publicStatus(s))
	}
	fmt.Printf("Last successful sync  %s\nNext sync             %s\n", localTime(s.LastSuccess), localTime(s.NextSync))
	keys := make([]string, 0, len(s.Sources))
	for name := range s.Sources {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		status := s.Sources[name]
		fmt.Printf("%-20s  %s (last success %s)\n", name, terminalText(status.State), localTime(status.LastSuccess))
		if !status.RetryAt.IsZero() && status.RetryAt.After(time.Now()) {
			fmt.Printf("                      Retry after %s\n", localTime(status.RetryAt))
		}
	}
	fmt.Printf("Notifications paused  %t\nDesktop enabled       %t\nMobile configured     %t\n", s.Paused, s.DesktopEnabled, s.MobileConfigured)
	for _, field := range []string{s.DesktopDelivery, s.MobileDelivery, s.Storage} {
		if field != "" {
			fmt.Println(terminalText(field))
		}
	}
	return nil
}

func printDoctor(d directories, s Snapshot, active, jsonMode bool) error {
	// Read only the enablement bit when the monitor is offline.
	if !active {
		store := &localStore{configPath: filepath.Join(d.Config, "config.json"), statePath: filepath.Join(d.State, "state.json")}
		if cfg, err := store.readConfig(); err == nil {
			s.MobileConfigured = cfg.Push
			s.DesktopEnabled = cfg.Desktop
		}
		if data, err := readData(store.statePath, maxStateBytes); err == nil {
			if state, err := decodeState(data); err == nil {
				s.LastSuccess = latestSuccess(state)
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	report := struct {
		Version, OS, Arch, ConfigDirectory, StateDirectory, DataDirectory, CacheDirectory string
		ServiceRunning, NotificationDaemon, TrayHost                                      bool
		Status                                                                            statusReport
	}{version, runtime.GOOS, runtime.GOARCH, d.Config, d.State, d.Data, d.Cache,
		active, notificationAvailable(ctx), sessionTrayAvailable(ctx), publicStatus(s)}
	if jsonMode {
		return jsonOutput(report)
	}
	fmt.Printf("ResetWatch %s (%s/%s)\nConfig directory      %s\nState directory       %s\nService running       %t\nNotification daemon   %t\nTray host available   %t\n",
		version, runtime.GOOS, runtime.GOARCH, d.Config, d.State, report.ServiceRunning, report.NotificationDaemon, report.TrayHost)
	return printStatus(s, false)
}

func terminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 0x80 && r <= 0x9f {
			return ' '
		}
		return r
	}, s)
}

func printEvents(events []Event, jsonMode, csvMode bool) error {
	if jsonMode {
		if events == nil {
			events = []Event{}
		}
		return jsonOutput(events)
	}
	if csvMode {
		return writeCSV(os.Stdout, events)
	}
	if len(events) == 0 {
		fmt.Println("No matching public announcements.")
	}
	for _, event := range events {
		fmt.Printf("%s  %s\n  %s\n", localTime(event.Date), terminalText(event.title()), terminalText(event.Text))
		if !event.ScheduledAt.IsZero() {
			label := "Tracker estimate"
			if event.TimingVerified {
				label = "Publicly announced time"
			}
			fmt.Printf("  %s  %s\n", label, localTime(event.ScheduledAt))
		}
		if !event.Expiry.IsZero() {
			label := "Expiry"
			if event.Kind == "Reset forecast" {
				label = "Forecast valid until"
			} else if event.Unverified {
				label = "Unverified expiry"
			}
			fmt.Printf("  %s  %s\n", label, localTime(event.Expiry))
		}
		if validURL(event.URL) {
			fmt.Printf("  %s\n", terminalText(event.URL))
		}
	}
	return nil
}

func writeCSV(w io.Writer, events []Event) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"Provider", "Kind", "Date UTC", "Scheduled UTC", "Expiry UTC", "Timing verified", "Unverified", "Announcement", "Scope", "Source"}); err != nil {
		return err
	}
	csvDate := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	for _, e := range events {
		if err := out.Write([]string{
			csvCell(e.Provider), csvCell(e.Kind), csvDate(e.Date), csvDate(e.ScheduledAt), csvDate(e.Expiry),
			fmt.Sprint(e.TimingVerified), fmt.Sprint(e.Unverified), csvCell(e.Text), csvCell(e.Scope), csvCell(e.URL),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// Escape formulas for users opening exported public text in a spreadsheet.
func csvCell(s string) string {
	t := strings.TrimLeft(s, " \t\r\n")
	if len(t) != 0 && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + s
	}
	return s
}
