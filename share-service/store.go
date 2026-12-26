package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// userRecord is what the service keeps for a Navidrome user who signed in to Discord.
type userRecord struct {
	Discord discordTokens `json:"discord"`
	LastFM  string        `json:"lastfm,omitempty"` // their Last.fm username, to show plays elsewhere
}

// userStore keeps the users who signed in, by Navidrome username, in a JSON file, or only in
// memory when it has no path (in tests).
type userStore struct {
	path  string
	mu    sync.Mutex
	users map[string]userRecord
}

func openUserStore(path string) (*userStore, error) {
	store := &userStore{path: path, users: map[string]userRecord{}}
	if path == "" {
		return store, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	return store, json.Unmarshal(raw, &store.users)
}

func (s *userStore) get(name string) (userRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.users[name]
	return record, ok
}

// names lists the users, in order.
func (s *userStore) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.users))
	for name := range s.users {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// update changes a user's record, adding it if there is none, and saves the store.
func (s *userStore) update(name string, change func(*userRecord)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.users[name]
	change(&record)
	s.users[name] = record
	return s.save()
}

// save writes the store to a new file first, so a crash never leaves half of one.
func (s *userStore) save() error {
	if s.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s.users, "", "  ")
	if err != nil {
		return err
	}
	temp := filepath.Join(filepath.Dir(s.path), "."+filepath.Base(s.path)+".new")
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, s.path)
}
