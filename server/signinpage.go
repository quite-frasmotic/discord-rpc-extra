package main

import (
	"html"
	"io"
	"net/http"
	"strings"
)

// signinNotice is what the sign-in page says, whether it asks for a Navidrome login, and the
// user's settings, when they may change them.
type signinNotice struct {
	Heading  string
	Message  string
	Form     bool
	Settings *userSettings
}

func (s *Server) serveSigninPage(w http.ResponseWriter, status int, notice signinNotice) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	form := settingsForm(notice.Settings)
	if notice.Form {
		form = loginForm
	}
	io.WriteString(w, strings.NewReplacer(
		themeMark, s.cfg.Theme.css(),
		"{heading}", html.EscapeString(notice.Heading),
		"{message}", html.EscapeString(notice.Message),
		"{form}", form,
	).Replace(signinPage))
}

func settingsForm(settings *userSettings) string {
	if settings == nil {
		return ""
	}
	return `<form method="post" action="` + settingsPath + `">
<p>Show what you play elsewhere too, from your Last.fm now playing:</p>
<input type="hidden" name="token" value="` + html.EscapeString(settings.Token) + `">
<p><input name="lastfm" placeholder="Last.fm username" aria-label="Last.fm username" value="` +
		html.EscapeString(settings.LastFM) + `"> <button>save</button></p>
</form>`
}

const loginForm = `<form method="post" action="` + signinPath + `">
<p><input name="username" autocomplete="username" placeholder="username" aria-label="Username"
  required autofocus></p>
<p><input name="password" type="password" autocomplete="current-password" placeholder="password"
  aria-label="Password" required></p>
<p><button>continue to Discord</button></p>
</form>`

const signinPage = `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{heading}</title>
<style>
@font-face {
  font-family: Hactor; src: url("../fonts/Hactor-Regular.woff2") format("woff2");
  font-display: swap;
}
@font-face {
  font-family: Hactor; src: url("../fonts/Hactor-Italic.woff2") format("woff2");
  font-style: italic; font-display: swap;
}
` + themeMark + `
html { background: var(--bg); }
body {
  font: 16px/1.5 Hactor, ui-monospace, Menlo, Consolas, monospace; color: var(--fg);
  max-width: 32rem; margin: 4rem auto; padding: 0 1rem;
}
h1 { font-size: 1.5rem; font-style: italic; text-align: center; }
p { display: flex; gap: .5rem; flex-wrap: wrap; }
input {
  flex: 1; min-width: 0; font: inherit; color: inherit; background: none;
  border: 1px solid var(--line); padding: .25rem .5rem;
}
button {
  font: inherit; color: var(--accent); background: none; border: 1px solid var(--accent);
  padding: .25rem .75rem; cursor: pointer;
}
</style></head><body>
<h1>{heading}</h1>
<p>{message}</p>
{form}
</body></html>
`
