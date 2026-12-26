package main

import "testing"

// Known-answer tests: share-service/ must compute the same signatures (it has the same tests).
func TestShareSignatureKnownAnswer(t *testing.T) {
	if got, want := shareSignature("secret", "abc123"), "5ae5ac802a1a5c94"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestPresenceSignatureKnownAnswer(t *testing.T) {
	got := presenceSignature("secret", "alice", "1700000000", []byte(`{"state":"stopped"}`))
	if want := "1f4e0536616814ea"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
