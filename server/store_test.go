package main

import (
	"path/filepath"
	"testing"
)

func TestUserStoreKeepsUsersAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.json")
	store, err := openUserStore(path)
	if err != nil {
		t.Fatal(err)
	}
	err = store.update("alice", func(r *userRecord) { r.Discord.RefreshToken = "r1" })
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := openUserStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if record, ok := reopened.get("alice"); !ok || record.Discord.RefreshToken != "r1" {
		t.Errorf("after reopening: %+v, %v", record, ok)
	}
	if names := reopened.names(); len(names) != 1 || names[0] != "alice" {
		t.Errorf("names %v", names)
	}
}
