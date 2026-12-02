package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const codexSite = "https://codex-resets.com/"
const claudeSite = "https://claude-resets.com/?lang=en"
const codexAPI = "https://codex-resets.com/api/v1/resets"
const codexStatusAPI = "https://codex-resets.com/api/v1/status"
const claudeAPI = "https://claude-resets.com/api/resets"
const openaiRSS = "https://openai.com/news/rss.xml"
const anthropicRSS = "https://raw.githubusercontent.com/alan-turing-institute/ai-rss-feeds/refs/heads/main/feeds/anthropic-news.xml"

func validURL(s string) bool {
	if len(s) > 4096 || strings.ContainsAny(s, "\\") || strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) >= 0 {
		return false
	}
	u, e := url.Parse(s)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

func date(s string) time.Time {
	s = strings.TrimSpace(s)
	if t := exactTime(s); !t.IsZero() {
		return t
	}
	layouts := []string{time.RFC1123Z, time.RFC822Z, "Mon, 2 Jan 2006 15:04:05 -0700", "2006-01-02"}
	if strings.HasSuffix(s, " GMT") || strings.HasSuffix(s, " UTC") {
		layouts = append(layouts, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 MST")
	}
	for _, layout := range layouts {
		if t, e := time.Parse(layout, s); e == nil {
			return validDate(t)
		}
	}
	return time.Time{}
}

func validDate(t time.Time) time.Time {
	if t.Year() < 1970 || t.Year() > 2100 {
		return time.Time{}
	}
	return t.UTC()
}

// A deadline needs a date, a time and a timezone offset supplied by the source.
var fullDateTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$`)

func exactTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if !fullDateTime.MatchString(s) {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return validDate(t)
}

func field(s string, maxBytes int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
	if len(s) <= maxBytes {
		return s
	}
	for !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

func safeSource(s, fallback string) string {
	if strings.HasPrefix(s, "https://") && validURL(s) {
		return s
	}
	return fallback
}
func parseCodex(b []byte) ([]Event, string, error) {
	var p struct {
		Data []struct {
			ID        string `json:"id"`
			Type      string `json:"reset_type"`
			Date      string `json:"announced_at"`
			Text      string `json:"text"`
			ExpiresAt string `json:"expires_at"`
			Source    struct {
				Type string `json:"type"`
				URL  string `json:"url"`
			} `json:"source"`
		} `json:"data"`
		Pagination struct {
			More   bool   `json:"has_more"`
			Cursor string `json:"next_cursor"`
		} `json:"pagination"`
	}
	if e := json.Unmarshal(b, &p); e != nil {
		return nil, "", e
	}
	if p.Data == nil {
		return nil, "", errors.New("missing data array")
	}
	out := []Event{}
	for _, r := range p.Data {
		announcedAt := exactTime(r.Date)
		if r.ID == "" || len(r.ID) > 128 || announcedAt.IsZero() {
			continue
		}
		kind := "Announcement"
		switch strings.ToLower(r.Type) {
		case "regular", "reset":
			kind = "Usage reset"
		case "banked":
			kind = "Banked reset"
		case "policy", "limit_change":
			kind = "Limit change"
		}
		expiry := exactTime(r.ExpiresAt)
		if kind != "Banked reset" || !expiry.After(announcedAt) {
			expiry = time.Time{}
		}
		out = append(out, Event{
			ID: "codex:" + r.ID, Feed: "Codex", Provider: "Codex", Kind: kind,
			Text: field(r.Text, 2048), URL: safeSource(r.Source.URL, codexSite),
			Date: announcedAt, Expiry: expiry, Unverified: r.Source.Type == "observed",
		})
	}
	if len(p.Data) > 0 && len(out) == 0 {
		return nil, "", errors.New("no valid Codex records")
	}
	if !p.Pagination.More {
		return out, "", nil
	}
	if p.Pagination.Cursor == "" || len(p.Pagination.Cursor) > 2048 {
		return nil, "", errors.New("invalid Codex pagination cursor")
	}
	return out, p.Pagination.Cursor, nil
}
func parseClaude(b []byte) ([]Event, error) {
	var p struct {
		Providers map[string]struct {
			Events []struct{ ID, Date, Kind, ResetType, Scope, Note, URL, UsableUntil, Verification string }
		}
	}
	if e := json.Unmarshal(b, &p); e != nil {
		return nil, e
	}
	r, ok := p.Providers["claude"]
	if !ok || r.Events == nil {
		return nil, errors.New("missing Claude events")
	}
	out := []Event{}
	for _, x := range r.Events {
		announcedAt := date(x.Date)
		if x.ID == "" || len(x.ID) > 128 || announcedAt.IsZero() {
			continue
		}
		kind := "Announcement"
		switch {
		case strings.EqualFold(x.Kind, "policy"):
			kind = "Limit change"
		case strings.EqualFold(x.ResetType, "banked"):
			kind = "Banked reset"
		case strings.EqualFold(x.Kind, "reset"):
			kind = "Usage reset"
		}
		expiry := exactTime(x.UsableUntil)
		if kind != "Banked reset" || !expiry.After(announcedAt) {
			expiry = time.Time{}
		}
		unverified := x.Verification != "" && !strings.EqualFold(x.Verification, "curated")
		if unverified {
			expiry = time.Time{}
		}
		out = append(out, Event{
			ID: "claude:" + x.ID, Feed: "Claude", Provider: "Claude", Kind: kind,
			Text: field(x.Note, 2048), Scope: field(x.Scope, 128), URL: safeSource(x.URL, claudeSite),
			Date: announcedAt, Expiry: expiry, Unverified: unverified,
		})
	}
	if len(r.Events) > 0 && len(out) == 0 {
		return nil, errors.New("no valid Claude records")
	}
	return out, nil
}

type codexSchedule struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	AnnouncedAt  string `json:"announced_at"`
	ScheduledFor string `json:"scheduled_for"`
	Text         string `json:"text"`
	Source       struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"source"`
}

type codexWatch struct {
	ObservedAt     string `json:"observed_at"`
	ExpiresAt      string `json:"expires_at"`
	ForecastWindow string `json:"forecast_window"`
	Text           string `json:"text"`
	Source         struct {
		URL string `json:"url"`
	} `json:"source"`
}

func parseCodexStatus(b []byte) ([]Event, error) {
	var payload struct {
		Data struct {
			Scheduled json.RawMessage `json:"scheduled_reset"`
			Watch     json.RawMessage `json:"active_watch"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		return nil, err
	}
	if len(payload.Data.Scheduled) == 0 || len(payload.Data.Watch) == 0 {
		return nil, errors.New("missing Codex status fields")
	}
	var scheduled *codexSchedule
	if err := json.Unmarshal(payload.Data.Scheduled, &scheduled); err != nil {
		return nil, err
	}
	if scheduled != nil {
		announcedAt := exactTime(scheduled.AnnouncedAt)
		if scheduled.Status != "scheduled" || scheduled.ID == "" || len(scheduled.ID) > 128 || announcedAt.IsZero() {
			return nil, errors.New("invalid Codex scheduled reset")
		}
		timing := exactTime(scheduled.ScheduledFor)
		if !timing.After(announcedAt) {
			timing = time.Time{}
		}
		link := safeSource(scheduled.Source.URL, codexSite)
		identity := link
		if link == codexSite {
			identity = "codex:" + scheduled.ID
		}
		return []Event{{
			ID: "schedule:" + identity, Feed: "Schedule", Provider: "Codex", Kind: "Upcoming reset",
			Text: field(scheduled.Text, 2048), URL: link, Date: announcedAt,
			ScheduledAt: timing, TimingVerified: scheduled.Source.Type == "x_post" && xLink.FindString(link) == link && verifiedSchedule(scheduled.Text, timing),
			Unverified: scheduled.Source.Type == "observed",
		}}, nil
	}
	var watch *codexWatch
	if err := json.Unmarshal(payload.Data.Watch, &watch); err != nil {
		return nil, err
	}
	if watch == nil {
		return []Event{}, nil
	}
	observed, expires := exactTime(watch.ObservedAt), exactTime(watch.ExpiresAt)
	if observed.IsZero() || !expires.After(observed) {
		return nil, errors.New("invalid Codex reset forecast")
	}
	link := safeSource(watch.Source.URL, codexSite)
	return []Event{{
		ID: "watch:" + digest(link+"\n"+watch.ObservedAt), Feed: "Schedule",
		Provider: "Codex", Kind: "Reset forecast", Text: field(watch.Text, 2048),
		Scope: field(watch.ForecastWindow, 128), URL: link, Date: observed,
		Expiry: expires, Unverified: true,
	}}, nil
}

var exactAnnouncement = regexp.MustCompile(`(?i)\bat\s+(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2}))\b`)
var tentativeAnnouncement = regexp.MustCompile(`(?i)\b(?:about|approximate(?:ly)?|around|before|by|estimated?|expect(?:ed|ing)?|hopefully|target(?:ing)?|probably|aim(?:ing)?|no specific|within)\b`)

func verifiedSchedule(text string, scheduled time.Time) bool {
	if scheduled.IsZero() || tentativeAnnouncement.MatchString(text) {
		return false
	}
	match := exactAnnouncement.FindStringSubmatch(text)
	return len(match) == 2 && exactTime(match[1]).Equal(scheduled)
}

var tags = regexp.MustCompile(`(?s)<[^>]*>`)
var ws = regexp.MustCompile(`\s+`)

func clean(s string) string {
	return strings.TrimSpace(ws.ReplaceAllString(html.UnescapeString(tags.ReplaceAllString(s, " ")), " "))
}

// Keep the legacy HTML parser for endpoints that no longer serve structured status.
var heading = regexp.MustCompile(`(?is)<h[1-6]\b[^>]*>(.*?)</h[1-6]>`)
var anyHeading = regexp.MustCompile(`(?is)<h[1-6]\b[^>]*>`)
var xLink = regexp.MustCompile(`(?i)https://(?:www\.)?(?:x|twitter)\.com/[A-Za-z0-9_]+/status/[0-9]+`)
var absolute = regexp.MustCompile(`(?i)\b(?:By\s+)?(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun),?\s+[A-Za-z]{3,9}\s+\d{1,2},?\s+\d{1,2}:\d{2}\s+(?:UTC|GMT|PST|PDT|PT)\b`)

func parseSchedule(b []byte) ([]Event, error) {
	s := string(b)
	if !strings.Contains(strings.ToLower(s), "codex reset") {
		return nil, errors.New("unexpected Codex page")
	}
	var m []int
	var label string
	for _, candidate := range heading.FindAllStringSubmatchIndex(s, -1) {
		text := clean(s[candidate[2]:candidate[3]])
		switch strings.ToLower(text) {
		case "reset scheduled", "reset watch", "reset incoming":
			m = candidate
			label = text
		}
		if m != nil {
			break
		}
	}
	if m == nil {
		return []Event{}, nil
	}
	section := s[m[1]:]
	if n := anyHeading.FindStringIndex(section); n != nil {
		section = section[:n[0]]
	}
	if len(section) > 15000 {
		section = section[:15000]
	}
	link := xLink.FindString(section)
	if link == "" {
		return nil, errors.New("schedule banner has no source link")
	}
	body := clean(section)
	if deadline := absolute.FindString(body); deadline != "" {
		body = label + " - " + deadline
	} else {
		body = label + " - see original announcement for timing."
	}
	kind := "Upcoming reset"
	if strings.EqualFold(label, "Reset watch") {
		kind = "Reset forecast"
	}
	return []Event{{
		ID: "schedule:" + link, Feed: "Schedule", Provider: "Codex", Kind: kind,
		Text: body, URL: link, Unverified: kind == "Reset forecast",
	}}, nil
}

// News is identified by its article URL, not the mutable RSS headline.
// Strip common tracking parameters and equivalent URL variants, while
// retaining query parameters that may actually identify different articles.
func newsID(feed, link string) string {
	u, err := url.Parse(link)
	if err != nil || !validURL(link) {
		return feed + ":" + digest(link)
	}
	u.Scheme = "https"
	u.Host = strings.ToLower(u.Host)
	if u.Host == "www.openai.com" || u.Host == "www.anthropic.com" {
		u.Host = strings.TrimPrefix(u.Host, "www.")
	}
	u.Fragment = ""
	u.RawFragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	q := u.Query()
	for key := range q {
		k := strings.ToLower(key)
		if strings.HasPrefix(k, "utm_") || k == "fbclid" || k == "gclid" || k == "msclkid" {
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode()
	u.ForceQuery = false
	return feed + ":" + digest(u.String())
}

const modelName = `(?:GPT[-‐‑– ]?(?:[0-9]+(?:\.[0-9]+)*|oss)|OpenAI o[0-9]+(?:-mini)?|Claude (?:Opus|Sonnet|Haiku) [0-9]+(?:\.[0-9]+)*)`

var releaseTitle = regexp.MustCompile(`(?i)^(?:introducing|announcing|meet) (?:our new )?` + modelName + `\b`)
var availabilityTitle = regexp.MustCompile(`(?i)^` + modelName + `(?: (?:Astra|Sol|Luna|Terra|mini))? (?:is here|is now available|launches)\b`)
var modelOnlyTitle = regexp.MustCompile(`(?i)^` + modelName + `(?: (?:Astra|Sol|Luna|Terra|mini))?$`)
var releaseUpdate = regexp.MustCompile(`(?i)\b(?:in (?:ChatGPT|Codex)|for (?:teams|enterprise|customers)|system card|safety report)\b`)

func newsKind(title string, categories []string) string {
	if !releaseUpdate.MatchString(title) &&
		(releaseTitle.MatchString(title) || availabilityTitle.MatchString(title) || modelOnlyTitle.MatchString(title)) {
		return "Model release"
	}
	for _, category := range categories {
		if strings.EqualFold(category, "Model release") {
			return "Model release"
		}
	}
	return "Company news"
}

func isNews(e Event) bool { return e.Kind == "Company news" || e.Kind == "Model release" }

func parseRSS(b []byte, feed, provider string) ([]Event, error) {
	var p struct {
		XMLName xml.Name `xml:"rss"`
		Channel struct {
			Items []struct {
				Title    string   `xml:"title"`
				Link     string   `xml:"link"`
				PubDate  string   `xml:"pubDate"`
				Category []string `xml:"category"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if e := xml.Unmarshal(b, &p); e != nil {
		return nil, e
	}
	if p.Channel.Items == nil {
		return nil, errors.New("RSS has no items")
	}
	out := []Event{}
	for _, x := range p.Channel.Items {
		published := date(x.PubDate)
		link := safeSource(strings.TrimSpace(x.Link), "")
		title := field(clean(x.Title), 512)
		if link == "" || title == "" || published.IsZero() {
			continue
		}
		out = append(out, Event{ID: newsID(feed, link), Feed: feed, Provider: provider, Kind: newsKind(title, x.Category), Text: title, URL: link, Date: published})
	}
	if len(out) == 0 {
		return nil, errors.New("no valid RSS items")
	}
	return out, nil
}
