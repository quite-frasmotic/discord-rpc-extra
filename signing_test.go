package main

import (
	"strings"
	"testing"
)

func TestShareLinkURL(t *testing.T) {
	sig := songSignature("secret", "abc123", "kira", "s44we8")
	if len(sig) != sigHexLen {
		t.Fatalf("signature length = %d, want %d", len(sig), sigHexLen)
	}
	if sig == songSignature("other", "abc123", "kira", "s44we8") || sig == songSignature("secret", "abc124", "kira", "s44we8") {
		t.Fatal("signature must depend on both secret and data")
	}
	// Whoever shares it, the part that makes the link work is the same.
	if other := songSignature("secret", "abc123", "alice", "s44we8"); other[:songAccessHex] != sig[:songAccessHex] || other == sig {
		t.Fatalf("sharers: %s and %s", sig, other)
	}

	got := shareLinkURL(" https://share.example.com/ ", "secret", "abc123", "kira", 1700000000)
	want := "https://share.example.com/id/abc123?exp=s44we8&sig=" + sig
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	for name, args := range map[string][3]string{
		"no base":   {"", "secret", "abc123"},
		"no secret": {"https://share.example.com", "", "abc123"},
		"no id":     {"https://share.example.com", "secret", ""},
	} {
		if got := shareLinkURL(args[0], args[1], args[2], "user", 1700000000); got != "" {
			t.Errorf("%s: got %q, want empty", name, got)
		}
	}
	if l := shareLinkURL("https://share.example.com", "secret", strings.Repeat("a", 22), "user", 1700000000); len(l) > 256 {
		t.Errorf("link too long for Discord: %d", len(l))
	}
}

// Known-answer tests: share-service/ must compute the same signatures (it has the same tests).
func TestSongLinkKnownAnswer(t *testing.T) {
	if got, want := songSignature("secret", "abc123", "", "s44we8"), "04fae6daeee83e18"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if got, want := songSignature("secret", "abc123", "kira", "s44we8"), "04fae6daeee888a6"; got != want {
		t.Fatalf("shared by: got %s, want %s", got, want)
	}
}

func TestShareSignatureKnownAnswer(t *testing.T) {
	if got, want := shareSignature("secret", "abc123"), "5ae5ac802a1a5c94"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
