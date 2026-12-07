package main

import (
	"fmt"
	"strings"
)

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func esc(s string) string { return htmlEscaper.Replace(s) }

// statusPage is what a browser sees until the share exists. It refreshes every 2 seconds, which
// reloads the same signed link and redirects once the share is ready. The markup and styling
// follow the grabsong status page of navilinks (internal/grabsong/pages.go).
func statusPage(v view) string {
	failed := v.state == stateFailed
	name := v.title
	if name == "" {
		name = "Your song"
	}
	refresh, stateColor := `<meta http-equiv="refresh" content="2">`, "var(--ok)"
	line := "Creating a share"
	note := "<p>This page refreshes automatically and redirects to Navidrome when the share is ready.</p>"
	if failed {
		refresh, stateColor, note = "", "var(--bad)", "<p>Reload this page to try again.</p>"
		line = "Failed: " + v.err
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
%s
<title>%s</title>
<style>
:root { color-scheme: light dark; --bg:#fff; --fg:#1f2328; --ok:#1a7f37; --bad:#cf222e; }
@media (prefers-color-scheme: dark) { :root { --bg:#0d1117; --fg:#e6edf3; --ok:#3fb950; --bad:#f85149; } }
body { font: 16px/1.5 system-ui, sans-serif; background: var(--bg); color: var(--fg); max-width: 32rem; margin: 4rem auto; padding: 0 1rem; }
.state { color: %s; font-weight: 600; }
</style></head><body>
<h1>%s</h1>
<p class="state">%s</p>
%s
</body></html>
`, refresh, esc(name), stateColor, esc(name), esc(line), note)
}
