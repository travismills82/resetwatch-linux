//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ebitengine/purego"
	"github.com/go-gtk/gtk4"
)

const releaseHome = "https://github.com/travismills82/resetwatch-linux"

func (d *desktopWindow) about() gtk4.Widget {
	header := uiBox(true, 12, uiLabel("About ResetWatch", "resetwatch-headline"),
		uiButton("Back to dashboard", func() { d.show("dashboard") }))
	d.updateNotes = uiLabel("", "resetwatch-muted")
	gtkUI.labelWrap(d.updateNotes, 1)
	gtkUI.labelSelectable(d.updateNotes, 1)
	d.releaseLink = gtkUI.linkNew(releaseHome+"/releases", "View releases on GitHub")
	card := d.settings.card("Public announcement monitoring",
		uiLabel("ResetWatch "+version, "resetwatch-value"),
		uiLabel("Original ResetWatch by Simon Hirst. Distributed under the MIT License.", "resetwatch-muted"),
		uiBox(true, 8,
			gtkUI.linkNew("https://github.com/simon-hirst/resetwatch", "Upstream project"),
			gtkUI.linkNew(releaseHome, "Linux fork"),
		),
	)
	update := uiButton("Check for updates", func() {
		gtkUI.labelText(d.updateNotes, "Checking GitHub Releases…")
		go func() {
			notes, url := latestDesktopRelease(d.ctx)
			onGTK(func() {
				gtkUI.labelText(d.updateNotes, desktopText(notes))
				gtkUI.linkSetURI(d.releaseLink, url)
			})
		}()
	})
	updateCard := d.settings.card("Updates", uiBox(true, 8, update, d.releaseLink), d.updateNotes)
	body := uiBox(false, 12, header, card, updateCard)
	gtkUI.cssClass(body, "resetwatch-reading")
	return uiScroll(body)
}

func latestDesktopRelease(parent context.Context) (string, string) {
	fallback := releaseHome + "/releases"
	const unavailable = "GitHub Releases is unavailable. Try again later."
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/travismills82/resetwatch-linux/releases/latest", nil)
	if err != nil {
		return unavailable, fallback
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	hc := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := hc.Do(request)
	if err != nil {
		return unavailable, fallback
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return "There is no published stable release yet.", fallback
	}
	if response.StatusCode != http.StatusOK {
		return unavailable, fallback
	}
	var release struct {
		Tag  string `json:"tag_name"`
		Body string `json:"body"`
		URL  string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&release); err != nil || release.Tag == "" {
		return unavailable, fallback
	}
	if validURL(release.URL) && strings.HasPrefix(release.URL, fallback+"/tag/") {
		fallback = release.URL
	}
	text := "Installed v" + strings.TrimPrefix(version, "v") + "  •  Latest " + release.Tag
	if strings.TrimSpace(release.Body) != "" {
		body := []rune(release.Body)
		if len(body) > 4000 {
			body = append(body[:4000], '…')
		}
		text += "\n\n" + string(body)
	}
	return text, fallback
}

func (d *desktopWindow) exportHistory(format string) {
	if d.exportDialog == 0 {
		d.exportDialog = gtkUI.nativeSave("Export all announcements", d.window, 1, "Export", "Cancel")
		gtkUI.onSignal(d.exportDialog, "response", purego.NewCallback(func(_ uintptr, response int32, _ uintptr) {
			if response == -3 { // GTK_RESPONSE_ACCEPT
				d.writeHistory()
			}
		}), 0, 0, 0)
	}
	d.exportFormat = format
	gtkUI.chooserName(d.exportDialog, "resetwatch-history."+format)
	gtkUI.nativeShow(d.exportDialog)
}

func (d *desktopWindow) writeHistory() {
	file := gtkUI.chooserFile(d.exportDialog)
	if file == 0 {
		d.message("Choose a local file for the export.")
		return
	}
	path := gtkUI.filePath(file)
	gtkUI.unref(file)
	if !filepath.IsAbs(path) {
		d.message("Choose a local file for the export.")
		return
	}
	events, format := d.snapshot.Events, d.exportFormat
	go func() {
		err := writeDesktopHistory(path, format, events)
		onGTK(func() {
			switch {
			case errors.Is(err, os.ErrExist):
				d.message("A file with that name already exists. Choose a different name.")
			case err != nil:
				d.message("History could not be exported.")
			default:
				d.message("Announcement history exported.")
			}
		})
	}()
}

func writeDesktopHistory(path, format string, events []Event) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	switch format {
	case "json":
		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(events)
	case "csv":
		err = writeCSV(file, events)
	default:
		err = fmt.Errorf("unsupported export format")
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}
