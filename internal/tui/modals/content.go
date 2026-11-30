package modals

import (
	"strings"

	"github.com/pdfrg/must/internal/config"
)

// ContentKind separates albums from playlists/singles independently of the
// Local/Both/Subsonic source filter.
type ContentKind int

const (
	ContentAlbums ContentKind = iota
	ContentPlaylists
)

func (c ContentKind) String() string {
	switch c {
	case ContentPlaylists:
		return "Playlists & Singles"
	default:
		return "Albums"
	}
}

func (c ContentKind) ShortString() string {
	switch c {
	case ContentPlaylists:
		return "Playlists"
	default:
		return "Albums"
	}
}

func renderContentTabs(styles *config.ThemeStyles, active ContentKind, width int) string {
	labels := []string{ContentAlbums.String(), ContentPlaylists.String()}
	if width > 0 && width < 70 {
		labels = []string{ContentAlbums.ShortString(), ContentPlaylists.ShortString()}
	}
	parts := make([]string, len(labels))
	for i, label := range labels {
		if ContentKind(i) == active {
			parts[i] = styles.AccentStyle.Render("[" + label + "]")
		} else {
			parts[i] = styles.MutedStyle.Render(label)
		}
	}
	return strings.Join(parts, "  ")
}
