//go:build linux && !android && !headless && (amd64 || arm64)

package main

const dashboardCSS = `
@define-color resetwatch_dark_window #171e2a;
@define-color resetwatch_dark_card #232d3a;
@define-color resetwatch_dark_text #edf3fb;
@define-color resetwatch_dark_muted #b8c5d6;
@define-color resetwatch_dark_line #374455;
@define-color resetwatch_dark_green #63e3a2;
@define-color resetwatch_dark_amber #ffc98a;
@define-color resetwatch_light_window #eff3f8;
@define-color resetwatch_light_card #ffffff;
@define-color resetwatch_light_text #192638;
@define-color resetwatch_light_muted #505e71;
@define-color resetwatch_light_line #d2dce8;
@define-color resetwatch_light_green #17663f;
@define-color resetwatch_light_amber #884d11;

.resetwatch-window.resetwatch-dark {
  background-color: @resetwatch_dark_window;
  color: @resetwatch_dark_text;
}
.resetwatch-window.resetwatch-light {
  background-color: @resetwatch_light_window;
  color: @resetwatch_light_text;
}
.resetwatch-window .resetwatch-dashboard { padding: 10px 16px 0; }
.resetwatch-window .resetwatch-reading { padding: 16px; }
.resetwatch-window .resetwatch-masthead {
  border: 0;
  border-bottom: 1px solid alpha(currentColor, 0.18);
  box-shadow: none;
  padding: 4px 10px;
}
.resetwatch-window.resetwatch-dark .resetwatch-masthead {
  background: @resetwatch_dark_window;
  color: @resetwatch_dark_text;
}
.resetwatch-window.resetwatch-light .resetwatch-masthead {
  background: @resetwatch_light_window;
  color: @resetwatch_light_text;
}
.resetwatch-window .resetwatch-brand-icon { color: #3479b6; }
.resetwatch-window.resetwatch-dark .resetwatch-brand-icon { color: #81bdff; }
.resetwatch-window .resetwatch-monitor { padding: 1px 0 3px; }
.resetwatch-window .resetwatch-summary { margin-bottom: 3px; }
.resetwatch-window .resetwatch-card {
  border: 1px solid alpha(currentColor, 0.15);
  border-radius: 12px;
  background-color: alpha(currentColor, 0.05);
  padding: 10px 12px;
}
.resetwatch-window.resetwatch-dark .resetwatch-card {
  border-color: @resetwatch_dark_line;
  background-color: @resetwatch_dark_card;
}
.resetwatch-window.resetwatch-light .resetwatch-card {
  border-color: @resetwatch_light_line;
  background-color: @resetwatch_light_card;
}
.resetwatch-window .resetwatch-card.resetwatch-accent {
  border-color: alpha(currentColor, 0.25);
}
.resetwatch-window .resetwatch-card-title,
.resetwatch-window .resetwatch-section {
  font-weight: 700;
  font-size: 1.06em;
}
.resetwatch-window .resetwatch-key-value { font-size: 1.58em; font-weight: 700; }
.resetwatch-window .resetwatch-value { font-size: 1.02em; font-weight: 650; }
.resetwatch-window .resetwatch-headline { font-size: 1.55em; font-weight: 700; }
.resetwatch-window .resetwatch-caption { font-size: 0.91em; }
.resetwatch-window .resetwatch-recent { margin-top: 2px; }
.resetwatch-window .resetwatch-muted { color: alpha(currentColor, 0.80); }
.resetwatch-window.resetwatch-dark .resetwatch-muted { color: @resetwatch_dark_muted; }
.resetwatch-window.resetwatch-light .resetwatch-muted { color: @resetwatch_light_muted; }
.resetwatch-window .resetwatch-healthy { color: #238457; }
.resetwatch-window.resetwatch-dark .resetwatch-healthy { color: @resetwatch_dark_green; }
.resetwatch-window.resetwatch-light .resetwatch-healthy { color: @resetwatch_light_green; }
.resetwatch-window .resetwatch-warning { color: #9e5718; }
.resetwatch-window.resetwatch-dark .resetwatch-warning { color: @resetwatch_dark_amber; }
.resetwatch-window.resetwatch-light .resetwatch-warning { color: @resetwatch_light_amber; }

.resetwatch-window .resetwatch-codex { color: #2868a0; }
.resetwatch-window .resetwatch-claude { color: @resetwatch_light_amber; }
.resetwatch-window .resetwatch-openai { color: #25699c; }
.resetwatch-window .resetwatch-anthropic { color: #925516; }
.resetwatch-window.resetwatch-dark .resetwatch-codex { color: #a9d4ff; }
.resetwatch-window.resetwatch-dark .resetwatch-claude { color: #ffc29d; }
.resetwatch-window.resetwatch-dark .resetwatch-openai { color: #85c7ff; }
.resetwatch-window.resetwatch-dark .resetwatch-anthropic { color: #ffc290; }
.resetwatch-window .resetwatch-recent-row {
  background: transparent;
  border: 0;
  border-bottom: 1px solid alpha(currentColor, 0.14);
  border-radius: 0;
  box-shadow: none;
  padding: 7px 0;
}
.resetwatch-window button.resetwatch-recent-row:hover { background-color: alpha(currentColor, 0.045); }
.resetwatch-window .resetwatch-recent-icon {
  min-width: 30px;
  min-height: 30px;
  background-color: alpha(currentColor, 0.09);
  border-radius: 8px;
}
.resetwatch-window .resetwatch-recent-time { font-size: 0.90em; }
.resetwatch-window .resetwatch-history {
  border: 1px solid alpha(currentColor, 0.18);
  border-radius: 10px;
}
.resetwatch-window.resetwatch-dark .resetwatch-history {
  border-color: @resetwatch_dark_line;
  background-color: @resetwatch_dark_window;
}
.resetwatch-window.resetwatch-light .resetwatch-history {
  border-color: @resetwatch_light_line;
  background-color: @resetwatch_light_card;
}
.resetwatch-window .resetwatch-detail { padding: 8px 12px; }
.resetwatch-window .resetwatch-footer {
  padding: 6px 16px;
  border-top: 1px solid alpha(currentColor, 0.20);
}
.resetwatch-window .resetwatch-footer button { min-height: 25px; }
`
