// discord-rpc-sharing creates a Navidrome share (valid for 24 hours) when a link from the Discord
// Rich Presence plugin is opened, then redirects to it.
//
// Environment:
//
//	NAVIDROME_URL         Navidrome URL reachable from this service, e.g. http://navidrome:4533
//	NAVIDROME_PUBLIC_URL  Public Navidrome URL, used for the share link the visitor is sent to
//	NAVIDROME_USER        Navidrome account that owns the shares (needs share permission)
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
	for _, k := range []string{"NAVIDROME_URL", "NAVIDROME_PUBLIC_URL", "NAVIDROME_USER", "NAVIDROME_PASSWORD", "SHARE_SECRET"} {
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
			Secret: get("SHARE_SECRET"), PublicURL: trim(get("NAVIDROME_PUBLIC_URL")), WarmWait: 2 * time.Second,
			APIKey: get("API_KEY"), ServiceURL: trim(get("SERVICE_URL")),
		},
		&subsonicClient{BaseURL: trim(get("NAVIDROME_URL")), User: get("NAVIDROME_USER"), Password: get("NAVIDROME_PASSWORD")},
	)
	log.Printf("discord-rpc-sharing listening on %s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: srv, ReadHeaderTimeout: 10 * time.Second}).ListenAndServe())
}
