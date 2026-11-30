package api

import "testing"

func TestAudioScrobblerErrorFromBody(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		want      string
		retriable bool
	}{
		{"success", `{"scrobbles":{"@attr":{"accepted":1}}}`, "", false},
		{"invalid session", `{"error":9,"message":"Invalid session key"}`, "lastfm error 9: Invalid session key", false},
		{"not authorized", `{"error":14,"message":"Unauthorized token"}`, "lastfm error 14: Unauthorized token", false},
		{"temporary error", `{"error":16,"message":"Temporary error"}`, "lastfm error 16: Temporary error", true},
		{"service offline", `{"error":11,"message":"Service offline"}`, "lastfm error 11: Service offline", true},
		{"rate limited", `{"error":29,"message":"Rate limit exceeded"}`, "lastfm error 29: Rate limit exceeded", true},
		{"non-json", `<html>challenge</html>`, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := audioScrobblerErrorFromBody([]byte(tt.body), "lastfm")
			if tt.want == "" {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if got := IsRetriableScrobbleError(err); got != tt.retriable {
				t.Errorf("IsRetriableScrobbleError() = %v, want %v", got, tt.retriable)
			}
		})
	}
}

func TestGenerateLastFMSig(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]string
		secret string
		want   string
	}{
		{
			name: "token request",
			params: map[string]string{
				"method":  "auth.gettoken",
				"api_key": "abc",
			},
			secret: "secret",
			want:   "02800112d2cec60e21c00131c9b671f7",
		},
		{
			name: "format is excluded from signature",
			params: map[string]string{
				"method":  "auth.gettoken",
				"api_key": "abc",
				"format":  "json",
			},
			secret: "secret",
			want:   "02800112d2cec60e21c00131c9b671f7",
		},
		{
			name: "libre.fm camel-case method",
			params: map[string]string{
				"method":  "auth.getToken",
				"api_key": "abc",
				"sk":      "xyz",
			},
			secret: "secret",
			want:   "add3bcd155f6cefaec402669370f7e56",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := generateLastFMSig(tt.params, tt.secret)
			if got != tt.want {
				t.Errorf("generateLastFMSig() = %q, want %q", got, tt.want)
			}
		})
	}
}
