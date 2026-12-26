//go:build !android

package main

import (
	"context"
	"errors"
	"html"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const notificationService = "org.freedesktop.Notifications"
const notificationPath = "/org/freedesktop/Notifications"
const appID = "io.github.travismills82.ResetWatch"

func sessionBus() (*dbus.Conn, error) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil, errors.New("desktop session bus is unavailable")
	}
	return dbus.ConnectSessionBus()
}

func busOwns(ctx context.Context, c *dbus.Conn, name string) bool {
	var owns bool
	return c.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owns) == nil && owns
}

func notificationAvailable(ctx context.Context) bool {
	c, err := sessionBus()
	if err != nil {
		return false
	}
	defer c.Close()
	return busOwns(ctx, c, notificationService)
}

type desktopNotifier struct {
	mu      sync.Mutex
	conn    *dbus.Conn
	actions map[uint32]string
}

func (n *desktopNotifier) connect() error {
	if n.conn != nil && n.conn.Connected() {
		return nil
	}
	if n.conn != nil {
		_ = n.conn.Close()
	}
	conn, err := sessionBus()
	if err != nil {
		return err
	}
	n.conn, n.actions = conn, make(map[uint32]string)
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(notificationService),
		dbus.WithMatchObjectPath(dbus.ObjectPath(notificationPath)), dbus.WithMatchInterface(notificationService)); err != nil {
		_ = conn.Close()
		return err
	}
	go n.listen(conn, signals)
	return nil
}

func (n *desktopNotifier) listen(conn *dbus.Conn, signals <-chan *dbus.Signal) {
	for signal := range signals {
		if len(signal.Body) != 2 {
			continue
		}
		id, ok := signal.Body[0].(uint32)
		if !ok {
			continue
		}
		n.mu.Lock()
		var link string
		if n.conn == conn {
			switch signal.Name {
			case notificationService + ".ActionInvoked":
				if signal.Body[1] == "default" || signal.Body[1] == "open" {
					link = n.actions[id]
				}
				delete(n.actions, id)
			case notificationService + ".NotificationClosed":
				delete(n.actions, id)
			}
		}
		n.mu.Unlock()
		if validURL(link) {
			cmd := exec.Command("xdg-open", link)
			if cmd.Start() == nil {
				go func() { _ = cmd.Wait() }()
			}
		}
	}
}

func (n *desktopNotifier) send(ctx context.Context, cfg Config, event Event) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if n.connect() != nil {
		return errors.New("desktop notification service is unavailable")
	}
	service := n.conn.Object(notificationService, dbus.ObjectPath(notificationPath))
	var capabilities []string
	if err := service.CallWithContext(ctx, notificationService+".GetCapabilities", dbus.FlagNoAutoStart).Store(&capabilities); err != nil {
		return errors.New("desktop notification service is unavailable")
	}
	body := strings.ToValidUTF8(strings.ReplaceAll(event.Text, "\x00", ""), "")
	title := strings.ToValidUTF8(strings.ReplaceAll(event.title(), "\x00", ""), "")
	actions := []string{}
	for _, capability := range capabilities {
		switch capability {
		case "body-markup":
			body = html.EscapeString(body)
		case "actions":
			if validURL(event.URL) {
				actions = []string{"default", "", "open", "Open source"}
			}
		}
	}
	hints := map[string]dbus.Variant{
		"desktop-entry": dbus.MakeVariant(appID),
		"urgency":       dbus.MakeVariant(byte(cfg.Urgency)),
	}
	if !cfg.Sound {
		hints["suppress-sound"] = dbus.MakeVariant(true)
	} else if cfg.SoundName != "" {
		hints["sound-name"] = dbus.MakeVariant(cfg.SoundName)
	}
	var id uint32
	err := service.CallWithContext(ctx, notificationService+".Notify", dbus.FlagNoAutoStart,
		"ResetWatch", uint32(0), appID, title, body, actions, hints, int32(-1)).Store(&id)
	if err != nil {
		return errors.New("desktop notification delivery failed")
	}
	if len(n.actions) >= 256 {
		clear(n.actions)
	}
	if len(actions) != 0 {
		n.actions[id] = event.URL
	}
	return nil
}

func (n *desktopNotifier) close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn != nil {
		_ = n.conn.Close()
		n.conn = nil
	}
}

func watchResume(ctx context.Context, resume func()) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return
	}
	defer conn.Close()
	match, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	signals := make(chan *dbus.Signal, 2)
	conn.Signal(signals)
	if conn.AddMatchSignalContext(match, dbus.WithMatchSender("org.freedesktop.login1"),
		dbus.WithMatchObjectPath("/org/freedesktop/login1"), dbus.WithMatchInterface("org.freedesktop.login1.Manager"),
		dbus.WithMatchMember("PrepareForSleep")) != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case s, ok := <-signals:
			if !ok {
				return
			}
			if len(s.Body) == 1 && s.Body[0] == false {
				resume()
			}
		}
	}
}
