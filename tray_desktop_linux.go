//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image/png"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	trayItemPath   = dbus.ObjectPath("/StatusNotifierItem")
	trayMenuPath   = dbus.ObjectPath("/StatusNotifierItem/Menu")
	trayMenuIface  = "com.canonical.dbusmenu"
	trayDBusSignal = "org.freedesktop.DBus.NameOwnerChanged"
)

var trayItemIfaces = []string{"org.kde.StatusNotifierItem", "org.freedesktop.StatusNotifierItem"}

type trayEntry struct {
	Label string
	Run   func()
}

type trayLayout struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

type trayItemProps struct {
	ID         int32
	Properties map[string]dbus.Variant
}

type trayMenuEvent struct {
	ID        int32
	Type      string
	Data      dbus.Variant
	Timestamp uint32
}

type trayMenu struct {
	entries []trayEntry
}

func (m *trayMenu) properties(id int32, names []string) map[string]dbus.Variant {
	p := make(map[string]dbus.Variant)
	if id == 0 {
		p["children-display"] = dbus.MakeVariant("submenu")
	} else if id > 0 && int(id) <= len(m.entries) {
		entry := m.entries[id-1]
		p["label"] = dbus.MakeVariant(entry.Label)
		p["enabled"] = dbus.MakeVariant(entry.Run != nil)
		p["visible"] = dbus.MakeVariant(true)
	}
	if len(names) == 0 {
		return p
	}
	selected := make(map[string]dbus.Variant)
	for _, name := range names {
		if value, ok := p[name]; ok {
			selected[name] = value
		}
	}
	return selected
}

func (m *trayMenu) GetLayout(parent, depth int32, names []string) (uint32, trayLayout, *dbus.Error) {
	layout := trayLayout{ID: parent, Props: m.properties(parent, names)}
	if parent == 0 && depth != 0 {
		for i := range m.entries {
			id := int32(i + 1)
			layout.Children = append(layout.Children, dbus.MakeVariant(trayLayout{ID: id, Props: m.properties(id, names)}))
		}
	}
	return 1, layout, nil
}

func (m *trayMenu) GetGroupProperties(ids []int32, names []string) ([]trayItemProps, *dbus.Error) {
	if len(ids) == 0 {
		for i := 0; i <= len(m.entries); i++ {
			ids = append(ids, int32(i))
		}
	}
	p := make([]trayItemProps, 0, len(ids))
	for _, id := range ids {
		p = append(p, trayItemProps{id, m.properties(id, names)})
	}
	return p, nil
}

func (m *trayMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	if value, ok := m.properties(id, []string{name})[name]; ok {
		return value, nil
	}
	return dbus.MakeVariant(""), dbus.NewError("com.canonical.dbusmenu.Error.UnknownProperty", nil)
}

func (m *trayMenu) Event(id int32, eventType string, _ dbus.Variant, _ uint32) *dbus.Error {
	if id < 1 || int(id) > len(m.entries) {
		return dbus.NewError("com.canonical.dbusmenu.Error.UnknownId", nil)
	}
	if run := m.entries[id-1].Run; eventType == "clicked" && run != nil {
		onGTK(run)
	}
	return nil
}

func (m *trayMenu) EventGroup(events []trayMenuEvent) ([]int32, *dbus.Error) {
	var failed []int32
	for _, event := range events {
		if err := m.Event(event.ID, event.Type, event.Data, event.Timestamp); err != nil {
			failed = append(failed, event.ID)
		}
	}
	return failed, nil
}

func (*trayMenu) AboutToShow(_ int32) (bool, *dbus.Error) { return false, nil }

func (*trayMenu) AboutToShowGroup(_ []int32) ([]int32, []int32, *dbus.Error) {
	return nil, nil, nil
}

type trayItem struct{ open func() }

func (t *trayItem) Activate(_, _ int32) *dbus.Error {
	onGTK(t.open)
	return nil
}

func (t *trayItem) SecondaryActivate(x, y int32) *dbus.Error { return t.Activate(x, y) }
func (*trayItem) ContextMenu(_, _ int32) *dbus.Error         { return nil }
func (*trayItem) Scroll(_ int32, _ string) *dbus.Error       { return nil }

type trayPixmap struct {
	Width, Height int32
	ARGB          []byte
}

type trayTip struct {
	Icon               string
	Pixmaps            []trayPixmap
	Title, Description string
}

//go:embed assets/io.github.travismills82.ResetWatch.png
var desktopIcon []byte

func trayIcon() trayPixmap {
	// Supply a small ARGB image even when a portable launcher has no icon theme.
	const size = 32
	icon, err := png.Decode(bytes.NewReader(desktopIcon))
	if err != nil {
		return trayPixmap{}
	}
	bounds := icon.Bounds()
	pixels := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			r, g, b, a := icon.At(bounds.Min.X+x*bounds.Dx()/size, bounds.Min.Y+y*bounds.Dy()/size).RGBA()
			i := (y*size + x) * 4
			if a != 0 {
				pixels[i] = byte(a >> 8)
				pixels[i+1] = byte(r * 255 / a)
				pixels[i+2] = byte(g * 255 / a)
				pixels[i+3] = byte(b * 255 / a)
			}
		}
	}
	return trayPixmap{size, size, pixels}
}

func exportTray(conn *dbus.Conn, open func(), entries []trayEntry) error {
	item := &trayItem{open}
	icon := trayIcon()
	properties := make(map[string]map[string]*prop.Prop)
	var interfaces []introspect.Interface
	for _, iface := range trayItemIfaces {
		if err := conn.Export(item, trayItemPath, iface); err != nil {
			return err
		}
		properties[iface] = trayProperties(map[string]any{
			"Category": "ApplicationStatus", "Id": "resetwatch", "Title": "ResetWatch", "Status": "Active",
			"WindowId": uint32(0), "IconName": "", "IconPixmap": []trayPixmap{icon},
			"OverlayIconPixmap": []trayPixmap{}, "AttentionIconPixmap": []trayPixmap{}, "IconThemePath": "",
			"AttentionIconName": "", "OverlayIconName": "", "AttentionMovieName": "", "ItemIsMenu": false,
			"Menu": trayMenuPath, "ToolTip": trayTip{"", nil, "ResetWatch", "Public reset and announcement monitor"},
		})
		interfaces = append(interfaces, introspect.Interface{Name: iface, Methods: introspect.Methods(item)})
	}
	if err := exportTrayObject(conn, trayItemPath, properties, interfaces); err != nil {
		return err
	}
	menu := &trayMenu{entries}
	if err := conn.Export(menu, trayMenuPath, trayMenuIface); err != nil {
		return err
	}
	return exportTrayObject(conn, trayMenuPath, map[string]map[string]*prop.Prop{trayMenuIface: trayProperties(map[string]any{
		"Version": uint32(3), "TextDirection": "ltr", "Status": "normal", "IconThemePath": []string{},
	})}, []introspect.Interface{{Name: trayMenuIface, Methods: introspect.Methods(menu)}})
}

func trayProperties(values map[string]any) map[string]*prop.Prop {
	result := make(map[string]*prop.Prop, len(values))
	for key, value := range values {
		result[key] = &prop.Prop{Value: value}
	}
	return result
}

func exportTrayObject(conn *dbus.Conn, path dbus.ObjectPath, properties map[string]map[string]*prop.Prop, interfaces []introspect.Interface) error {
	p, err := prop.Export(conn, path, properties)
	if err != nil {
		return err
	}
	for i := range interfaces {
		interfaces[i].Properties = p.Introspection(interfaces[i].Name)
	}
	return conn.Export(introspect.NewIntrospectable(&introspect.Node{
		Name:       string(path),
		Interfaces: append(interfaces, introspect.IntrospectData, prop.IntrospectData),
	}), path, "org.freedesktop.DBus.Introspectable")
}

func watchDesktopTray(ctx context.Context, open func(), entries []trayEntry, available func(bool)) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		available(false)
		return
	}
	defer conn.Close()
	if err := exportTray(conn, open, entries); err != nil {
		available(false)
		return
	}
	name := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	if reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		available(false)
		return
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	for _, watcher := range trayWatchers {
		_ = conn.AddMatchSignalContext(ctx,
			dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, watcher))
		_ = conn.AddMatchSignalContext(ctx, dbus.WithMatchInterface(watcher), dbus.WithMatchObjectPath(watcherPath))
		_ = conn.AddMatchSignalContext(ctx, dbus.WithMatchInterface("org.freedesktop.DBus.Properties"), dbus.WithMatchObjectPath(watcherPath), dbus.WithMatchArg(0, watcher))
	}
	var registered string
	var shown bool
	first := true
	for {
		lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		watcher := trayHost(lookupCtx, conn)
		if watcher != "" && watcher != registered {
			if err := conn.Object(watcher, watcherPath).CallWithContext(lookupCtx, watcher+".RegisterStatusNotifierItem", 0, name).Err; err == nil {
				registered = watcher
			}
		}
		ok := watcher != "" && registered == watcher
		if first || ok != shown {
			available(ok)
			first = false
			shown = ok
		}
		cancel()
		select {
		case s, alive := <-signals:
			if !alive {
				available(false)
				return
			}
			if s != nil && s.Name == trayDBusSignal {
				registered = ""
			}
		case <-ctx.Done():
			return
		}
	}
}
