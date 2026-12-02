//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var ntdll = syscall.NewLazyDLL("ntdll.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var adv = syscall.NewLazyDLL("advapi32.dll")

func proc(d *syscall.LazyDLL, n string) *syscall.LazyProc { return d.NewProc(n) }

//go:uintptrescapes
func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	r, _, _ := proc(d, n).Call(a...)
	return r
}
func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }
func w(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func wp(s string) uintptr { return ptr(w(s)) }
func send(h uintptr, m uint32, a, b uintptr) uintptr {
	return call(user, "SendMessageW", h, uintptr(m), a, b)
}
func set(h uintptr, s string) { call(user, "SetWindowTextW", h, wp(s)) }
func getText(h uintptr) string {
	n := call(user, "GetWindowTextLengthW", h)
	b := make([]uint16, n+1)
	call(user, "GetWindowTextW", h, ptr(&b[0]), n+1)
	return syscall.UTF16ToString(b)
}
func msg(s string) { call(user, "MessageBoxW", hwnd, wp(s), wp("ResetWatch"), 0x40) }
func openURL(s string) {
	if validURL(s) {
		call(shell, "ShellExecuteW", hwnd, wp("open"), wp(s), 0, 0, 1)
	}
}
func check(h uintptr, b bool) {
	var v uintptr
	if b {
		v = 1
	}
	send(h, 0xF1, v, 0)
}
func checked(h uintptr) bool { return send(h, 0xF0, 0, 0) == 1 }
func put16(dst []uint16, s string) {
	for i := range dst {
		dst[i] = 0
	}
	r := utf16.Encode([]rune(strings.ReplaceAll(s, "\x00", "")))
	if len(r) >= len(dst) {
		r = r[:len(dst)-1]
	}
	copy(dst, r)
}

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }
type message struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type wc struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
	IconSm                             uintptr
}
type notify struct {
	Size                uint32
	Hwnd                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Timeout             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

const (
	wmCommand  = 0x111
	wmSize     = 5
	wmClose    = 0x10
	wmDestroy  = 2
	wmTimer    = 0x113
	wmTray     = 0x8001
	wmResult   = 0x8002
	wmPush     = 0x8003
	idList     = 100
	idFilter   = 101
	idRefresh  = 102
	idOpen     = 103
	idSave     = 104
	idTest     = 105
	idCodex    = 106
	idClaude   = 107
	idExit     = 108
	idSettings = 109
	idCopy     = 110
	idShow     = 111
)

var hwnd, instance, font, boldFont, appIcon uintptr
var controls = map[string]uintptr{}
var cfg Config
var state State
var shown []Event
var busy bool
var windowsMonitor = newMonitor()
var lastAttempt time.Time
var statuses = map[string]string{}
var results = make(chan []FeedResult, 1)
var pushResults = make(chan string, 128)
var settingsVisible bool
var taskbarCreated uintptr
var trayOK bool
var mutex uintptr

func makeFont(size, weight uintptr) uintptr {
	return call(gdi, "CreateFontW", uintptr(-int(size)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, wp("Segoe UI"))
}
func ctl(name, class, text string, id int, style, ex uintptr) uintptr {
	h := call(user, "CreateWindowExW", ex, wp(class), wp(text), 0x50000000|style, 0, 0, 10, 10, hwnd, uintptr(id), instance, 0)
	controls[name] = h
	send(h, 0x30, font, 1)
	return h
}
func label(n, t string)          { ctl(n, "STATIC", t, 0, 0, 0) }
func button(n, t string, id int) { ctl(n, "BUTTON", t, id, 0x10000, 0) }
func box(n, t string)            { ctl(n, "BUTTON", t, 0, 0x10003, 0) }
func edit(n, t string)           { ctl(n, "EDIT", t, 0, 0x10080, 0x200) }
func move(n string, x, y, w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	call(user, "MoveWindow", controls[n], uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}
func show(n string, b bool) {
	var cmd uintptr
	if b {
		cmd = 5
	}
	call(user, "ShowWindow", controls[n], cmd)
}

var settingsNames = []string{"settingsTitle", "intervalLabel", "interval", "desktop", "push", "news", "regular", "banked", "other", "startup", "serverLabel", "server", "topicLabel", "topic", "save", "test", "copy", "hint"}

func initControls() {
	label("title", "ResetWatch  |  Codex & Claude")
	send(controls["title"], 0x30, boldFont, 1)
	label("summary", "Loading local history...")
	label("status", "Starting monitoring...")
	button("refresh", "Refresh now", idRefresh)
	button("settings", "Settings", idSettings)
	button("exit", "Quit", idExit)
	ctl("filter", "COMBOBOX", "", idFilter, 0x10003|0x200000, 0)
	for _, s := range []string{"All events", "Resets only", "Banked resets", "Upcoming resets", "Announcements / limit changes", "Company news", "Codex / OpenAI", "Claude / Anthropic"} {
		send(controls["filter"], 0x143, 0, wp(s))
	}
	send(controls["filter"], 0x14E, 0, 0)
	ctl("list", "LISTBOX", "", idList, 0x10000|0x200000|0x100|1, 0x200)
	ctl("detail", "EDIT", "Select an announcement to read it here.", 0, 0x10000|0x200000|0x4|0x40|0x800, 0x200)
	button("open", "Open original announcement", idOpen)
	button("codex", "codex-resets.com", idCodex)
	button("claude", "claude-resets.com", idClaude)
	label("footer", "Public announcements only. Closing the window keeps monitoring in the tray.")
	label("settingsTitle", "Notification settings")
	send(controls["settingsTitle"], 0x30, boldFont, 1)
	label("intervalLabel", "Poll interval (seconds)")
	edit("interval", strconv.Itoa(cfg.Interval))
	box("desktop", "Windows notifications")
	box("push", "ntfy phone notifications")
	box("news", "Company news feeds")
	box("regular", "Regular resets")
	box("banked", "Banked + expiry alerts")
	box("other", "Upcoming / other announcements")
	box("startup", "Start with Windows (tray)")
	label("serverLabel", "ntfy server")
	edit("server", cfg.Server)
	label("topicLabel", "ntfy topic")
	edit("topic", cfg.Topic)
	button("save", "Save settings", idSave)
	button("test", "Send test alert", idTest)
	button("copy", "Copy topic URL", idCopy)
	label("hint", "Subscribe to the same topic in the ntfy phone app. Public topics are not private.")
	for n, v := range map[string]bool{"desktop": cfg.Desktop, "push": cfg.Push, "news": cfg.News, "regular": cfg.Regular, "banked": cfg.Banked, "other": cfg.Other, "startup": cfg.Startup} {
		check(controls[n], v)
	}
	for _, n := range settingsNames {
		show(n, false)
	}
}
func layout() {
	var r rect
	call(user, "GetClientRect", hwnd, ptr(&r))
	ww, hh := int(r.R), int(r.B)
	x := 16
	move("title", x, 12, ww-335, 30)
	move("refresh", ww-315, 12, 105, 30)
	move("settings", ww-204, 12, 100, 30)
	move("exit", ww-98, 12, 82, 30)
	move("summary", x, 48, ww-32, 42)
	move("status", x, 93, ww-32, 42)
	move("footer", x, hh-29, ww-32, 25)
	if settingsVisible {
		for _, n := range []string{"filter", "list", "detail", "open", "codex", "claude"} {
			show(n, false)
		}
		for _, n := range settingsNames {
			show(n, true)
		}
		move("settingsTitle", x, 142, ww-32, 30)
		move("intervalLabel", x, 181, 190, 25)
		move("interval", 210, 178, 100, 26)
		col := ww / 2
		move("desktop", x, 220, col-20, 28)
		move("push", col, 220, col-20, 28)
		move("regular", x, 255, col-20, 28)
		move("banked", col, 255, col-20, 28)
		move("other", x, 290, col-20, 28)
		move("news", col, 290, col-20, 28)
		move("startup", x, 325, col-20, 28)
		move("serverLabel", x, 372, 130, 24)
		move("server", 145, 368, ww-161, 28)
		move("topicLabel", x, 412, 130, 24)
		move("topic", 145, 408, ww-161, 28)
		move("hint", x, 450, ww-32, 40)
		move("save", x, 495, 130, 34)
		move("test", 154, 495, 145, 34)
		move("copy", 307, 495, 145, 34)
	} else {
		for _, n := range settingsNames {
			show(n, false)
		}
		for _, n := range []string{"filter", "list", "detail", "open", "codex", "claude"} {
			show(n, true)
		}
		move("filter", x, 140, 250, 240)
		bottom := hh - 80
		top := 177
		listHeight := (bottom - top) * 57 / 100
		move("list", x, top, ww-32, listHeight)
		move("detail", x, top+listHeight+8, ww-32, bottom-top-listHeight-8)
		move("open", x, hh-71, 220, 32)
		move("codex", ww-342, hh-71, 158, 32)
		move("claude", ww-178, hh-71, 162, 32)
	}
}
func selected() (Event, bool) {
	i := int(send(controls["list"], 0x188, 0, 0))
	if i >= 0 && i < len(shown) {
		return shown[i], true
	}
	return Event{}, false
}
func details() {
	if e, ok := selected(); ok {
		d := e.title() + "\r\n" + e.Date.Local().Format("Mon, 2 Jan 2006 15:04 MST")
		if e.Scope != "" {
			d += "   |   Eligible: " + e.Scope
		}
		if !e.Expiry.IsZero() {
			d += "\r\nUsable until: " + e.Expiry.Local().Format("2 Jan 2006 15:04 MST")
		}
		d += "\r\n\r\n" + strings.ReplaceAll(strings.ReplaceAll(e.Text, "\r\n", "\n"), "\n", "\r\n") + "\r\n\r\n" + e.URL
		set(controls["detail"], d)
	} else {
		set(controls["detail"], "No announcements match this filter.")
	}
}
func render() {
	old, _ := selected()
	filter := int(send(controls["filter"], 0x147, 0, 0))
	shown = nil
	latest := map[string]time.Time{}
	for _, e := range state.Events {
		if e.Feed == "Schedule" && e.ID != state.Schedule {
			continue
		}
		if e.Kind == "Usage reset" || e.Kind == "Banked reset" {
			k := e.Provider + e.Kind
			if e.Date.After(latest[k]) {
				latest[k] = e.Date
			}
		}
		ok := true
		switch filter {
		case 1:
			ok = e.Kind == "Usage reset" || e.Kind == "Banked reset"
		case 2:
			ok = e.Kind == "Banked reset"
		case 3:
			ok = e.Kind == "Upcoming reset" || e.Kind == "Reset forecast"
		case 4:
			ok = e.Kind == "Announcement" || e.Kind == "Limit change"
		case 5:
			ok = isNews(e)
		case 6:
			ok = e.Provider == "Codex" || e.Provider == "OpenAI"
		case 7:
			ok = e.Provider == "Claude" || e.Provider == "Anthropic"
		}
		if ok {
			shown = append(shown, e)
		}
	}
	sort.Slice(shown, func(i, j int) bool {
		if shown[i].Kind == "Upcoming reset" && shown[j].Kind != "Upcoming reset" {
			return true
		}
		if shown[j].Kind == "Upcoming reset" && shown[i].Kind != "Upcoming reset" {
			return false
		}
		if shown[i].Date.Equal(shown[j].Date) {
			return shown[i].ID < shown[j].ID
		}
		return shown[i].Date.After(shown[j].Date)
	})
	send(controls["list"], 0xB, 0, 0)
	send(controls["list"], 0x184, 0, 0)
	sel := 0
	for i, e := range shown {
		txt := e.Date.Local().Format("02 Jan 15:04") + "   |   " + e.Provider + "   |   " + e.Kind + "   |   " + strings.Join(strings.Fields(e.Text), " ")
		send(controls["list"], 0x180, 0, wp(txt))
		if e.ID == old.ID {
			sel = i
		}
	}
	if len(shown) > 0 {
		send(controls["list"], 0x186, uintptr(sel), 0)
	}
	send(controls["list"], 0xB, 1, 0)
	call(user, "InvalidateRect", controls["list"], 0, 1)
	details()
	f := func(k string) string {
		if latest[k].IsZero() {
			return "-"
		}
		return latest[k].Local().Format("2 Jan 15:04")
	}
	s := "Codex  |  Last reset: " + f("CodexUsage reset") + "   Banked: " + f("CodexBanked reset") + "\r\nClaude  |  Last reset: " + f("ClaudeUsage reset") + "   Banked: " + f("ClaudeBanked reset")
	set(controls["summary"], s)
}
func status() {
	p := []string{}
	for _, n := range []string{"Codex", "Claude", "Schedule", "OpenAI news", "Anthropic news", "ntfy", "Storage"} {
		if v := statuses[n]; v != "" {
			p = append(p, n+": "+v)
		}
	}
	s := strings.Join(p, "   |   ")
	if busy {
		s = "Checking sources...  " + s
	}
	if s == "" {
		s = "Waiting for first check"
	}
	set(controls["status"], s)
}
func begin() {
	if busy {
		return
	}
	busy = true
	lastAttempt = time.Now()
	status()
	c := cfg
	snapshot, started := state, lastAttempt
	go func() {
		results <- windowsMonitor.poll(context.Background(), c, snapshot, started.UTC())
		call(user, "PostMessageW", hwnd, wmResult, 0, 0)
	}()
}
func persist() {
	if e := save("state.json", state); e != nil {
		statuses["Storage"] = e.Error()
	} else {
		delete(statuses, "Storage")
	}
}
func finish() {
	r := <-results
	busy = false
	now := time.Now()
	for _, x := range r {
		if x.Err != nil {
			statuses[x.Name] = x.Err.Error()
		} else {
			statuses[x.Name] = "OK " + now.Format("15:04")
		}
	}
	alerts := applyPoll(&state, cfg, r, now)
	persist()
	render()
	status()
	notifyEvents(alerts)
}
func trayData() notify {
	n := notify{Hwnd: hwnd, ID: 1, Flags: 7, Callback: wmTray, Icon: appIcon}
	n.Size = uint32(unsafe.Sizeof(n))
	put16(n.Tip[:], "ResetWatch - Codex & Claude")
	return n
}
func addTray() { n := trayData(); trayOK = call(shell, "Shell_NotifyIconW", 0, ptr(&n)) != 0 }
func desktop(title, body string) {
	if !trayOK {
		addTray()
	}
	n := trayData()
	n.Flags = 0x10
	put16(n.Title[:], title)
	put16(n.Info[:], body)
	n.InfoFlags = 1
	n.Timeout = 10000
	call(shell, "Shell_NotifyIconW", 1, ptr(&n))
}
func pushAsync(c Config, a []Event) {
	go func() {
		failed := []string{}
		for _, e := range a {
			if err := sendPush(c, e.title(), e.Text, e.URL); err != nil {
				failed = append(failed, err.Error())
			}
		}
		s := "sent " + strconv.Itoa(len(a)) + " alert(s)"
		if len(failed) > 0 {
			s = fmt.Sprintf("%d failed: %s", len(failed), failed[0])
		}
		pushResults <- s
		call(user, "PostMessageW", hwnd, wmPush, 0, 0)
	}()
}
func notifyEvents(a []Event) {
	if len(a) == 0 {
		return
	}
	if cfg.Desktop {
		if len(a) == 1 {
			desktop(a[0].title(), a[0].Text)
		} else {
			desktop(fmt.Sprintf("ResetWatch - %d new/updated events", len(a)), a[len(a)-1].title()+": "+a[len(a)-1].Text)
		}
	}
	if cfg.Push {
		pushAsync(cfg, a)
	}
}
func startup(enabled bool) error {
	var k uintptr
	res := call(adv, "RegOpenKeyExW", 0x80000001, wp(`Software\Microsoft\Windows\CurrentVersion\Run`), 0, 0x2, ptr(&k))
	if res != 0 {
		return fmt.Errorf("startup registry: %d", res)
	}
	defer call(adv, "RegCloseKey", k)
	if !enabled {
		res = call(adv, "RegDeleteValueW", k, wp("ResetWatch"))
		if res == 0 || res == 2 {
			return nil
		}
		return fmt.Errorf("startup registry: %d", res)
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	v, _ := syscall.UTF16FromString(`"` + exe + `" -tray`)
	res = call(adv, "RegSetValueExW", k, wp("ResetWatch"), 0, 1, ptr(&v[0]), uintptr(len(v)*2))
	if res != 0 {
		return fmt.Errorf("startup registry: %d", res)
	}
	return nil
}
func readSettings() (Config, error) {
	c := cfg
	v, e := strconv.Atoi(strings.TrimSpace(getText(controls["interval"])))
	if e != nil || v < 30 || v > 86400 {
		return c, fmt.Errorf("Interval must be 30 to 86400 seconds.")
	}
	c.Interval = v
	c.Server = strings.TrimSpace(getText(controls["server"]))
	c.Topic = strings.TrimSpace(getText(controls["topic"]))
	c.Desktop = checked(controls["desktop"])
	c.Push = checked(controls["push"])
	c.News = checked(controls["news"])
	c.Regular = checked(controls["regular"])
	c.Banked = checked(controls["banked"])
	c.Other = checked(controls["other"])
	c.Startup = checked(controls["startup"])
	if c.Push {
		e = validatePush(c)
	}
	return c, e
}
func saveSettings() {
	c, e := readSettings()
	if e != nil {
		msg(e.Error())
		return
	}
	if c.Startup != cfg.Startup {
		if e = startup(c.Startup); e != nil {
			msg(e.Error())
			return
		}
	}
	if e = save("config.json", c); e != nil {
		msg(e.Error())
		return
	}
	cfg = c
	settingsVisible = false
	set(controls["settings"], "Settings")
	layout()
	begin()
}
func copyTopic() {
	s := strings.TrimRight(getText(controls["server"]), "/") + "/" + getText(controls["topic"])
	if call(user, "OpenClipboard", hwnd) == 0 {
		return
	}
	defer call(user, "CloseClipboard")
	call(user, "EmptyClipboard")
	b, _ := syscall.UTF16FromString(s)
	m := call(kernel, "GlobalAlloc", 2, uintptr(len(b)*2))
	if m == 0 {
		return
	}
	p := call(kernel, "GlobalLock", m)
	if p == 0 {
		call(kernel, "GlobalFree", m)
		return
	}
	if len(b) != 0 {
		call(ntdll, "RtlMoveMemory", p, ptr(&b[0]), uintptr(len(b)*2))
		runtime.KeepAlive(b)
	}
	call(kernel, "GlobalUnlock", m)
	if call(user, "SetClipboardData", 13, m) == 0 {
		call(kernel, "GlobalFree", m)
		return
	}
	msg("Topic URL copied.")
}
func showWindow() { call(user, "ShowWindow", hwnd, 9); call(user, "SetForegroundWindow", hwnd) }
func trayMenu() {
	p := point{}
	call(user, "GetCursorPos", ptr(&p))
	m := call(user, "CreatePopupMenu")
	defer call(user, "DestroyMenu", m)
	for _, v := range []struct {
		id uintptr
		s  string
	}{{idShow, "Open ResetWatch"}, {idRefresh, "Refresh now"}, {idExit, "Quit"}} {
		call(user, "AppendMenuW", m, 0, v.id, wp(v.s))
	}
	call(user, "SetForegroundWindow", hwnd)
	v := call(user, "TrackPopupMenu", m, 0x100|2, uintptr(p.X), uintptr(p.Y), 0, hwnd, 0)
	switch v {
	case idShow:
		showWindow()
	case idRefresh:
		begin()
	case idExit:
		call(user, "DestroyWindow", hwnd)
	}
	call(user, "PostMessageW", hwnd, 0, 0, 0)
}
func wnd(h uintptr, m uint32, a, b uintptr) uintptr {
	if uintptr(m) == taskbarCreated && taskbarCreated != 0 {
		addTray()
		return 0
	}
	switch m {
	case wmSize:
		if controls["title"] != 0 {
			layout()
		}
	case 0x24: // WM_GETMINMAXINFO
		if b != 0 {
			// MINMAXINFO has three POINTs before ptMinTrackSize.
			minTrackSize := point{X: 780, Y: 650}
			call(ntdll, "RtlMoveMemory", b+3*unsafe.Sizeof(point{}), ptr(&minTrackSize), unsafe.Sizeof(minTrackSize))
			runtime.KeepAlive(&minTrackSize)
		}
		return 0
	case wmClose:
		if trayOK {
			call(user, "ShowWindow", h, 0)
		} else {
			call(user, "DestroyWindow", h)
		}
		return 0
	case wmDestroy:
		n := trayData()
		call(shell, "Shell_NotifyIconW", 2, ptr(&n))
		call(user, "PostQuitMessage", 0)
		return 0
	case wmTimer:
		if !busy && time.Since(lastAttempt) >= pollInterval(cfg) {
			begin()
		}
		return 0
	case wmResult:
		finish()
		return 0
	case wmPush:
		statuses["ntfy"] = <-pushResults
		status()
		return 0
	case wmTray:
		switch uint32(b) {
		case 0x202, 0x203, 0x405:
			showWindow()
		case 0x205, 0x7B:
			trayMenu()
		}
		return 0
	case wmCommand:
		id := a & 0xffff
		code := (a >> 16) & 0xffff
		switch id {
		case idList:
			if code == 1 {
				details()
			} else if code == 2 {
				if e, ok := selected(); ok {
					openURL(e.URL)
				}
			}
		case idFilter:
			if code == 1 {
				render()
			}
		case idRefresh:
			begin()
		case idOpen:
			if e, ok := selected(); ok {
				openURL(e.URL)
			}
		case idCodex:
			openURL(codexSite)
		case idClaude:
			openURL(claudeSite)
		case idExit:
			call(user, "DestroyWindow", hwnd)
		case idSettings:
			settingsVisible = !settingsVisible
			if settingsVisible {
				set(controls["settings"], "Dashboard")
			} else {
				set(controls["settings"], "Settings")
			}
			layout()
		case idSave:
			saveSettings()
		case idCopy:
			copyTopic()
		case idTest:
			c, e := readSettings()
			if e != nil {
				msg(e.Error())
				break
			}
			if !c.Desktop && !c.Push {
				msg("Enable at least one notification channel first.")
				break
			}
			if c.Desktop {
				desktop("ResetWatch - Test notification", "Desktop notifications are enabled.")
			}
			if c.Push {
				pushAsync(c, []Event{{Provider: "ResetWatch", Kind: "Test notification", Text: "Phone notifications are working!", URL: "https://ntfy.sh"}})
			}
		}
		return 0
	}
	return call(user, "DefWindowProcW", h, uintptr(m), a, b)
}
func main() {
	runtime.LockOSThread()
	var err error
	mutex, _, err = proc(kernel, "CreateMutexW").Call(0, 0, wp(`Local\ResetWatchSingleInstance`))
	if mutex == 0 {
		return
	}
	if err == syscall.Errno(183) {
		h := call(user, "FindWindowW", wp("ResetWatchWindow"), 0)
		if h != 0 {
			call(user, "ShowWindow", h, 9)
			call(user, "SetForegroundWindow", h)
		}
		return
	}
	defer call(kernel, "CloseHandle", mutex)
	call(user, "SetProcessDPIAware")
	cfg = defaults()
	load("config.json", &cfg)
	if cfg.Interval < 30 || cfg.Interval > 86400 {
		cfg.Interval = defaultInterval
	}
	if cfg.Server == "" {
		cfg.Server = "https://ntfy.sh"
	}
	if cfg.Topic == "" {
		cfg.Topic = defaults().Topic
	}
	state = newState()
	load("state.json", &state)
	state.normalize()
	if e := save("config.json", cfg); e != nil {
		statuses["Storage"] = e.Error()
	}
	instance = call(kernel, "GetModuleHandleW", 0)
	font = makeFont(17, 400)
	boldFont = makeFont(23, 600)
	appIcon = call(user, "LoadIconW", 0, 32512)
	class := w("ResetWatchWindow")
	c := wc{Style: 3, WndProc: syscall.NewCallback(wnd), Instance: instance, Icon: appIcon, IconSm: appIcon, Cursor: call(user, "LoadCursorW", 0, 32512), Background: 16, Class: class}
	c.Size = uint32(unsafe.Sizeof(c))
	if call(user, "RegisterClassExW", ptr(&c)) == 0 {
		return
	}
	taskbarCreated = call(user, "RegisterWindowMessageW", wp("TaskbarCreated"))
	hwnd = call(user, "CreateWindowExW", 0, ptr(class), wp("ResetWatch - AI usage reset alerts"), 0x00CF0000, 0x80000000, 0x80000000, 1060, 760, 0, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	initControls()
	layout()
	render()
	addTray()
	hidden := len(os.Args) > 1 && os.Args[1] == "-tray"
	if !hidden || !trayOK {
		showWindow()
	}
	call(user, "SetTimer", hwnd, 1, 1000, 0)
	begin()
	var m message
	for {
		v := int32(call(user, "GetMessageW", ptr(&m), 0, 0, 0))
		if v <= 0 {
			break
		}
		call(user, "TranslateMessage", ptr(&m))
		call(user, "DispatchMessageW", ptr(&m))
	}
}
