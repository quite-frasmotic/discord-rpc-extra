// discord-rpc-sharing serves the pages the Discord Rich Presence plugin links to: a song page for
// each track and a listen along page for each user, both valid for 24 hours, plus an HTTP API.
//
// Environment:
//
//	NAVIDROME_URL         Navidrome URL reachable from this service, e.g. http://navidrome:4533
//	NAVIDROME_USER        Navidrome account the service uses (must see the libraries)
//	NAVIDROME_PASSWORD    its password
//	SHARE_SECRET          secret shared with the plugin's "Share Service Secret" setting
//	LISTEN_ADDR           default :8080
//	API_KEY               optional: turns on the HTTP API for Apple Shortcuts (api.go)
//	SERVICE_URL           optional: this service's public URL, e.g. https://share.example.com;
//	                      by default the API works it out from each request
package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	get := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	trim := func(s string) string { return strings.TrimRight(s, "/") }

	var missing []string
	for _, k := range []string{"NAVIDROME_URL", "NAVIDROME_USER", "NAVIDROME_PASSWORD", "SHARE_SECRET"} {
		if get(k) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		log.Fatalf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	addr := get("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	srv := newServer(
		config{
			Secret: get("SHARE_SECRET"), APIKey: get("API_KEY"), ServiceURL: trim(get("SERVICE_URL")),
		},
		&subsonicClient{BaseURL: trim(get("NAVIDROME_URL")), User: get("NAVIDROME_USER"), Password: get("NAVIDROME_PASSWORD")},
	)
	log.Printf("discord-rpc-sharing listening on %s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: srv, ReadHeaderTimeout: 10 * time.Second}).ListenAndServe())
}
