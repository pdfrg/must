package config

import (
	"reflect"
	"testing"
)

func TestSubsonicMultiLibraryDefaults(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Subsonic.MultiLibrary != "auto" {
		t.Fatalf("MultiLibrary = %q, want auto", cfg.Subsonic.MultiLibrary)
	}
	if len(cfg.Subsonic.AlbumLibraryIDs) != 0 || len(cfg.Subsonic.SinglesLibraryIDs) != 0 {
		t.Fatalf("library IDs should default to empty: %#v %#v",
			cfg.Subsonic.AlbumLibraryIDs, cfg.Subsonic.SinglesLibraryIDs)
	}
}

func TestApplyDefaultsNormalizesMultiLibrary(t *testing.T) {
	tests := []struct {
		mode string
		want string
	}{
		{"", "auto"},
		{"auto", "auto"},
		{"on", "on"},
		{"off", "off"},
		{"single", "single"},
		{" On ", "on"},
		{"bogus", "auto"},
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.Subsonic.MultiLibrary = tt.mode
			cfg.applyDefaults()
			if cfg.Subsonic.MultiLibrary != tt.want {
				t.Fatalf("MultiLibrary = %q, want %q", cfg.Subsonic.MultiLibrary, tt.want)
			}
		})
	}
}

func TestApplyDefaultsNormalizesLibraryIDs(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Subsonic.AlbumLibraryIDs = []int{1, 0, -1, 1, 2}
	cfg.Subsonic.SinglesLibraryIDs = []int{2, 2, 0}
	cfg.Subsonic.SingleLibraryIDs = []int{3, 3, 0}
	cfg.applyDefaults()

	if got, want := cfg.Subsonic.AlbumLibraryIDs, []int{1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("album IDs = %v, want %v", got, want)
	}
	if got, want := cfg.Subsonic.SinglesLibraryIDs, []int{2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("singles IDs = %v, want %v", got, want)
	}
	if got, want := cfg.Subsonic.SingleLibraryIDs, []int{3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("single IDs = %v, want %v", got, want)
	}
}
