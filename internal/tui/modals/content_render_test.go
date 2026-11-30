package modals

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/pdfrg/must/internal/api"
	"github.com/pdfrg/must/internal/models"
)

func TestSearchContentTabsRenderOnlyWhenSeparationActive(t *testing.T) {
	styles := searchTestStyles()
	s := NewSearch(styles, nil)
	s.SetSize(100, 10)

	plain := ansi.Strip(s.View())
	if strings.Contains(plain, "Playlists & Singles") {
		t.Fatalf("content tabs rendered while separation is inactive: %q", plain)
	}

	s.SetSeparation(true)
	s.SetContent(ContentPlaylists)
	plain = ansi.Strip(s.View())
	if !strings.Contains(plain, "[Playlists & Singles]") {
		t.Fatalf("playlists content tab not active: %q", plain)
	}
	if !strings.Contains(plain, "Albums") {
		t.Fatalf("albums content tab missing: %q", plain)
	}
}

func TestSearchPlaylistsContentDropsRemoteAlbumRows(t *testing.T) {
	styles := searchTestStyles()
	s := NewSearch(styles, nil)
	s.SetSize(100, 10)
	s.SetSeparation(true)
	s.SetContent(ContentPlaylists)

	s.AddSubsonicResults(
		[]api.ArtistID3{{ID: "ar", Name: "Radiohead"}},
		[]api.AlbumID3{{ID: "al", Name: "Creep", Artist: "Radiohead"}},
		[]models.Track{{Title: "Creep", Artist: "Radiohead", Album: "Creep"}},
	)
	plain := ansi.Strip(s.View())
	if strings.Contains(plain, "Album:") || strings.Contains(plain, "Artist:") {
		t.Fatalf("playlists content rendered album/artist rows: %q", plain)
	}
	if !strings.Contains(plain, "Creep") {
		t.Fatalf("playlists content missing track row: %q", plain)
	}
}

func TestLibraryContentTabsAndHelp(t *testing.T) {
	styles := searchTestStyles()
	l := NewLibrary(styles, nil)
	l.SetSize(100, 20)
	l.SetSeparation(true)

	if top := ansi.Strip(l.renderTopBar()); !strings.Contains(top, "[Albums]") {
		t.Fatalf("albums tab not active: %q", top)
	}
	help := ansi.Strip(l.renderHelpLine())
	if !strings.Contains(help, "alt+a/p") || !strings.Contains(help, "genre") {
		t.Fatalf("albums help missing content/genre hints: %q", help)
	}

	l.switchContent(ContentPlaylists)
	if top := ansi.Strip(l.renderTopBar()); !strings.Contains(top, "[Playlists & Singles]") {
		t.Fatalf("playlists tab not active: %q", top)
	}
	help = ansi.Strip(l.renderHelpLine())
	if !strings.Contains(help, "alt+a/p") || strings.Contains(help, "genre") {
		t.Fatalf("playlists help should not advertise genre cycling: %q", help)
	}
}
