package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type audioScrobblerAuth struct {
	baseURL       string
	authBaseURL   string
	tokenMethod   string
	sessionMethod string
	label         string
	missingErr    string
}

// LastFMDoAuth runs the one-time Last.fm authorization flow.
// It opens the browser for the user to grant access, then fetches the session key.
// Returns the session key or an error.
func LastFMDoAuth(apiKey, sharedSecret string) (string, error) {
	return doAuth(audioScrobblerAuth{
		baseURL:       lastFMBaseURL,
		authBaseURL:   lastFMAuthBaseURL,
		tokenMethod:   "auth.gettoken",
		sessionMethod: "auth.getSession",
		label:         "Last.fm",
		missingErr:    "last.fm API key and secret not configured\nSet them in ~/.config/must/config.toml:\n\n  [lastfm]\n  api_key = \"your_api_key\"\n  shared_secret = \"your_shared_secret\"\n\nGet credentials at: https://www.last.fm/api/account/create",
	}, apiKey, sharedSecret)
}

// LibreFMDoAuth runs the one-time Libre.fm authorization flow.
// Libre.fm exposes a Last.fm-compatible API, so the token flow is identical.
func LibreFMDoAuth(apiKey, sharedSecret string) (string, error) {
	return doAuth(audioScrobblerAuth{
		baseURL:       libreFMBaseURL,
		authBaseURL:   libreFMAuthBaseURL,
		tokenMethod:   "auth.getToken",
		sessionMethod: "auth.getSession",
		label:         "Libre.fm",
		missingErr:    "libre.fm API key and secret not configured\nSet them in ~/.config/must/config.toml:\n\n  [librefm]\n  api_key = \"your_api_key\"\n  shared_secret = \"your_shared_secret\"\n\nGet credentials at: https://libre.fm/api-keys.php",
	}, apiKey, sharedSecret)
}

func doAuth(flow audioScrobblerAuth, apiKey, sharedSecret string) (string, error) {
	if apiKey == "" || sharedSecret == "" {
		return "", fmt.Errorf("%s", flow.missingErr)
	}

	client := &http.Client{Timeout: 10 * time.Second}

	// Step 1: Get a request token
	token, err := getAuthToken(flow.baseURL, flow.tokenMethod, flow.label, apiKey, sharedSecret)
	if err != nil {
		return "", fmt.Errorf("failed to get request token: %w", err)
	}
	fmt.Printf("Request token obtained: %s\n", token)

	// Step 2: Open browser for user authorization
	authURL := fmt.Sprintf("%s?api_key=%s&token=%s", flow.authBaseURL, apiKey, token)
	fmt.Printf("Opening browser for authorization...\n")
	fmt.Printf("If the browser doesn't open, visit this URL:\n  %s\n\n", authURL)
	OpenBrowser(authURL)

	// Step 3: Poll for session key (user must authorize in browser first)
	fmt.Println("Waiting for authorization (press Ctrl+C to cancel)...")
	sessionKey, err := pollSession(client, flow, apiKey, sharedSecret, token)
	if err != nil {
		return "", fmt.Errorf("failed to get session: %w", err)
	}

	fmt.Println("Authorization successful!")
	return sessionKey, nil
}

func pollSession(client *http.Client, flow audioScrobblerAuth, apiKey, secret, token string) (string, error) {
	deadline := time.Now().Add(5 * time.Minute)

	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)

		params := map[string]string{
			"method":  flow.sessionMethod,
			"api_key": apiKey,
			"token":   token,
		}

		sig := generateLastFMSig(params, secret)
		params["api_sig"] = sig
		params["format"] = "json"

		body, err := audioScrobblerRequest(flow.baseURL, flow.label, params)
		if err != nil {
			fmt.Printf("  Retrying... (%v)\n", err)
			continue
		}

		var result struct {
			Session struct {
				Key  string `json:"key"`
				Name string `json:"name"`
			} `json:"session"`
			Error   int    `json:"error"`
			Message string `json:"message"`
		}

		if err := json.Unmarshal(body, &result); err != nil {
			continue
		}

		if result.Session.Key != "" {
			fmt.Printf("  Authorized as: %s\n", result.Session.Name)
			return result.Session.Key, nil
		}

		// Error 14 = token not authorized yet, keep polling
		if result.Error == 14 {
			fmt.Print(".")
			continue
		}

		// Other errors are fatal
		return "", fmt.Errorf("%s error %d: %s", flow.label, result.Error, result.Message)
	}

	return "", fmt.Errorf("authorization timed out after 5 minutes")
}
