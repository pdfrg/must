package api

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

const (
	lastFMBaseURL      = "https://ws.audioscrobbler.com/2.0/"
	lastFMAuthBaseURL  = "https://www.last.fm/api/auth/"
	libreFMBaseURL     = "https://libre.fm/2.0/"
	libreFMAuthBaseURL = "https://libre.fm/api/auth/"
)

// LastFMAPIKey/LastFMSharedSecret and LibreFMAPIKey/LibreFMSharedSecret are
// injected at build time via -ldflags (see Makefile). Config values take
// precedence; these serve as fallback defaults so users don't need their own
// app credentials.
var LastFMAPIKey = ""
var LastFMSharedSecret = ""
var LibreFMAPIKey = ""
var LibreFMSharedSecret = ""

type LastFMSession struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Subscriber bool   `json:"subscriber"`
}

type LastFMTrack struct {
	Artist   string `json:"artist"`
	Title    string `json:"name"`
	Album    string `json:"album"`
	MBID     string `json:"mbid"`
	Duration int    `json:"duration"`
}

func GetLastFMAuthToken(apiKey, secret string) (string, error) {
	return getAuthToken(lastFMBaseURL, "auth.gettoken", "lastfm", apiKey, secret)
}

func GetLibreFMAuthToken(apiKey, secret string) (string, error) {
	return getAuthToken(libreFMBaseURL, "auth.getToken", "librefm", apiKey, secret)
}

func getAuthToken(baseURL, method, label, apiKey, secret string) (string, error) {
	params := map[string]string{
		"method":  method,
		"api_key": apiKey,
	}

	sig := generateLastFMSig(params, secret)
	params["api_sig"] = sig
	params["format"] = "json"

	body, err := audioScrobblerRequest(baseURL, label, params)
	if err != nil {
		return "", err
	}

	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("%s parse error: %w", label, err)
	}
	if resp.Token == "" {
		if apiErr := audioScrobblerErrorFromBody(body, label); apiErr != nil {
			return "", apiErr
		}
	}

	return resp.Token, nil
}

func GetLastFMAuthURL(apiKey, token string) string {
	return fmt.Sprintf("%s?api_key=%s&token=%s", lastFMAuthBaseURL, apiKey, token)
}

func GetLibreFMAuthURL(apiKey, token string) string {
	return fmt.Sprintf("%s?api_key=%s&token=%s", libreFMAuthBaseURL, apiKey, token)
}

func GetLastFMSession(apiKey, secret, token string) (*LastFMSession, error) {
	return getAuthSession(lastFMBaseURL, "auth.getsession", "lastfm", apiKey, secret, token)
}

func GetLibreFMSession(apiKey, secret, token string) (*LastFMSession, error) {
	return getAuthSession(libreFMBaseURL, "auth.getSession", "librefm", apiKey, secret, token)
}

func getAuthSession(baseURL, method, label, apiKey, secret, token string) (*LastFMSession, error) {
	params := map[string]string{
		"method":  method,
		"api_key": apiKey,
		"token":   token,
	}

	sig := generateLastFMSig(params, secret)
	params["api_sig"] = sig
	params["format"] = "json"

	body, err := audioScrobblerRequest(baseURL, label, params)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Session LastFMSession `json:"session"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("%s parse error: %w", label, err)
	}
	if resp.Session.Key == "" {
		if apiErr := audioScrobblerErrorFromBody(body, label); apiErr != nil {
			return nil, apiErr
		}
	}

	return &resp.Session, nil
}

func ScrobbleLastFM(apiKey, secret, sessionKey string, track LastFMTrack, timestamp int64) error {
	return scrobble(lastFMBaseURL, http.MethodGet, "track.scrobble", "Last.fm", apiKey, secret, sessionKey, track, timestamp)
}

func ScrobbleLibreFM(apiKey, secret, sessionKey string, track LastFMTrack, timestamp int64) error {
	// Libre.fm rejects write methods sent as GET; use POST for writes.
	return scrobble(libreFMBaseURL, http.MethodPost, "track.scrobble", "Libre.fm", apiKey, secret, sessionKey, track, timestamp)
}

func scrobble(baseURL, requestMethod, method, label, apiKey, secret, sessionKey string, track LastFMTrack, timestamp int64) error {
	params := map[string]string{
		"method":    method,
		"api_key":   apiKey,
		"sk":        sessionKey,
		"artist":    track.Artist,
		"track":     track.Title,
		"album":     track.Album,
		"timestamp": fmt.Sprintf("%d", timestamp),
	}

	if track.MBID != "" {
		params["mbid"] = track.MBID
	}

	sig := generateLastFMSig(params, secret)
	params["api_sig"] = sig
	params["format"] = "json"

	body, err := audioScrobblerRequestMethod(requestMethod, baseURL, label, params)
	if err == nil {
		err = audioScrobblerErrorFromBody(body, label)
	}
	if err != nil {
		if scrobbleLogger != nil {
			scrobbleLogger.Printf("%s scrobble failed for %q: %v", label, track.Title, err)
		}
	} else if scrobbleLogger != nil {
		scrobbleLogger.Printf("%s scrobbled %q", label, track.Title)
	}
	return err
}

func UpdateNowPlayingLastFM(apiKey, secret, sessionKey string, track LastFMTrack) error {
	return updateNowPlaying(lastFMBaseURL, http.MethodGet, "track.updatenowplaying", "Last.fm", apiKey, secret, sessionKey, track)
}

func UpdateNowPlayingLibreFM(apiKey, secret, sessionKey string, track LastFMTrack) error {
	return updateNowPlaying(libreFMBaseURL, http.MethodPost, "track.updateNowPlaying", "Libre.fm", apiKey, secret, sessionKey, track)
}

func updateNowPlaying(baseURL, requestMethod, method, label, apiKey, secret, sessionKey string, track LastFMTrack) error {
	params := map[string]string{
		"method":  method,
		"api_key": apiKey,
		"sk":      sessionKey,
		"artist":  track.Artist,
		"track":   track.Title,
		"album":   track.Album,
	}

	if track.Duration > 0 {
		params["duration"] = fmt.Sprintf("%d", track.Duration)
	}

	sig := generateLastFMSig(params, secret)
	params["api_sig"] = sig
	params["format"] = "json"

	body, err := audioScrobblerRequestMethod(requestMethod, baseURL, label, params)
	if err == nil {
		err = audioScrobblerErrorFromBody(body, label)
	}
	if err != nil {
		if scrobbleLogger != nil {
			scrobbleLogger.Printf("%s NowPlaying failed for %q: %v", label, track.Title, err)
		}
	} else if scrobbleLogger != nil {
		scrobbleLogger.Printf("%s NowPlaying %q", label, track.Title)
	}
	return err
}

func audioScrobblerRequest(baseURL, label string, params map[string]string) ([]byte, error) {
	return audioScrobblerRequestMethod(http.MethodGet, baseURL, label, params)
}

func audioScrobblerRequestMethod(requestMethod, baseURL, label string, params map[string]string) ([]byte, error) {
	var req *http.Request
	var err error

	if requestMethod == http.MethodPost {
		form := url.Values{}
		for k, v := range params {
			form.Set(k, v)
		}
		req, err = http.NewRequest(http.MethodPost, baseURL, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		u, _ := url.Parse(baseURL)
		q := u.Query()
		for k, v := range params {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()

		req, err = http.NewRequest(http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, &ScrobbleError{Service: label, Message: fmt.Sprintf("request failed: %v", err), Temporary: true}
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &ScrobbleError{Service: label, Message: fmt.Sprintf("read error: %v", err), Temporary: true}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(body))
		if len(message) > 300 {
			message = message[:300] + "..."
		}
		return nil, &ScrobbleError{
			Service:    label,
			HTTPStatus: resp.StatusCode,
			Message:    message,
			Temporary:  retriableHTTPStatus(resp.StatusCode),
		}
	}

	return body, nil
}

func audioScrobblerErrorFromBody(body []byte, label string) error {
	var result struct {
		Error   int    `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil
	}
	if result.Error != 0 {
		return &ScrobbleError{
			Service:   label,
			Code:      result.Error,
			Message:   result.Message,
			Temporary: retriableAudioScrobblerCode(result.Error),
		}
	}
	return nil
}

func generateLastFMSig(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "format" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(params[k])
	}
	b.WriteString(secret)

	hash := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(hash[:])
}
