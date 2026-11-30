package tui

import (
	"errors"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/pdfrg/must/internal/api"
	"github.com/pdfrg/must/internal/config"
	"github.com/pdfrg/must/internal/models"
)

var (
	// One cache instance for the process keeps the file mutex effective.
	defaultScrobbleCache = api.NewScrobbleCache(config.GetScrobbleCacheDir())
	scrobbleDrainMu      sync.Mutex

	errScrobbleServiceDisabled = errors.New("scrobble service not enabled")
	errUnknownScrobbleService  = errors.New("unknown scrobble service")
)

func lastFMCredentials(cfg *config.Config) (apiKey, secret string) {
	apiKey = cfg.LastFM.APIKey
	if apiKey == "" {
		apiKey = api.LastFMAPIKey
	}
	secret = cfg.LastFM.SharedSecret
	if secret == "" {
		secret = api.LastFMSharedSecret
	}
	return apiKey, secret
}

func libreFMCredentials(cfg *config.Config) (apiKey, secret string) {
	apiKey = cfg.LibreFM.APIKey
	if apiKey == "" {
		apiKey = api.LibreFMAPIKey
	}
	secret = cfg.LibreFM.SharedSecret
	if secret == "" {
		secret = api.LibreFMSharedSecret
	}
	return apiKey, secret
}

// cacheScrobbleFailure queues a failed scrobble for later retry when the
// failure looks transient. Permanent errors (bad session/API key, invalid
// parameters, auth failures) are logged but not queued, to avoid an
// ever-growing cache that can never drain.
func cacheScrobbleFailure(track models.Track, startTime time.Time, service string, err error) {
	if !api.IsRetriableScrobbleError(err) {
		logf("Not caching non-retriable %s scrobble failure for %q: %v", service, track.Title, err)
		return
	}

	entry := api.ScrobbleEntry{
		Artist:       track.Artist,
		Track:        track.Title,
		Album:        track.Album,
		DurationSecs: int(track.Duration),
		Timestamp:    startTime.Unix(),
		Service:      service,
	}
	if cacheErr := defaultScrobbleCache.Add(entry); cacheErr != nil {
		logf("Failed to cache %s scrobble for %q: %v", service, track.Title, cacheErr)
		return
	}
	logf("Cached %s scrobble for retry: %s - %s", service, track.Artist, track.Title)
}

// drainScrobbleCacheCmd retries cached scrobbles once at startup. It is a
// background command so a network outage cannot delay the UI.
func drainScrobbleCacheCmd(cfg *config.Config) tea.Cmd {
	return func() tea.Msg {
		drainCachedScrobbles(cfg)
		return nil
	}
}

func drainCachedScrobbles(cfg *config.Config) {
	drainScrobbleCache(defaultScrobbleCache, func(entry api.ScrobbleEntry) error {
		return retryCachedScrobble(cfg, entry)
	})
}

// drainScrobbleCache retries cached entries with send, removing only the ones
// that succeeded. Additions made while retries are in flight are preserved.
func drainScrobbleCache(cache *api.ScrobbleCache, send func(api.ScrobbleEntry) error) {
	scrobbleDrainMu.Lock()
	defer scrobbleDrainMu.Unlock()

	entries := cache.Load()
	if len(entries) == 0 {
		return
	}

	logf("Retrying %d cached scrobbles", len(entries))
	var sent []api.ScrobbleEntry
	// After one failure for a service, leave the rest of that service's queue
	// for the next drain. This avoids hammering an offline endpoint with one
	// timeout per cached listen.
	failedServices := make(map[string]bool)

	for _, entry := range entries {
		if failedServices[entry.Service] {
			continue
		}
		if err := send(entry); err != nil {
			failedServices[entry.Service] = true
			if !errors.Is(err, errScrobbleServiceDisabled) {
				logf("Cached %s scrobble retry failed for %q: %v", entry.Service, entry.Track, err)
			}
			continue
		}
		logf("Retried cached %s scrobble: %s - %s", entry.Service, entry.Artist, entry.Track)
		sent = append(sent, entry)
	}

	if len(sent) == 0 {
		return
	}
	if err := cache.Remove(sent); err != nil {
		logf("Failed to update scrobble cache: %v", err)
	}
}

func retryCachedScrobble(cfg *config.Config, entry api.ScrobbleEntry) error {
	track := api.LastFMTrack{
		Artist:   entry.Artist,
		Title:    entry.Track,
		Album:    entry.Album,
		Duration: entry.DurationSecs,
	}

	switch entry.Service {
	case "fm":
		apiKey, secret := lastFMCredentials(cfg)
		if !cfg.LastFM.Enabled || cfg.LastFM.SessionKey == "" || apiKey == "" || secret == "" {
			return errScrobbleServiceDisabled
		}
		return api.ScrobbleLastFM(apiKey, secret, cfg.LastFM.SessionKey, track, entry.Timestamp)
	case "lf":
		apiKey, secret := libreFMCredentials(cfg)
		if !cfg.LibreFM.Enabled || cfg.LibreFM.SessionKey == "" || apiKey == "" || secret == "" {
			return errScrobbleServiceDisabled
		}
		return api.ScrobbleLibreFM(apiKey, secret, cfg.LibreFM.SessionKey, track, entry.Timestamp)
	case "lb":
		if !cfg.ListenBrainz.Enabled || cfg.ListenBrainz.Token == "" {
			return errScrobbleServiceDisabled
		}
		lbTrack := api.ListenBrainzTrack{
			Artist: entry.Artist,
			Title:  entry.Track,
			Album:  entry.Album,
		}
		return api.SubmitListenBrainz(cfg.ListenBrainz.Token, lbTrack, entry.Timestamp)
	default:
		return errUnknownScrobbleService
	}
}
