package main

import (
	"strings"
	"testing"
)

func TestShareLinkURL(t *testing.T) {
	sig := shareSignature("secret", "id:abc123:1700000000")
	if len(sig) != sigHexLen {
		t.Fatalf("signature length = %d, want %d", len(sig), sigHexLen)
	}
	if sig == shareSignature("other", "id:abc123:1700000000") || sig == shareSignature("secret", "id:abc124:1700000000") {
		t.Fatal("signature must depend on both secret and data")
	}

	got := shareLinkURL(" https://share.example.com/ ", "secret", "abc123", 1700000000)
	want := "https://share.example.com/id/abc123?exp=1700000000&sig=" + sig
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	for name, args := range map[string][3]string{
		"no base":   {"", "secret", "abc123"},
		"no secret": {"https://share.example.com", "", "abc123"},
		"no id":     {"https://share.example.com", "secret", ""},
	} {
		if got := shareLinkURL(args[0], args[1], args[2], 1700000000); got != "" {
			t.Errorf("%s: got %q, want empty", name, got)
		}
	}
	if l := shareLinkURL("https://share.example.com", "secret", strings.Repeat("a", 22), 1700000000); len(l) > 256 {
		t.Errorf("link too long for Discord: %d", len(l))
	}
}

// Known-answer tests: share-service/ must compute the same signatures (it has the same tests).
func TestSongLinkKnownAnswer(t *testing.T) {
	if got, want := shareSignature("secret", "id:abc123:1700000000"), "db833b475ea0871991f8089f460bd994"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestShareSignatureKnownAnswer(t *testing.T) {
	if got, want := shareSignature("secret", "abc123"), "5ae5ac802a1a5c94fb683e1bfa121f9f"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
