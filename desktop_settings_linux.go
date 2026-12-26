//go:build linux && !android && !headless && (amd64 || arm64)

package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/go-gtk/gtk4"
)

type desktopSettings struct {
	page, message, save, topic, server gtk4.Widget
	cfg                                Config
	fields                             []desktopSetting
}

type desktopSetting struct {
	read  func(Config)
	write func(*Config) error
}

func (d *desktopWindow) buildSettings() *desktopSettings {
	settings := &desktopSettings{}
	header := uiBox(true, 12,
		uiLabel("Settings", "resetwatch-headline"),
		uiButton("Back to dashboard", func() { d.show("dashboard") }),
	)
	monitoring := settings.card("Monitoring",
		settings.number("Polling interval (seconds)", 30, 86400, func(c *Config) *int { return &c.Interval }),
		settings.number("History retention (days; 0 keeps all)", 0, 36500, func(c *Config) *int { return &c.RetentionDays }),
		settings.choice("Appearance", []string{"System theme", "Light", "Dark"}, func(c Config) int {
			switch c.Theme {
			case "light":
				return 1
			case "dark":
				return 2
			default:
				return 0
			}
		}, func(c *Config, selected int) { c.Theme = []string{"", "light", "dark"}[selected] }),
		settings.check("Close to the system tray when available", func(c *Config) *bool { return &c.MinimizeToTray }),
	)
	channels := settings.card("Desktop notifications",
		settings.check("Enable desktop notifications", func(c *Config) *bool { return &c.Desktop }),
		settings.check("Enable notification sounds", func(c *Config) *bool { return &c.Sound }),
		settings.text("Notification sound name", false, func(c *Config) *string { return &c.SoundName }),
		settings.choice("Urgency", []string{"Low", "Normal", "Critical"}, func(c Config) int { return c.Urgency },
			func(c *Config, selected int) { c.Urgency = selected }),
	)
	rules := uiBox(false, 6,
		settings.check("Usage resets", func(c *Config) *bool { return &c.Regular }),
		settings.check("Banked resets and expiration reminders", func(c *Config) *bool { return &c.Banked }),
		settings.check("Schedule announcements and usage limit changes", func(c *Config) *bool { return &c.Other }),
		settings.check("Company and model announcements", func(c *Config) *bool { return &c.News }),
		settings.check("Source failure alerts", func(c *Config) *bool { return &c.SourceFailures }),
		settings.text("Quiet hours start (HH:MM, local)", false, func(c *Config) *string { return &c.QuietStart }),
		settings.text("Quiet hours end (HH:MM, local)", false, func(c *Config) *string { return &c.QuietEnd }),
		settings.reminderField(),
	)
	providerToggles := uiBox(true, 10)
	for _, provider := range dashboardProviders[1:] {
		providerToggles.Append(settings.provider(provider))
	}
	events := settings.card("Notification preferences",
		rules, uiLabel("Providers", "resetwatch-value"), providerToggles,
	)

	serverLabel, server := settings.stringField("ntfy server", false, func(c *Config) *string { return &c.Server })
	topicLabel, topic := settings.stringField("Private topic", true, func(c *Config) *string { return &c.Topic })
	settings.server, settings.topic = server, topic
	mobile := settings.card("Mobile notifications",
		settings.check("Enable mobile notifications", func(c *Config) *bool { return &c.Push }),
		serverLabel,
		topicLabel,
		settings.text("Access token file (absolute path)", true, func(c *Config) *string { return &c.TokenFile }),
		settings.choice("Priority", []string{"Minimum", "Low", "Normal", "High", "Maximum"}, func(c Config) int { return c.Priority - 1 },
			func(c *Config, selected int) { c.Priority = selected + 1 }),
		uiButton("Copy private topic URL", func() {
			url := strings.TrimRight(settings.server.Text(), "/") + "/" + strings.TrimSpace(settings.topic.Text())
			if !validURL(url) || !topicRE.MatchString(strings.TrimSpace(settings.topic.Text())) {
				settings.say("Enter a valid ntfy server and topic first.")
				return
			}
			gtkUI.clipboardText(gtkUI.clipboard(d.window), url)
			settings.say("Private topic copied. Share it only with people you trust.")
		}),
		uiLabel("For authenticated ntfy, enter the path to a private file containing the access token.", "resetwatch-caption", "resetwatch-muted"),
	)
	settings.message = uiLabel("", "resetwatch-muted")
	gtkUI.labelWrap(settings.message, 1)
	settings.save = uiButton("Save settings", func() { d.saveSettings(settings) })
	gtkUI.cssClass(settings.save, "suggested-action")
	actions := uiBox(true, 8, settings.save, uiButton("Send test notification", func() {
		settings.say("Sending a test using saved settings…")
		go func() {
			err := d.ops.Test()
			onGTK(func() {
				if err != nil {
					settings.say("Test notification failed. Check delivery status on the dashboard.")
				} else {
					settings.say("Test notification sent to enabled channels.")
				}
				d.fetchSnapshot()
			})
		}()
	}))
	body := uiBox(false, 12, header, monitoring, channels, events, mobile, actions, settings.message)
	gtkUI.cssClass(body, "resetwatch-reading")
	settings.page = uiScroll(body)
	return settings
}

func (s *desktopSettings) card(title string, children ...gtk4.Widget) gtk4.Widget {
	card := uiBox(false, 7, uiLabel(title, "resetwatch-section"))
	for _, child := range children {
		card.Append(child)
	}
	gtkUI.cssClass(card, "resetwatch-card")
	return card
}

func (s *desktopSettings) check(label string, get func(*Config) *bool) gtk4.Widget {
	control := uiSwitch(label)
	s.fields = append(s.fields, desktopSetting{
		read:  func(c Config) { control.SetActive(*get(&c)) },
		write: func(c *Config) error { *get(c) = control.Active(); return nil },
	})
	return control
}

func (s *desktopSettings) provider(provider string) gtk4.Widget {
	control := uiSwitch(provider)
	s.fields = append(s.fields, desktopSetting{
		read: func(c Config) {
			on, set := c.Providers[provider]
			control.SetActive(!set || on)
		},
		write: func(c *Config) error {
			c.Providers[provider] = control.Active()
			return nil
		},
	})
	return control
}

func (s *desktopSettings) field(label string, control gtk4.Widget) gtk4.Widget {
	text := uiLabel(label)
	gtkUI.labelMnemonic(text, control)
	gtkUI.hexpand(control, 1)
	return uiBox(false, 4, text, control)
}

func (s *desktopSettings) text(label string, password bool, get func(*Config) *string) gtk4.Widget {
	group, _ := s.stringField(label, password, get)
	return group
}

func (s *desktopSettings) stringField(label string, password bool, get func(*Config) *string) (gtk4.Widget, gtk4.Widget) {
	control := gtk4.EntryNew()
	control.SetVisibility(!password)
	s.fields = append(s.fields, desktopSetting{
		read:  func(c Config) { control.SetText(desktopText(*get(&c))) },
		write: func(c *Config) error { *get(c) = strings.TrimSpace(control.Text()); return nil },
	})
	return s.field(label, control), control
}

func (s *desktopSettings) number(label string, min, max float64, get func(*Config) *int) gtk4.Widget {
	control := gtk4.StepperNew(min, max, 1)
	s.fields = append(s.fields, desktopSetting{
		read:  func(c Config) { control.SetSpinValue(float64(*get(&c))) },
		write: func(c *Config) error { *get(c) = int(control.SpinValue()); return nil },
	})
	return s.field(label, control)
}

func (s *desktopSettings) choice(label string, options []string, read func(Config) int, write func(*Config, int)) gtk4.Widget {
	control := gtk4.PopUpNew(options)
	s.fields = append(s.fields, desktopSetting{
		read: func(c Config) { control.SetSelected(max(0, min(len(options)-1, read(c)))) },
		write: func(c *Config) error {
			i := control.Selected()
			if i < 0 || i >= len(options) {
				return fmt.Errorf("choose a value for %s", label)
			}
			write(c, i)
			return nil
		},
	})
	return s.field(label, control)
}

func (s *desktopSettings) reminderField() gtk4.Widget {
	control := gtk4.EntryNew()
	s.fields = append(s.fields, desktopSetting{
		read: func(c Config) {
			var values []string
			for _, hour := range c.ReminderHours {
				values = append(values, strconv.Itoa(hour))
			}
			control.SetText(strings.Join(values, ", "))
		},
		write: func(c *Config) error {
			c.ReminderHours = nil
			text := strings.TrimSpace(control.Text())
			if text == "" {
				return nil
			}
			for _, value := range strings.Split(text, ",") {
				hour, err := strconv.Atoi(strings.TrimSpace(value))
				if err != nil || hour <= 0 {
					return fmt.Errorf("enter comma-separated positive reminder hours")
				}
				c.ReminderHours = append(c.ReminderHours, hour)
			}
			return nil
		},
	})
	return s.field("Banked reset reminder hours before expiration", control)
}

func (s *desktopSettings) say(message string) {
	gtkUI.labelText(s.message, desktopText(message))
}

func (d *desktopWindow) showSettings() {
	d.show("settings")
	settings := d.settings
	settings.say("Loading settings…")
	gtkUI.sensitive(settings.save, 0)
	go func() {
		cfg, err := d.ops.Config()
		onGTK(func() {
			if err != nil {
				settings.say("The monitoring service could not load settings.")
				return
			}
			settings.cfg = cfg
			for _, field := range settings.fields {
				field.read(cfg)
			}
			gtkUI.sensitive(settings.save, 1)
			settings.say("")
		})
	}()
}

func (d *desktopWindow) saveSettings(settings *desktopSettings) {
	cfg := settings.cfg
	cfg.Providers = make(map[string]bool)
	for key, value := range settings.cfg.Providers {
		cfg.Providers[key] = value
	}
	for _, field := range settings.fields {
		if err := field.write(&cfg); err != nil {
			settings.say(err.Error())
			return
		}
	}
	gtkUI.sensitive(settings.save, 0)
	settings.say("Saving settings…")
	go func() {
		err := d.ops.SaveConfig(cfg)
		onGTK(func() {
			gtkUI.sensitive(settings.save, 1)
			if err != nil {
				settings.say(err.Error())
				return
			}
			settings.cfg = cfg
			d.applyDesktopConfig(cfg)
			d.fetchSnapshot()
			settings.say("Settings saved.")
		})
	}()
}
