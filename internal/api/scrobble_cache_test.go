package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testScrobbleEntry(service, track string, timestamp int64) ScrobbleEntry {
	return ScrobbleEntry{
		Artist:       "Artist",
		Track:        track,
		Album:        "Album",
		DurationSecs: 180,
		Timestamp:    timestamp,
		Service:      service,
	}
}

func TestScrobbleCacheAddLoadRemove(t *testing.T) {
	cache := NewScrobbleCache(t.TempDir())
	now := time.Now().Unix()
	first := testScrobbleEntry("fm", "First", now-10)
	second := testScrobbleEntry("lf", "Second", now)

	if err := cache.Add(first); err != nil {
		t.Fatal(err)
	}
	if err := cache.Add(second); err != nil {
		t.Fatal(err)
	}

	entries := cache.Load()
	if len(entries) != 2 {
		t.Fatalf("Load() returned %d entries, want 2", len(entries))
	}

	if err := cache.Remove([]ScrobbleEntry{first}); err != nil {
		t.Fatal(err)
	}
	entries = cache.Load()
	if len(entries) != 1 || entries[0] != second {
		t.Fatalf("after Remove, Load() = %+v, want [%+v]", entries, second)
	}

	if err := cache.Replace(nil); err != nil {
		t.Fatal(err)
	}
	if entries := cache.Load(); len(entries) != 0 {
		t.Fatalf("after Replace(nil), Load() = %+v, want empty", entries)
	}
	if _, err := os.Stat(cache.cachePath()); !os.IsNotExist(err) {
		t.Errorf("cache file still exists after emptying: %v", err)
	}
}

func TestScrobbleCacheRemovePreservesEntriesAddedMeanwhile(t *testing.T) {
	cache := NewScrobbleCache(t.TempDir())
	now := time.Now().Unix()
	retried := testScrobbleEntry("fm", "Retried", now-10)
	addedMeanwhile := testScrobbleEntry("lf", "Meanwhile", now)

	if err := cache.Add(retried); err != nil {
		t.Fatal(err)
	}
	loaded := cache.Load()
	if err := cache.Add(addedMeanwhile); err != nil {
		t.Fatal(err)
	}
	if err := cache.Remove(loaded); err != nil {
		t.Fatal(err)
	}

	entries := cache.Load()
	if len(entries) != 1 || entries[0] != addedMeanwhile {
		t.Fatalf("Load() = %+v, want only the concurrently added entry", entries)
	}
}

func TestScrobbleCacheLoadPrunesExpiredAndInvalidEntries(t *testing.T) {
	dir := t.TempDir()
	cache := NewScrobbleCache(dir)
	now := time.Now()
	entries := []ScrobbleEntry{
		testScrobbleEntry("fm", "Expired", now.Add(-15*24*time.Hour).Unix()),
		testScrobbleEntry("xx", "Unknown service", now.Unix()),
		testScrobbleEntry("fm", "Zero timestamp", 0),
		testScrobbleEntry("lb", "Valid", now.Unix()),
	}
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pending.json"), data, 0644); err != nil {
		t.Fatal(err)
	}

	loaded := cache.Load()
	if len(loaded) != 1 || loaded[0].Track != "Valid" {
		t.Fatalf("Load() = %+v, want only the valid entry", loaded)
	}
}

func TestScrobbleCacheCorruptFileIsDiscarded(t *testing.T) {
	dir := t.TempDir()
	cache := NewScrobbleCache(dir)
	if err := os.WriteFile(filepath.Join(dir, "pending.json"), []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}

	if entries := cache.Load(); len(entries) != 0 {
		t.Fatalf("Load() on corrupt cache = %+v, want empty", entries)
	}

	entry := testScrobbleEntry("fm", "Recovered", time.Now().Unix())
	if err := cache.Add(entry); err != nil {
		t.Fatal(err)
	}
	entries := cache.Load()
	if len(entries) != 1 || entries[0] != entry {
		t.Fatalf("Load() after Add = %+v, want [%+v]", entries, entry)
	}
}

func TestIsRetriableScrobbleError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"network", &ScrobbleError{Service: "lastfm", Message: "request failed", Temporary: true}, true},
		{"temporary code", &ScrobbleError{Service: "lastfm", Code: 16, Temporary: true}, true},
		{"invalid session", &ScrobbleError{Service: "lastfm", Code: 9, Temporary: false}, false},
		{"http 503", &ScrobbleError{Service: "listenbrainz", HTTPStatus: 503, Temporary: true}, true},
		{"http 401", &ScrobbleError{Service: "listenbrainz", HTTPStatus: 401, Temporary: false}, false},
		{"plain error", os.ErrNotExist, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsRetriableScrobbleError(tt.err); got != tt.want {
				t.Errorf("IsRetriableScrobbleError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
