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

func TestPlaylistTrackColumnShowsArtistAndPlaylistPosition(t *testing.T) {
	styles := searchTestStyles()
	l := NewLibrary(styles, nil)
	l.browseMode = BrowsePlaylists
	l.albumTracks = []models.Track{{
		TrackNum: 7, Artist: "Radiohead", Title: "Creep", Duration: 238,
	}}

	plain := ansi.Strip(l.renderTrackColumn(60, 1))
	if !strings.Contains(plain, "1. Radiohead - Creep") {
		t.Fatalf("playlist track row = %q", plain)
	}
	if strings.Contains(plain, "07.") {
		t.Fatalf("playlist track row used album track number: %q", plain)
	}
}

func TestPlaylistFilterAddsSearchResultsRow(t *testing.T) {
	styles := searchTestStyles()
	l := NewLibrary(styles, nil)
	l.SetSize(100, 20)
	l.SetSeparation(true)
	l.switchContent(ContentPlaylists)
	l.filterText = "creep"
	l.playlistSearchSeq = 1
	l.SetPlaylistSearchResults("creep", 1, []models.Track{{
		Artist: "Radiohead", Title: "Creep", Duration: 238,
	}})

	plain := ansi.Strip(l.View())
	if !strings.Contains(plain, "Search results (1)") {
		t.Fatalf("synthetic search results row missing: %q", plain)
	}
	if !strings.Contains(plain, "1. Radiohead - Creep") {
		t.Fatalf("matching track missing from playlist view: %q", plain)
	}
}

func TestMultiLibrarySetupDefaultsAssignsLibraries(t *testing.T) {
	styles := searchTestStyles()
	m := NewMultiLibrarySetup(styles)
	m.SetLibraries(
		[]api.MusicFolder{{ID: 1, Name: "Music Library"}, {ID: 2, Name: "Singles and Playlists"}},
		nil, nil, nil,
	)
	albums, singles, _ := m.selectedIDs()
	if len(albums) != 1 || albums[0] != 1 {
		t.Fatalf("albums = %v, want [1]", albums)
	}
	if len(singles) != 1 || singles[0] != 2 {
		t.Fatalf("singles = %v, want [2]", singles)
	}
}

func TestPlaylistColumnsUseRoughlyHalfWidthEach(t *testing.T) {
	styles := searchTestStyles()
	l := NewLibrary(styles, nil)
	l.SetSize(90, 20)
	l.browseMode = BrowsePlaylists
	first, second, third := l.columnWidths()
	playlistWidth := first + second
	if playlistWidth < 40 || third < 40 {
		t.Fatalf("playlist widths = %d/%d, want roughly 50/50", playlistWidth, third)
	}
}

func TestMultiLibrarySetupSingleLibrarySelection(t *testing.T) {
	styles := searchTestStyles()
	m := NewMultiLibrarySetup(styles)
	m.SetLibraries(
		[]api.MusicFolder{{ID: 1, Name: "Music Library"}, {ID: 2, Name: "Singles and Playlists"}},
		nil, nil, []int{1},
	)
	albums, singles, single := m.selectedIDs()
	if len(albums) != 0 || len(singles) != 0 {
		t.Fatalf("unexpected split assignments: albums=%v singles=%v", albums, singles)
	}
	if len(single) != 1 || single[0] != 1 {
		t.Fatalf("single = %v, want [1]", single)
	}
}
