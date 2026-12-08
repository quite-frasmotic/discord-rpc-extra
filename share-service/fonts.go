package main

import (
	"bytes"
	"embed"
	"net/http"
	"time"
)

// The listen along page's fonts, as WOFF2: Hactor (https://github.com/dqisme/Hactor; MIT licence, see
// fonts/LICENSE-Hactor) for the page, and JetBrains Mono (SIL Open Font License, see
// fonts/OFL-JetBrainsMono.txt) for the visualiser, cut down to printable ASCII without ligatures.
//
//go:embed fonts/*.woff2
var fonts embed.FS

// serveFont serves one of the page's font files.
func serveFont(w http.ResponseWriter, r *http.Request, name string) {
	data, err := fonts.ReadFile("fonts/" + name)
	if err != nil {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}
