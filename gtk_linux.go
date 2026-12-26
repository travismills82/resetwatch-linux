//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/go-gtk/gtk4"
)

// This small bridge covers application activation and layout APIs that the
// project's GTK binding does not expose. Each GTK call runs on the UI thread.
type gtkBridge struct {
	applicationNew    func(string, uint32) uintptr
	applicationRun    func(uintptr, int32, uintptr) int32
	applicationHold   func(uintptr)
	applicationQuit   func(uintptr)
	windowNew         func(uintptr) gtk4.Widget
	windowDestroy     func(gtk4.Widget)
	windowSetIcon     func(gtk4.Widget, string)
	windowSetTitlebar func(gtk4.Widget, gtk4.Widget)
	headerNew         func() gtk4.Widget
	headerTitle       func(gtk4.Widget, gtk4.Widget)
	headerPackStart   func(gtk4.Widget, gtk4.Widget)
	headerPackEnd     func(gtk4.Widget, gtk4.Widget)
	gtkSettings       func() uintptr
	gtkResetProperty  func(uintptr, string)
	setSetting        func(uintptr, string, string, uintptr)
	boxNew            func(int32, int32) gtk4.Widget
	homogeneous       func(gtk4.Widget, int32)
	hexpand           func(gtk4.Widget, int32)
	vexpand           func(gtk4.Widget, int32)
	valign            func(gtk4.Widget, int32)
	sensitive         func(gtk4.Widget, int32)
	cssClass          func(gtk4.Widget, string)
	removeCSSClass    func(gtk4.Widget, string)
	imageFromIconName func(string) gtk4.Widget
	tooltip           func(gtk4.Widget, string)
	styleContext      func(gtk4.Widget) uintptr
	lookupColor       func(uintptr, string, *[4]float32) int32
	labelText         func(gtk4.Widget, string)
	labelXalign       func(gtk4.Widget, float32)
	labelWrap         func(gtk4.Widget, int32)
	labelEllipsize    func(gtk4.Widget, int32)
	labelSelectable   func(gtk4.Widget, int32)
	labelMnemonic     func(gtk4.Widget, gtk4.Widget)
	searchPlaceholder func(gtk4.Widget, string)
	stackNew          func() gtk4.Widget
	stackAdd          func(gtk4.Widget, gtk4.Widget, string) uintptr
	stackShow         func(gtk4.Widget, string)
	scrolledNew       func() gtk4.Widget
	scrolledChild     func(gtk4.Widget, gtk4.Widget)
	scrolledPolicy    func(gtk4.Widget, int32, int32)
	publisherDisplay  func() uintptr
	clipboard         func(gtk4.Widget) uintptr
	clipboardText     func(uintptr, string)
	linkNew           func(string, string) gtk4.Widget
	linkSetURI        func(gtk4.Widget, string)
	widgetNative      func(gtk4.Widget) uintptr
	surface           func(uintptr) uintptr
	toplevelState     func(uintptr) uint32
	cssNew            func() uintptr
	cssLoad           func(uintptr, string, int64)
	cssAdd            func(uintptr, uintptr, uint32)
	onSignal          func(uintptr, string, uintptr, uintptr, uintptr, int32) uint64
	disconnect        func(uintptr, uint64)
	idleAdd           func(uintptr, uintptr) uint32
	timeoutAddSeconds func(uint32, uintptr, uintptr) uint32
	sourceRemove      func(uint32) int32
	unref             func(uintptr)
	nativeSave        func(string, gtk4.Widget, int32, string, string) uintptr
	nativeShow        func(uintptr)
	chooserFile       func(uintptr) uintptr
	chooserName       func(uintptr, string)
	filePath          func(uintptr) string
	calendarClear     func(gtk4.Widget)
	calendarMark      func(gtk4.Widget, uint32)
}

var gtkUI gtkBridge
var gtkWork = make(chan func(), 64)
var gtkWorkOnce sync.Once
var gtkWorkCallback uintptr
var gtkWorkMu sync.Mutex
var gtkWorkPending bool

func loadGTKBridge() error {
	handles := make(map[string]uintptr, 4)
	for _, name := range []string{"libgtk-4.so.1", "libgio-2.0.so.0", "libgobject-2.0.so.0", "libglib-2.0.so.0"} {
		handle, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			return fmt.Errorf("load %s: %w", name, err)
		}
		handles[name] = handle
	}
	gtk := handles["libgtk-4.so.1"]
	gio := handles["libgio-2.0.so.0"]
	object := handles["libgobject-2.0.so.0"]
	glib := handles["libglib-2.0.so.0"]
	for _, b := range []struct {
		lib    uintptr
		fn     any
		symbol string
	}{
		{gtk, &gtkUI.applicationNew, "gtk_application_new"},
		{gio, &gtkUI.applicationRun, "g_application_run"},
		{gio, &gtkUI.applicationHold, "g_application_hold"},
		{gio, &gtkUI.applicationQuit, "g_application_quit"},
		{gtk, &gtkUI.windowNew, "gtk_application_window_new"},
		{gtk, &gtkUI.windowDestroy, "gtk_window_destroy"},
		{gtk, &gtkUI.windowSetIcon, "gtk_window_set_icon_name"},
		{gtk, &gtkUI.windowSetTitlebar, "gtk_window_set_titlebar"},
		{gtk, &gtkUI.headerNew, "gtk_header_bar_new"},
		{gtk, &gtkUI.headerTitle, "gtk_header_bar_set_title_widget"},
		{gtk, &gtkUI.headerPackStart, "gtk_header_bar_pack_start"},
		{gtk, &gtkUI.headerPackEnd, "gtk_header_bar_pack_end"},
		{gtk, &gtkUI.gtkSettings, "gtk_settings_get_default"},
		{gtk, &gtkUI.gtkResetProperty, "gtk_settings_reset_property"},
		{object, &gtkUI.setSetting, "g_object_set"},
		{gtk, &gtkUI.boxNew, "gtk_box_new"},
		{gtk, &gtkUI.homogeneous, "gtk_box_set_homogeneous"},
		{gtk, &gtkUI.hexpand, "gtk_widget_set_hexpand"},
		{gtk, &gtkUI.vexpand, "gtk_widget_set_vexpand"},
		{gtk, &gtkUI.valign, "gtk_widget_set_valign"},
		{gtk, &gtkUI.sensitive, "gtk_widget_set_sensitive"},
		{gtk, &gtkUI.cssClass, "gtk_widget_add_css_class"},
		{gtk, &gtkUI.removeCSSClass, "gtk_widget_remove_css_class"},
		{gtk, &gtkUI.imageFromIconName, "gtk_image_new_from_icon_name"},
		{gtk, &gtkUI.tooltip, "gtk_widget_set_tooltip_text"},
		{gtk, &gtkUI.styleContext, "gtk_widget_get_style_context"},
		{gtk, &gtkUI.lookupColor, "gtk_style_context_lookup_color"},
		{gtk, &gtkUI.labelText, "gtk_label_set_text"},
		{gtk, &gtkUI.labelXalign, "gtk_label_set_xalign"},
		{gtk, &gtkUI.labelWrap, "gtk_label_set_wrap"},
		{gtk, &gtkUI.labelEllipsize, "gtk_label_set_ellipsize"},
		{gtk, &gtkUI.labelSelectable, "gtk_label_set_selectable"},
		{gtk, &gtkUI.labelMnemonic, "gtk_label_set_mnemonic_widget"},
		{gtk, &gtkUI.searchPlaceholder, "gtk_entry_set_placeholder_text"},
		{gtk, &gtkUI.stackNew, "gtk_stack_new"},
		{gtk, &gtkUI.stackAdd, "gtk_stack_add_named"},
		{gtk, &gtkUI.stackShow, "gtk_stack_set_visible_child_name"},
		{gtk, &gtkUI.scrolledNew, "gtk_scrolled_window_new"},
		{gtk, &gtkUI.scrolledChild, "gtk_scrolled_window_set_child"},
		{gtk, &gtkUI.scrolledPolicy, "gtk_scrolled_window_set_policy"},
		{gtk, &gtkUI.publisherDisplay, "gdk_display_get_default"},
		{gtk, &gtkUI.clipboard, "gtk_widget_get_clipboard"},
		{gtk, &gtkUI.clipboardText, "gdk_clipboard_set_text"},
		{gtk, &gtkUI.linkNew, "gtk_link_button_new_with_label"},
		{gtk, &gtkUI.linkSetURI, "gtk_link_button_set_uri"},
		{gtk, &gtkUI.widgetNative, "gtk_widget_get_native"},
		{gtk, &gtkUI.surface, "gtk_native_get_surface"},
		{gtk, &gtkUI.toplevelState, "gdk_toplevel_get_state"},
		{gtk, &gtkUI.cssNew, "gtk_css_provider_new"},
		{gtk, &gtkUI.cssLoad, "gtk_css_provider_load_from_data"},
		{gtk, &gtkUI.cssAdd, "gtk_style_context_add_provider_for_display"},
		{object, &gtkUI.onSignal, "g_signal_connect_data"},
		{object, &gtkUI.disconnect, "g_signal_handler_disconnect"},
		{glib, &gtkUI.idleAdd, "g_idle_add"},
		{glib, &gtkUI.timeoutAddSeconds, "g_timeout_add_seconds"},
		{glib, &gtkUI.sourceRemove, "g_source_remove"},
		{object, &gtkUI.unref, "g_object_unref"},
		{gtk, &gtkUI.nativeSave, "gtk_file_chooser_native_new"},
		{gtk, &gtkUI.nativeShow, "gtk_native_dialog_show"},
		{gtk, &gtkUI.chooserFile, "gtk_file_chooser_get_file"},
		{gtk, &gtkUI.chooserName, "gtk_file_chooser_set_current_name"},
		{gio, &gtkUI.filePath, "g_file_peek_path"},
		{gtk, &gtkUI.calendarClear, "gtk_calendar_clear_marks"},
		{gtk, &gtkUI.calendarMark, "gtk_calendar_mark_day"},
	} {
		symbol, err := purego.Dlsym(b.lib, b.symbol)
		if err != nil {
			return fmt.Errorf("GTK symbol %s: %w", b.symbol, err)
		}
		purego.RegisterFunc(b.fn, symbol)
	}
	return nil
}

// GTK's binding allocates a native trampoline for each IdleAdd. Keep one
// reusable idle source so days of dashboard updates have a fixed callback cost.
func onGTK(fn func()) {
	gtkWorkOnce.Do(func() {
		gtkWorkCallback = purego.NewCallback(func(_ uintptr) int32 {
			gtkWorkMu.Lock()
			select {
			case work := <-gtkWork:
				gtkWorkMu.Unlock()
				work()
				return 1
			default:
				gtkWorkPending = false
				gtkWorkMu.Unlock()
				return 0
			}
		})
	})
	gtkWork <- fn
	gtkWorkMu.Lock()
	defer gtkWorkMu.Unlock()
	if !gtkWorkPending {
		gtkWorkPending = true
		gtkUI.idleAdd(gtkWorkCallback, 0)
	}
}

func uiBox(horizontal bool, spacing int32, children ...gtk4.Widget) gtk4.Widget {
	orientation := int32(1)
	if horizontal {
		orientation = 0
	}
	box := gtkUI.boxNew(orientation, spacing)
	for _, child := range children {
		box.Append(child)
	}
	return box
}

func uiLabel(text string, styles ...string) gtk4.Widget {
	widget := gtk4.LabelNew(text)
	gtkUI.labelXalign(widget, 0)
	for _, style := range styles {
		gtkUI.cssClass(widget, style)
	}
	return widget
}

func uiButton(text string, clicked func()) gtk4.Widget {
	widget := gtk4.ButtonNewWithLabel(text)
	widget.Connect("clicked", clicked)
	return widget
}

func uiSwitch(text string) gtk4.Widget {
	return gtk4.CheckButtonNewWithLabel(text)
}

func uiScroll(child gtk4.Widget) gtk4.Widget {
	scroll := gtkUI.scrolledNew()
	gtkUI.scrolledPolicy(scroll, 2, 1) // never horizontal, automatic vertical
	gtkUI.scrolledChild(scroll, child)
	return scroll
}
