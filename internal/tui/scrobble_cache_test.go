package tui

import (
	"errors"
	"testing"
	"time"

	"github.com/pdfrg/must/internal/api"
)

func TestDrainScrobbleCacheRemovesSentAndKeepsFailed(t *testing.T) {
	cache := api.NewScrobbleCache(t.TempDir())
	now := time.Now().Unix()
	entries := []api.ScrobbleEntry{
		{Artist: "A", Track: "fm-ok", Timestamp: now - 4, Service: "fm"},
		{Artist: "A", Track: "fm-fail", Timestamp: now - 3, Service: "fm"},
		{Artist: "A", Track: "fm-skipped", Timestamp: now - 2, Service: "fm"},
		{Artist: "A", Track: "lf-ok", Timestamp: now - 1, Service: "lf"},
	}
	for _, entry := range entries {
		if err := cache.Add(entry); err != nil {
			t.Fatal(err)
		}
	}

	var attempts []string
	drainScrobbleCache(cache, func(entry api.ScrobbleEntry) error {
		attempts = append(attempts, entry.Track)
		if entry.Track == "fm-fail" {
			return errors.New("temporary failure")
		}
		return nil
	})

	for _, track := range attempts {
		if track == "fm-skipped" {
			t.Errorf("drain attempted %q after the fm service had already failed", track)
		}
	}
	if len(attempts) != 3 {
		t.Fatalf("attempts = %v, want 3 attempts", attempts)
	}
	sawLF := false
	for _, track := range attempts {
		if track == "lf-ok" {
			sawLF = true
		}
	}
	if !sawLF {
		t.Error("drain did not attempt the unaffected lf service after fm failed")
	}

	remaining := cache.Load()
	if len(remaining) != 2 {
		t.Fatalf("remaining = %+v, want 2 failed entries", remaining)
	}
	for _, entry := range remaining {
		if entry.Track != "fm-fail" && entry.Track != "fm-skipped" {
			t.Errorf("unexpected remaining entry: %+v", entry)
		}
	}
}
