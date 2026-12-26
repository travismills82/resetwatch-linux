package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func validateConfig(cfg Config) error {
	if cfg.Interval < 30 || cfg.Interval > 86400 {
		return errors.New("polling interval must be 30–86400 seconds")
	}
	if cfg.Priority < 1 || cfg.Priority > 5 || cfg.Urgency < 0 || cfg.Urgency > 2 {
		return errors.New("ntfy priority must be 1–5 and desktop urgency 0–2")
	}
	if cfg.RetentionDays < 0 || cfg.RetentionDays > 36500 {
		return errors.New("history retention must be 0–36500 days")
	}
	if cfg.Theme != "" && cfg.Theme != "system" && cfg.Theme != "light" && cfg.Theme != "dark" {
		return errors.New("theme must be system, light or dark")
	}
	if (cfg.QuietStart == "") != (cfg.QuietEnd == "") {
		return errors.New("set both quiet-hour times or leave both empty")
	}
	for _, value := range []string{cfg.QuietStart, cfg.QuietEnd} {
		if value != "" && !validClock(value) {
			return errors.New("quiet-hour times must use HH:MM")
		}
	}
	seen := make(map[int]bool)
	for _, h := range cfg.ReminderHours {
		if h < 1 || h > 720 || seen[h] {
			return errors.New("reminder hours must be unique and between 1 and 720")
		}
		seen[h] = true
	}
	for provider := range cfg.Providers {
		switch provider {
		case "Codex", "Claude", "OpenAI", "Anthropic":
		default:
			return errors.New("unrecognized provider setting")
		}
	}
	if cfg.TokenFile != "" && (!filepath.IsAbs(cfg.TokenFile) || strings.ContainsAny(cfg.TokenFile, "\r\n\x00")) {
		return errors.New("ntfy token file must be an absolute path")
	}
	if cfg.SoundName != "" && !topicRE.MatchString(cfg.SoundName) {
		return errors.New("sound name must use letters, numbers, underscores or hyphens")
	}
	if cfg.Push {
		if err := validatePush(cfg); err != nil {
			return err
		}
	}
	return nil
}

func validClock(s string) bool {
	t, err := time.Parse("15:04", s)
	return err == nil && t.Format("15:04") == s
}

func (c Config) localTime(t time.Time) time.Time {
	if c.location != nil {
		return t.In(c.location)
	}
	return t.Local()
}

func (c Config) quiet(now time.Time) bool {
	if c.QuietStart == "" || c.QuietStart == c.QuietEnd {
		return false
	}
	local := c.localTime(now).Format("15:04")
	if c.QuietStart < c.QuietEnd {
		return local >= c.QuietStart && local < c.QuietEnd
	}
	return local >= c.QuietStart || local < c.QuietEnd
}

func readIssue(name string) string {
	return fmt.Sprintf("%s could not be read; check file permissions and format", name)
}

// quietEndAfter returns the next local wall-clock end of a current quiet period.
func (c Config) quietEndAfter(now time.Time) time.Time {
	if !c.quiet(now) {
		return time.Time{}
	}
	local := c.localTime(now)
	clock, _ := time.Parse("15:04", c.QuietEnd)
	end := time.Date(local.Year(), local.Month(), local.Day(), clock.Hour(), clock.Minute(), 0, 0, local.Location())
	if !end.After(local) {
		end = end.AddDate(0, 0, 1)
	}
	return end.UTC()
}
