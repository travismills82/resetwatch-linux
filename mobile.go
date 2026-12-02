package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var topicRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var mobileClient = &http.Client{
	Timeout: 15 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func validatePush(c Config) error {
	u, err := url.Parse(c.Server)
	if err != nil || !validURL(c.Server) || !topicRE.MatchString(c.Topic) ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("enter a valid ntfy server URL and topic (letters, numbers, _ or -; max 64)")
	}
	if u.Scheme == "http" {
		host := u.Hostname()
		if runtime.GOOS != "windows" && host != "localhost" && !net.ParseIP(host).IsLoopback() {
			return errors.New("ntfy requires HTTPS outside localhost")
		}
		if c.TokenFile != "" {
			return errors.New("ntfy token authentication requires HTTPS")
		}
	}
	return nil
}

func mobileToken(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return protectedToken(path)
}

func readToken(f *os.File) (string, error) {
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1025))
	if err != nil || len(b) > 1024 {
		return "", errors.New("could not read ntfy token file")
	}
	token := strings.TrimSpace(string(b))
	if token == "" || strings.ContainsAny(token, " \t\r\n\x00") {
		return "", errors.New("invalid ntfy token file")
	}
	return token, nil
}

type pushFailure struct {
	message string
	retryAt time.Time
	retry   bool
}

func (e pushFailure) Error() string { return e.message }

func sendPush(c Config, title, body, link string) error {
	return publishMobile(context.Background(), mobileClient, c, title, body, link)
}

func publishMobile(ctx context.Context, transport *http.Client, cfg Config, title, body, link string) error {
	if err := validatePush(cfg); err != nil {
		return err
	}
	token, err := mobileToken(cfg.TokenFile)
	if err != nil {
		return err
	}
	priority := cfg.Priority
	if priority == 0 {
		priority = 4
	}
	payload := map[string]any{"topic": cfg.Topic, "title": title, "message": body, "priority": priority}
	if validURL(link) {
		payload["click"] = link
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return errors.New("could not encode ntfy payload")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.Server, "/")+"/", bytes.NewReader(b))
	if err != nil {
		return errors.New("invalid ntfy server URL")
	}
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := transport.Do(r)
	if err != nil {
		// A definite dial failure can be retried without replaying an accepted POST.
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return pushFailure{message: "could not connect to ntfy", retry: true}
		}
		return pushFailure{message: "ntfy delivery unconfirmed"}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	message := fmt.Sprintf("ntfy HTTP %d", resp.StatusCode)
	retryAt := retryAfter(resp.Header.Get("Retry-After"), time.Now().UTC())
	return pushFailure{message: message, retryAt: retryAt, retry: resp.StatusCode == 429 || resp.StatusCode == 503}
}

// mobileDelivery is persisted before an attempt so a restart cannot create
// another queue entry for the same announcement revision.
type mobileDelivery struct {
	Event       Event
	Attempts    int
	Next        time.Time
	Added       time.Time
	InFlight    bool
	Destination string
}
