//go:build !android

package main

import (
	"context"

	"github.com/godbus/dbus/v5"
)

const watcherPath = dbus.ObjectPath("/StatusNotifierWatcher")

var trayWatchers = []string{"org.kde.StatusNotifierWatcher", "org.freedesktop.StatusNotifierWatcher"}

func trayHost(ctx context.Context, conn *dbus.Conn) string {
	for _, name := range trayWatchers {
		var value dbus.Variant
		if err := conn.Object(name, watcherPath).CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, name, "IsStatusNotifierHostRegistered").Store(&value); err == nil && value.Value() == true {
			return name
		}
	}
	return ""
}

func sessionTrayAvailable(ctx context.Context) bool {
	conn, err := sessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	return trayHost(ctx, conn) != ""
}
