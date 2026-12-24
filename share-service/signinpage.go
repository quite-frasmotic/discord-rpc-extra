package main

import (
	"html"
	"io"
	"net/http"
	"strings"
)

// signinNotice is what the sign-in page says: the outcome, and the refresh token when there is one.
type signinNotice struct {
	Heading string
	Message string
	Token   string
}

func (s *Server) serveSigninPage(w http.ResponseWriter, status int, notice signinNotice) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	io.WriteString(w, strings.NewReplacer(
		themeMark, s.cfg.Theme.css(),
		"{heading}", html.EscapeString(notice.Heading),
		"{message}", html.EscapeString(notice.Message),
		"{token}", tokenBox(notice.Token),
	).Replace(signinPage))
}

func tokenBox(token string) string {
	if token == "" {
		return ""
	}
	return `<p><input id="token" readonly aria-label="Discord sign-in" value="` +
		html.EscapeString(token) + `"> <button id="copy">copy</button></p>`
}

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
{token}
<script>
"use strict";
const copy = document.getElementById("copy");
if (copy) copy.addEventListener("click", async () => {
  await navigator.clipboard.writeText(document.getElementById("token").value);
  copy.textContent = "copied";
});
</script>
</body></html>
`
