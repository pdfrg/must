package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	scrobbleCacheMaxAge     = 14 * 24 * time.Hour
	scrobbleCacheMaxEntries = 1000
)

// ScrobbleEntry represents a failed scrobble to be retried later.
type ScrobbleEntry struct {
	Artist       string `json:"artist"`
	Track        string `json:"track"`
	Album        string `json:"album,omitempty"`
	DurationSecs int    `json:"duration_secs"`
	Timestamp    int64  `json:"timestamp"`
	Service      string `json:"service"` // "fm", "lf", or "lb"
}

// ScrobbleCache manages a disk-backed queue of failed scrobbles.
type ScrobbleCache struct {
	dir string
	mu  sync.Mutex
}

// NewScrobbleCache creates a cache backed by the given directory.
func NewScrobbleCache(dir string) *ScrobbleCache {
	return &ScrobbleCache{dir: dir}
}

func (c *ScrobbleCache) cachePath() string {
	return filepath.Join(c.dir, "pending.json")
}

// Load reads all cached scrobbles from disk, dropping entries that are too old
// or exceed the queue limit. Returns an empty slice if there is no cache.
func (c *ScrobbleCache) Load() []ScrobbleEntry {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries := c.loadLocked()
	entries, dropped := pruneScrobbleEntries(entries, time.Now())
	if dropped > 0 {
		c.logDropped(dropped)
		if err := c.writeLocked(entries); err != nil {
			c.logError("failed to prune scrobble cache", err)
		}
	}
	return entries
}

// Add appends a scrobble entry to the disk cache.
func (c *ScrobbleCache) Add(entry ScrobbleEntry) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries := append(c.loadLocked(), entry)
	entries, dropped := pruneScrobbleEntries(entries, time.Now())
	if dropped > 0 {
		c.logDropped(dropped)
	}
	return c.writeLocked(entries)
}

// Remove deletes previously loaded entries from the cache. Unlike replacing the
// whole file, this preserves entries added while a retry was in flight.
func (c *ScrobbleCache) Remove(entries []ScrobbleEntry) error {
	if len(entries) == 0 {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	removeCounts := make(map[ScrobbleEntry]int, len(entries))
	for _, entry := range entries {
		removeCounts[entry]++
	}

	current := c.loadLocked()
	kept := current[:0]
	for _, entry := range current {
		if removeCounts[entry] > 0 {
			removeCounts[entry]--
			continue
		}
		kept = append(kept, entry)
	}

	kept, dropped := pruneScrobbleEntries(kept, time.Now())
	if dropped > 0 {
		c.logDropped(dropped)
	}
	return c.writeLocked(kept)
}

// Replace overwrites the cache with the given entries.
func (c *ScrobbleCache) Replace(entries []ScrobbleEntry) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries, dropped := pruneScrobbleEntries(entries, time.Now())
	if dropped > 0 {
		c.logDropped(dropped)
	}
	return c.writeLocked(entries)
}

func (c *ScrobbleCache) loadLocked() []ScrobbleEntry {
	data, err := os.ReadFile(c.cachePath())
	if err != nil {
		return nil
	}

	var entries []ScrobbleEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		c.logError("corrupt scrobble cache, discarding", err)
		return nil
	}
	return entries
}

// writeLocked atomically replaces the cache file. The caller must hold c.mu.
func (c *ScrobbleCache) writeLocked(entries []ScrobbleEntry) error {
	if len(entries) == 0 {
		if err := os.Remove(c.cachePath()); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to remove scrobble cache: %w", err)
		}
		return nil
	}

	if err := os.MkdirAll(c.dir, 0755); err != nil {
		return fmt.Errorf("failed to create scrobble cache dir: %w", err)
	}

	out, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal scrobble cache: %w", err)
	}

	path := c.cachePath()
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, out, 0644); err != nil {
		return fmt.Errorf("failed to write scrobble cache: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to replace scrobble cache: %w", err)
	}
	return nil
}

func (c *ScrobbleCache) logDropped(count int) {
	if scrobbleLogger != nil {
		scrobbleLogger.Printf("Dropped %d expired/invalid cached scrobbles", count)
	}
}

func (c *ScrobbleCache) logError(message string, err error) {
	if scrobbleLogger != nil {
		scrobbleLogger.Printf("%s: %v", message, err)
	}
}

func pruneScrobbleEntries(entries []ScrobbleEntry, now time.Time) ([]ScrobbleEntry, int) {
	cutoff := now.Add(-scrobbleCacheMaxAge)
	dropped := 0

	kept := entries[:0]
	for _, entry := range entries {
		if !validScrobbleService(entry.Service) || entry.Timestamp <= 0 || time.Unix(entry.Timestamp, 0).Before(cutoff) {
			dropped++
			continue
		}
		kept = append(kept, entry)
	}

	if len(kept) > scrobbleCacheMaxEntries {
		sort.SliceStable(kept, func(i, j int) bool {
			return kept[i].Timestamp < kept[j].Timestamp
		})
		dropped += len(kept) - scrobbleCacheMaxEntries
		kept = kept[len(kept)-scrobbleCacheMaxEntries:]
	}

	return kept, dropped
}

func validScrobbleService(service string) bool {
	switch service {
	case "fm", "lf", "lb":
		return true
	default:
		return false
	}
}
