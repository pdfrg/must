package api

import (
	"errors"
	"fmt"
	"net/http"
)

// ScrobbleError describes a scrobbling service rejection or transport failure.
// Temporary indicates that retrying the same submission later may succeed.
type ScrobbleError struct {
	Service    string
	Code       int // Audioscrobbler numeric error code, if any
	HTTPStatus int // HTTP status, if the request reached the server
	Message    string
	Temporary  bool
}

func (e *ScrobbleError) Error() string {
	switch {
	case e.Code != 0:
		return fmt.Sprintf("%s error %d: %s", e.Service, e.Code, e.Message)
	case e.HTTPStatus != 0:
		return fmt.Sprintf("%s submit error (HTTP %d): %s", e.Service, e.HTTPStatus, e.Message)
	case e.Message != "":
		return fmt.Sprintf("%s: %s", e.Service, e.Message)
	default:
		return e.Service
	}
}

// IsRetriableScrobbleError reports whether a failed scrobble is worth caching
// and retrying later. Permanent failures (bad session key, bad API key, bad
// parameters, authentication errors) are not cached.
func IsRetriableScrobbleError(err error) bool {
	var scrobbleErr *ScrobbleError
	return errors.As(err, &scrobbleErr) && scrobbleErr.Temporary
}

func retriableAudioScrobblerCode(code int) bool {
	switch code {
	case 8, // Operation failed
		11, // Service offline
		16, // Temporary error
		29: // Rate limit exceeded
		return true
	default:
		return false
	}
}

func retriableHTTPStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}
