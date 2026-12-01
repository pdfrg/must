package modals

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/pdfrg/must/internal/api"
	"github.com/pdfrg/must/internal/config"
	"github.com/pdfrg/must/internal/db"
	"github.com/pdfrg/must/internal/genre"
	"github.com/pdfrg/must/internal/models"
	"github.com/pdfrg/must/internal/playlist"
)

type LibraryModalMsg struct {
	PlayTracks     []models.Track
	PlayIndex      int
	Enqueue        []models.Track
	EnqueueNext    []models.Track
	FavoriteToggle *models.Track
	Closed         bool
}

type FocusPane int

const (
	FocusArtists FocusPane = iota
	FocusAlbums
	FocusTracks
)

const libraryContentStartRow = 2

type libraryPaneBounds struct {
	pane  FocusPane
	x     int
	width int
}

type BrowseMode int

const (
	BrowseArtists BrowseMode = iota
	BrowseGenres
	BrowsePlaylists
)

type artistDisplay struct {
	Name       string
	IsSubsonic bool
	SubsonicID string
}

type genreDisplay struct {
	Name       string
	IsSubsonic bool
}

type playlistDisplay struct {
	Name            string
	IsSubsonic      bool
	SubsonicID      string
	TrackCount      int
	IsSearchResults bool
}

const playlistSearchResultsName = "Search results"

type Library struct {
	styles *config.ThemeStyles
	db     *db.LibraryDB
	width  int
	height int

	allArtists  []artistDisplay
	allAlbums   []models.AlbumEntry
	artists     []artistDisplay
	albums      []models.AlbumEntry
	albumTracks []models.Track
	focusPane   FocusPane
	browseMode  BrowseMode

	artistCursor       int
	artistScrollOffset int
	albumCursor        int
	albumScrollOffset  int
	trackCursor        int
	trackScrollOffset  int

	genres            []genreDisplay
	allGenres         []genreDisplay
	genreCursor       int
	genreScrollOffset int

	localPlaylistNames   []string
	subsonicPlaylists    []api.PlaylistInfo
	playlists            []playlistDisplay
	allPlaylists         []playlistDisplay
	playlistSearchTracks []models.Track
	playlistSearchSeq    int
	filteredPlaylists    []playlistDisplay
	playlistCursor       int
	playlistScrollOffset int

	filterText     string
	filtering      bool
	baseTracks     []models.Track
	favoritesOnly  bool
	favLocalTracks []models.Track
	favSubTracks   []models.Track
	favNotice      string
	// PendingFetchStarred is polled by the parent TUI, which owns the
	// Subsonic client; the parent answers via SetStarredTracks.
	PendingFetchStarred bool
	filteredArtists     []artistDisplay
	filteredAlbums      []models.AlbumEntry
	filteredGenres      []genreDisplay
	enqueueNextMode     bool
	albumSort           string
	source              SearchSource
	content             ContentKind
	separationActive    bool

	subsonicBadge string

	localArtistNames       []string
	subsonicArtistEntries  []api.ArtistID3
	subsonicAlbumIDs       []string
	subsonicAlbumsByArtist map[string][]api.AlbumID3
	subsonicTracksByAlbum  map[string][]models.Track

	localGenreNames       []string
	subsonicGenreEntries  []api.GenreID3
	subsonicAlbumsByGenre map[string][]api.AlbumID3

	PendingFetchArtistID   string
	PendingFetchAlbumID    string
	PendingFetchGenreName  string
	PendingFetchPlaylistID string

	mouseFocusOnHover bool

	// Wheel acceleration state: hi-res wheels emit a burst of events per
	// physical notch. Events inside the coalesce window are counted as
	// pending; the next honored event converts them into a larger step so
	// slow ticks move 1 row (precise) and fast flicks move up to 5 (fast).
	lastWheelAt  time.Time
	wheelPending int
	lastWheelUp  bool
}

func NewLibrary(styles *config.ThemeStyles, libraryDB *db.LibraryDB) *Library {
	return &Library{
		styles:                 styles,
		db:                     libraryDB,
		focusPane:              FocusArtists,
		source:                 SearchBoth,
		subsonicAlbumsByArtist: make(map[string][]api.AlbumID3),
		subsonicTracksByAlbum:  make(map[string][]models.Track),
		subsonicAlbumsByGenre:  make(map[string][]api.AlbumID3),
	}
}

func (l *Library) SetEnqueueNextMode(next bool) {
	l.enqueueNextMode = next
}

func (l *Library) InPlaylistMode() bool {
	return l.browseMode == BrowsePlaylists
}

func (l *Library) SetSize(width, height int) {
	l.width = width
	l.height = height
}

func (l *Library) SetMouseFocusOnHover(enabled bool) {
	l.mouseFocusOnHover = enabled
}

func (l *Library) SetSubsonicBadge(badge string) { l.subsonicBadge = badge }

func (l *Library) FilterText() string { return l.filterText }

func (l *Library) playlistTrackSearchEnabled() bool {
	return l.separationActive && !l.favoritesOnly && l.browseMode == BrowsePlaylists && l.source != SearchLocal
}

func (l *Library) playlistTrackSearchCmd() tea.Cmd {
	if !l.playlistTrackSearchEnabled() || l.filterText == "" {
		l.clearPlaylistSearchResults()
		return nil
	}
	l.playlistSearchTracks = nil
	l.playlistSearchSeq++
	seq := l.playlistSearchSeq
	l.refreshPlaylistList()
	query := l.filterText
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return LibraryPlaylistSearchDebounceMsg{Query: query, Seq: seq}
	})
}

func (l *Library) clearPlaylistSearchResults() {
	if len(l.playlistSearchTracks) == 0 {
		return
	}
	l.playlistSearchTracks = nil
	l.playlistSearchSeq++
	l.refreshPlaylistList()
}

func (l *Library) refreshPlaylistList() {
	if l.filterText != "" {
		l.applyFilter()
		return
	}
	l.applyPlaylistSourceFilter()
}

func (l *Library) SetPlaylistSearchResults(query string, seq int, tracks []models.Track) {
	if seq != l.playlistSearchSeq || query != l.filterText || !l.playlistTrackSearchEnabled() {
		return
	}
	l.playlistSearchTracks = tracks
	l.playlistCursor = 0
	l.playlistScrollOffset = 0
	l.applyFilter()
}

func (l *Library) Content() ContentKind {
	if l.browseMode == BrowsePlaylists {
		return ContentPlaylists
	}
	if l.content == ContentPlaylists {
		return ContentPlaylists
	}
	return ContentAlbums
}

func (l *Library) SeparationActive() bool { return l.separationActive }

func (l *Library) SetSeparation(active bool) {
	if l.separationActive == active {
		return
	}
	l.separationActive = active
	if !active {
		l.content = ContentAlbums
		if l.browseMode == BrowsePlaylists {
			l.browseMode = BrowseArtists
			l.applySourceFilter()
		}
		if l.favoritesOnly {
			l.rebuildFavorites()
		}
		return
	}
	if l.browseMode == BrowsePlaylists {
		l.content = ContentPlaylists
	}
}

func (l *Library) switchContent(content ContentKind) {
	if l.Content() == content {
		return
	}
	l.filterText = ""
	l.filtering = false
	l.baseTracks = nil
	l.focusPane = FocusArtists
	l.albums = nil
	l.allAlbums = nil
	l.albumTracks = nil
	l.albumCursor = 0
	l.albumScrollOffset = 0
	l.trackCursor = 0
	l.trackScrollOffset = 0
	l.PendingFetchArtistID = ""
	l.PendingFetchAlbumID = ""
	l.PendingFetchGenreName = ""
	l.PendingFetchPlaylistID = ""
	l.clearPlaylistSearchResults()

	switch content {
	case ContentPlaylists:
		l.content = ContentPlaylists
		l.browseMode = BrowsePlaylists
		l.filteredArtists = nil
		l.loadPlaylists()
	default:
		l.content = ContentAlbums
		l.browseMode = BrowseArtists
		l.filteredArtists = nil
		l.applySourceFilter()
	}
}

func (l *Library) SetAlbumSort(sort string) {
	l.albumSort = sort
	if len(l.allAlbums) > 0 {
		if l.browseMode == BrowseGenres && len(l.genres) > 0 && l.genreCursor < len(l.genres) {
			l.loadAlbumsForGenre()
		} else if len(l.artists) > 0 && l.artistCursor < len(l.artists) {
			l.LoadAlbumsForArtist()
		}
	}
}

func (l *Library) SetSource(src SearchSource) {
	if l.source == src {
		return
	}
	l.source = src
	if l.favoritesOnly {
		l.filterText = ""
		l.maybeRequestStarred()
		l.rebuildFavorites()
		return
	}
	l.filterText = ""
	switch l.browseMode {
	case BrowseGenres:
		l.applyGenreSourceFilter()
	case BrowsePlaylists:
		l.applyPlaylistSourceFilter()
	default:
		l.applySourceFilter()
	}
}

func (l *Library) cycleSource() {
	l.source = (l.source + 1) % 3
	if l.favoritesOnly {
		l.filterText = ""
		l.maybeRequestStarred()
		l.rebuildFavorites()
		return
	}
	l.filterText = ""
	switch l.browseMode {
	case BrowseGenres:
		l.applyGenreSourceFilter()
	case BrowsePlaylists:
		l.applyPlaylistSourceFilter()
	default:
		l.applySourceFilter()
	}
}

func (l *Library) applySourceFilter() {
	var filtered []artistDisplay
	switch l.source {
	case SearchLocal:
		for _, a := range l.allArtists {
			if !a.IsSubsonic {
				filtered = append(filtered, a)
			}
		}
	case SearchSubsonic:
		for _, a := range l.allArtists {
			if a.IsSubsonic {
				filtered = append(filtered, a)
			}
		}
	default:
		filtered = l.allArtists
	}
	l.artists = filtered
	l.filteredArtists = nil
	if l.artistCursor >= len(l.artists) {
		l.artistCursor = 0
		l.artistScrollOffset = 0
	}
	if len(l.artists) > 0 && l.artistCursor < len(l.artists) {
		l.LoadAlbumsForArtist()
	} else {
		l.albums = nil
		l.allAlbums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
}

func (l *Library) applyGenreSourceFilter() {
	var filtered []genreDisplay
	switch l.source {
	case SearchLocal:
		for _, g := range l.allGenres {
			if !g.IsSubsonic {
				filtered = append(filtered, g)
			}
		}
	case SearchSubsonic:
		for _, g := range l.allGenres {
			if g.IsSubsonic {
				filtered = append(filtered, g)
			}
		}
	default:
		filtered = l.allGenres
	}
	l.genres = filtered
	l.filteredGenres = nil
	if l.genreCursor >= len(l.genres) {
		l.genreCursor = 0
		l.genreScrollOffset = 0
	}
	if len(l.genres) > 0 && l.genreCursor < len(l.genres) {
		l.loadAlbumsForGenre()
	} else {
		l.albums = nil
		l.allAlbums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
}

func (l *Library) rebuildDisplay() {
	var combined []artistDisplay
	seen := make(map[string]bool)
	for _, name := range l.localArtistNames {
		combined = append(combined, artistDisplay{Name: name})
		seen[strings.ToLower(name)] = true
	}
	for _, a := range l.subsonicArtistEntries {
		combined = append(combined, artistDisplay{
			Name:       a.Name,
			IsSubsonic: true,
			SubsonicID: a.ID,
		})
	}
	sort.Slice(combined, func(i, j int) bool {
		return strings.ToLower(combined[i].Name) < strings.ToLower(combined[j].Name)
	})
	l.allArtists = combined
	l.filteredArtists = nil
	l.applySourceFilter()
}

func (l *Library) SetArtists(artists []string) {
	l.localArtistNames = artists
	l.rebuildDisplay()
	l.filterText = ""
	l.loadPlaylists()
}

func (l *Library) SetSubsonicArtists(artists []api.ArtistID3) {
	l.PendingFetchArtistID = ""
	l.subsonicArtistEntries = artists
	if l.favoritesOnly {
		// Normal-mode fetch landing mid-favorites: keep the cache for
		// later, but never touch the favorites panes.
		return
	}
	// rebuildDisplay -> applySourceFilter already loads albums+tracks for
	// the current selection (or triggers the Subsonic fetch), so don't
	// wipe the panes here: that blanked local selections whenever the
	// background artists response arrived mid-scroll.
	l.rebuildDisplay()
	// Load albums for the currently selected artist if it's Subsonic
	if len(l.artists) > 0 && l.artistCursor < len(l.artists) {
		if l.artists[l.artistCursor].IsSubsonic {
			l.LoadAlbumsForArtist()
		}
	}
}

// InvalidateSubsonicAlbumCache drops cached getArtist results so a rebuilt
// album-ID index is applied to fresh album lists instead of stale ones.
func (l *Library) InvalidateSubsonicAlbumCache() {
	clear(l.subsonicAlbumsByArtist)
}

func (l *Library) SetSubsonicAlbums(artistID string, albums []api.AlbumID3) {
	l.PendingFetchAlbumID = ""
	l.subsonicAlbumsByArtist[artistID] = albums
	if l.favoritesOnly {
		return
	}
	// Only touch the visible panes if the response is still for the
	// currently selected artist; otherwise just keep it cached for when
	// the user navigates back (scrolling fires one fetch per artist and
	// responses can arrive out of order).
	if len(l.artists) == 0 || l.artistCursor >= len(l.artists) {
		return
	}
	entry := l.artists[l.artistCursor]
	if !entry.IsSubsonic || entry.SubsonicID != artistID {
		return
	}
	l.loadSubsonicAlbumsForArtist(entry.SubsonicID)
}

func (l *Library) SetSubsonicTracks(albumID string, tracks []models.Track) {
	l.subsonicTracksByAlbum[albumID] = tracks
	if l.favoritesOnly {
		return
	}
	// Same staleness guard as albums: only display if this is still the
	// selected album. Playlist/search responses carry no albumID and are
	// routed by the caller, so an empty albumID always displays.
	if albumID != "" && (l.albumCursor >= len(l.subsonicAlbumIDs) || l.subsonicAlbumIDs[l.albumCursor] != albumID) {
		return
	}
	l.loadSubsonicTracksForAlbum()
}

func (l *Library) loadSubsonicAlbumsForArtist(artistID string) {
	if albums, ok := l.subsonicAlbumsByArtist[artistID]; ok {
		entries := make([]models.AlbumEntry, len(albums))
		ids := make([]string, len(albums))
		for i, a := range albums {
			entries[i] = models.AlbumEntry{Name: a.Name, Year: a.Year}
			ids[i] = a.ID
		}
		sortSubsonicAlbums(entries, ids, l.albumSort)
		l.allAlbums = entries
		l.albums = entries
		l.subsonicAlbumIDs = ids
		l.filteredAlbums = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.albumTracks = nil
		l.loadSubsonicTracksForAlbum()
	} else {
		l.allAlbums = nil
		l.albums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.PendingFetchArtistID = artistID
	}
}

func (l *Library) loadSubsonicTracksForAlbum() {
	if l.albumCursor >= len(l.subsonicAlbumIDs) {
		l.albumTracks = nil
		return
	}
	id := l.subsonicAlbumIDs[l.albumCursor]
	if tracks, ok := l.subsonicTracksByAlbum[id]; ok {
		l.albumTracks = tracks
		l.trackCursor = 0
		l.trackScrollOffset = 0
		return
	}
	// Never leave the previous album's tracks on screen while waiting:
	// show empty until the fetch for this album lands.
	l.albumTracks = nil
	l.trackCursor = 0
	l.trackScrollOffset = 0
	if l.PendingFetchArtistID == "" {
		l.PendingFetchAlbumID = id
	}
}

func (l *Library) rebuildGenreDisplay() {
	var combined []genreDisplay
	seen := make(map[string]bool)
	for _, name := range l.localGenreNames {
		combined = append(combined, genreDisplay{Name: name})
		seen[strings.ToLower(name)] = true
	}
	for _, g := range l.subsonicGenreEntries {
		for _, part := range genre.Split(g.Value) {
			low := strings.ToLower(part)
			if !seen[low] {
				combined = append(combined, genreDisplay{Name: part, IsSubsonic: true})
				seen[low] = true
			}
		}
	}
	sort.Slice(combined, func(i, j int) bool {
		return strings.ToLower(combined[i].Name) < strings.ToLower(combined[j].Name)
	})
	l.allGenres = combined
	l.filteredGenres = nil
	l.applyGenreSourceFilter()
}

func (l *Library) SetSubsonicGenres(genres []api.GenreID3) {
	l.PendingFetchGenreName = ""
	l.subsonicGenreEntries = genres
	if l.favoritesOnly {
		return
	}
	l.rebuildGenreDisplay()
	if l.browseMode == BrowseGenres && len(l.genres) > 0 && l.genreCursor < len(l.genres) {
		if l.genres[l.genreCursor].IsSubsonic {
			l.loadAlbumsForGenre()
		}
	}
}

func (l *Library) loadPlaylists() {
	if l.db == nil {
		return
	}
	var names []string
	dir := config.GetPlaylistSaveDir()
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			lower := strings.ToLower(e.Name())
			if !strings.HasSuffix(lower, ".m3u") && !strings.HasSuffix(lower, ".m3u8") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".m3u")
			name = strings.TrimSuffix(name, ".m3u8")
			names = append(names, name)
		}
	}
	sort.Strings(names)
	l.localPlaylistNames = names
	l.rebuildPlaylistDisplay()
	if len(l.playlists) > 0 && l.playlistCursor < len(l.playlists) {
		l.loadPlaylistTracks()
	}
}

func (l *Library) SetSubsonicPlaylists(playlists []api.PlaylistInfo) {
	l.subsonicPlaylists = playlists
	if l.favoritesOnly {
		return
	}
	l.rebuildPlaylistDisplay()
	if l.browseMode == BrowsePlaylists && len(l.playlists) > 0 && l.playlistCursor < len(l.playlists) {
		if l.playlists[l.playlistCursor].IsSubsonic {
			l.loadPlaylistTracks()
		}
	}
}

func (l *Library) rebuildPlaylistDisplay() {
	var combined []playlistDisplay
	seen := make(map[string]bool)
	for _, name := range l.localPlaylistNames {
		count := 0
		if pl, err := playlist.Load(config.GetPlaylistSavePath(name)); err == nil {
			count = len(pl.Tracks)
		}
		combined = append(combined, playlistDisplay{Name: name, TrackCount: count})
		seen[strings.ToLower(name)] = true
	}
	for _, p := range l.subsonicPlaylists {
		combined = append(combined, playlistDisplay{
			Name: p.Name, IsSubsonic: true, SubsonicID: p.ID, TrackCount: p.SongCount,
		})
	}
	sort.Slice(combined, func(i, j int) bool {
		return strings.ToLower(combined[i].Name) < strings.ToLower(combined[j].Name)
	})
	l.allPlaylists = combined
	l.filteredPlaylists = nil
	l.applyPlaylistSourceFilter()
}

func (l *Library) withPlaylistSearchResults(items []playlistDisplay) []playlistDisplay {
	if !l.playlistTrackSearchEnabled() || len(l.playlistSearchTracks) == 0 {
		return items
	}
	out := make([]playlistDisplay, 0, len(items)+1)
	out = append(out, playlistDisplay{
		Name:            playlistSearchResultsName,
		TrackCount:      len(l.playlistSearchTracks),
		IsSearchResults: true,
	})
	return append(out, items...)
}

func (l *Library) applyPlaylistSourceFilter() {
	var filtered []playlistDisplay
	switch l.source {
	case SearchLocal:
		for _, p := range l.allPlaylists {
			if !p.IsSubsonic {
				filtered = append(filtered, p)
			}
		}
	case SearchSubsonic:
		for _, p := range l.allPlaylists {
			if p.IsSubsonic {
				filtered = append(filtered, p)
			}
		}
	default:
		filtered = l.allPlaylists
	}
	filtered = l.withPlaylistSearchResults(filtered)
	l.playlists = filtered
	l.filteredPlaylists = nil
	if l.playlistCursor >= len(l.playlists) {
		l.playlistCursor = 0
		l.playlistScrollOffset = 0
	}
	if len(l.playlists) > 0 && l.playlistCursor < len(l.playlists) {
		l.loadPlaylistTracks()
	} else {
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
}

func (l *Library) loadPlaylistTracks() {
	if l.playlistCursor >= len(l.playlists) {
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
		return
	}
	entry := l.playlists[l.playlistCursor]
	if entry.IsSearchResults {
		l.albumTracks = append([]models.Track(nil), l.playlistSearchTracks...)
		l.trackCursor = 0
		l.trackScrollOffset = 0
		return
	}
	if entry.IsSubsonic {
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
		l.PendingFetchPlaylistID = entry.SubsonicID
		return
	}
	var tracks []models.Track
	pl, err := playlist.Load(config.GetPlaylistSavePath(entry.Name))
	if err == nil {
		for _, p := range pl.Tracks {
			if l.db != nil {
				if t, err := l.db.GetTrackByPath(p); err == nil && t != nil {
					tracks = append(tracks, *t)
					continue
				}
			}
			tracks = append(tracks, models.Track{Path: p, Title: filepath.Base(p)})
		}
	}
	l.albumTracks = tracks
	l.trackCursor = 0
	l.trackScrollOffset = 0
}

func (l *Library) SetSubsonicPlaylistTracks(tracks []models.Track) {
	l.PendingFetchPlaylistID = ""
	if l.favoritesOnly {
		return
	}
	if l.browseMode != BrowsePlaylists || l.playlistCursor >= len(l.playlists) {
		return
	}
	entry := l.playlists[l.playlistCursor]
	if !entry.IsSubsonic {
		return
	}
	l.albumTracks = tracks
	l.trackCursor = 0
	l.trackScrollOffset = 0
}

func (l *Library) SetSubsonicGenreAlbums(genreName string, albums []api.AlbumID3) {
	l.PendingFetchGenreName = ""
	if l.favoritesOnly {
		return
	}
	if l.browseMode != BrowseGenres || l.genreCursor >= len(l.genres) {
		return
	}
	entry := l.genres[l.genreCursor]
	if !entry.IsSubsonic || !strings.EqualFold(entry.Name, genreName) {
		return
	}
	l.subsonicAlbumsByGenre[genreName] = albums
	l.loadSubsonicAlbumsForGenre(genreName)
}

func (l *Library) loadSubsonicAlbumsForGenre(genreName string) {
	if albums, ok := l.subsonicAlbumsByGenre[genreName]; ok {
		entries := make([]models.AlbumEntry, len(albums))
		ids := make([]string, len(albums))
		for i, a := range albums {
			entries[i] = models.AlbumEntry{Name: a.Artist + " - " + a.Name, Year: a.Year}
			ids[i] = a.ID
		}
		sortSubsonicAlbums(entries, ids, l.albumSort)
		l.allAlbums = entries
		l.albums = entries
		l.subsonicAlbumIDs = ids
		l.filteredAlbums = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
		l.loadTracksForAlbum()
	} else {
		l.allAlbums = nil
		l.albums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.trackCursor = 0
		l.trackScrollOffset = 0
		l.PendingFetchGenreName = genreName
	}
}

func (l *Library) LoadAlbumsForArtist() {
	if l.favoritesOnly && l.browseMode == BrowseArtists {
		l.loadFavoriteAlbums()
		return
	}
	if len(l.artists) == 0 || l.artistCursor >= len(l.artists) {
		return
	}
	entry := l.artists[l.artistCursor]
	if entry.IsSubsonic {
		l.loadSubsonicAlbumsForArtist(entry.SubsonicID)
		return
	}
	if l.db == nil {
		return
	}
	sortMode := l.albumSort
	if sortMode == "" {
		sortMode = config.SortAlpha
	}
	albums, err := l.db.GetAlbumsByArtistSorted(entry.Name, sortMode)
	if err != nil || len(albums) == 0 {
		l.allAlbums = nil
		l.albums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.trackCursor = 0
		l.trackScrollOffset = 0
		return
	}
	l.allAlbums = albums
	l.albums = albums
	l.filteredAlbums = nil
	l.albumCursor = 0
	l.albumScrollOffset = 0
	l.albumTracks = nil
	l.trackCursor = 0
	l.trackScrollOffset = 0
	l.loadTracksForAlbum()
}

func (l *Library) loadTracksForAlbum() {
	if l.favoritesOnly && l.browseMode == BrowseArtists {
		l.loadFavoriteTracks()
		return
	}
	if l.browseMode == BrowseGenres {
		if l.genreCursor < len(l.genres) && l.genres[l.genreCursor].IsSubsonic {
			l.loadSubsonicTracksForAlbum()
			return
		}
		// Local genre: middle column holds "artist - album" composites.
		// In genre mode the artists pane is not meaningful, so never take
		// the artist-subsonic path here (it left stale Subsonic tracks on
		// screen when switching source with ctrl+t).
		if l.db == nil || len(l.albums) == 0 || l.albumCursor >= len(l.albums) {
			l.albumTracks = nil
			l.trackCursor = 0
			l.trackScrollOffset = 0
			return
		}
		albumEntry := l.albums[l.albumCursor]
		tracks, err := l.db.GetTracksByGenreAlbumDisplay(albumEntry.Name)
		if err == nil && len(tracks) > 0 {
			l.albumTracks = tracks
			l.trackCursor = 0
			l.trackScrollOffset = 0
		} else {
			l.albumTracks = nil
			l.trackCursor = 0
			l.trackScrollOffset = 0
		}
		return
	}
	if len(l.artists) > 0 && l.artistCursor < len(l.artists) && l.artists[l.artistCursor].IsSubsonic {
		l.loadSubsonicTracksForAlbum()
		return
	}
	if l.db == nil || len(l.albums) == 0 || l.albumCursor >= len(l.albums) {
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
		return
	}
	entry := l.artists[l.artistCursor]
	albumEntry := l.albums[l.albumCursor]
	tracks, err := l.db.GetTracksByArtistAndAlbum(entry.Name, albumEntry.Name)
	if err == nil && len(tracks) > 0 {
		l.albumTracks = tracks
		l.trackCursor = 0
		l.trackScrollOffset = 0
	} else {
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
}

type LibraryPlaylistSearchDebounceMsg struct {
	Query string
	Seq   int
}

func (l *Library) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if l.filtering {
			return l.updateFilterMode(msg)
		}
		return l.updateBrowseMode(msg)
	case tea.MouseMsg:
		return l.handleMouse(msg)
	}
	return nil
}

func (l *Library) handleMouse(msg tea.MouseMsg) tea.Cmd {
	mouse := msg.Mouse()
	pane, row, ok := l.mouseTarget(mouse.X, mouse.Y)
	if !ok {
		return nil
	}

	switch msg.(type) {
	case tea.MouseMotionMsg:
		if l.mouseFocusOnHover && l.canFocusPane(pane) {
			l.focusPane = pane
		}
	case tea.MouseWheelMsg:
		if !l.canFocusPane(pane) {
			return nil
		}
		now := time.Now()
		up := mouse.Button == tea.MouseWheelUp
		if mouse.Button != tea.MouseWheelUp && mouse.Button != tea.MouseWheelDown {
			return nil
		}
		// Direction flip: drop momentum so reversing never jumps.
		if up != l.lastWheelUp {
			l.wheelPending = 0
			l.lastWheelUp = up
		}
		const wheelWindow = 30 * time.Millisecond
		if now.Sub(l.lastWheelAt) < wheelWindow {
			l.wheelPending++
			return nil
		}
		l.lastWheelAt = now
		// Slow isolated tick: pending==0 -> 1 row. Fast flick: pending
		// events accumulated inside the window -> up to 5 rows.
		step := 1 + l.wheelPending/2
		if step > 5 {
			step = 5
		}
		l.wheelPending = 0
		l.focusPane = pane
		for i := 0; i < step; i++ {
			if up {
				l.moveUp()
			} else {
				l.moveDown()
			}
		}
	case tea.MouseClickMsg:
		if mouse.Button == tea.MouseLeft {
			return l.selectMouseRow(pane, row)
		}
	}
	return nil
}

func (l Library) canFocusPane(pane FocusPane) bool {
	switch pane {
	case FocusArtists:
		return true
	case FocusAlbums:
		return l.browseMode != BrowsePlaylists && len(l.albums) > 0
	case FocusTracks:
		return len(l.albumTracks) > 0
	default:
		return false
	}
}

func (l *Library) selectMouseRow(pane FocusPane, row int) tea.Cmd {
	if row < 0 {
		return nil
	}

	switch pane {
	case FocusArtists:
		wasActive := l.focusPane == FocusArtists
		l.focusPane = FocusArtists
		switch l.browseMode {
		case BrowseGenres:
			idx := l.genreScrollOffset + row
			if idx >= len(l.genres) {
				return nil
			}
			if l.genreCursor != idx {
				l.genreCursor = idx
				l.loadAlbumsForGenre()
				return nil
			}
			// Second click on the selected genre moves focus to albums,
			// matching Enter.
			if wasActive {
				return l.handleEnter()
			}
		case BrowsePlaylists:
			if l.favoritesPlaylistLayout() {
				idx := l.artistScrollOffset + row
				if idx >= len(l.artists) {
					return nil
				}
				if l.artistCursor != idx {
					l.artistCursor = idx
					l.loadFavoriteArtistTracks()
					return nil
				}
				if wasActive {
					return l.handleEnter()
				}
				break
			}
			idx := l.playlistScrollOffset + row
			if idx >= len(l.playlists) {
				return nil
			}
			if l.playlistCursor != idx {
				l.playlistCursor = idx
				l.loadPlaylistTracks()
				return nil
			}
			// Second click on the selected playlist plays it, like Enter.
			if wasActive {
				return l.handleEnter()
			}
		default:
			idx := l.artistScrollOffset + row
			if idx >= len(l.artists) {
				return nil
			}
			if l.artistCursor != idx {
				l.artistCursor = idx
				l.LoadAlbumsForArtist()
				return nil
			}
			// Second click on the selected artist moves focus to albums,
			// matching Enter.
			if wasActive {
				return l.handleEnter()
			}
		}
	case FocusAlbums:
		idx := l.albumScrollOffset + row
		if idx >= len(l.albums) {
			return nil
		}
		wasSelected := l.focusPane == FocusAlbums && l.albumCursor == idx
		l.focusPane = FocusAlbums
		if l.albumCursor != idx {
			l.albumCursor = idx
			l.loadTracksForAlbum()
			return nil
		}
		// Second click on the selected album (or genre "artist - album")
		// plays it, matching Enter.
		if wasSelected {
			return l.handleEnter()
		}
	case FocusTracks:
		idx := l.trackScrollOffset + row
		if idx >= len(l.albumTracks) {
			return nil
		}
		wasSelected := l.focusPane == FocusTracks && l.trackCursor == idx
		l.focusPane = FocusTracks
		l.trackCursor = idx
		if wasSelected {
			return l.handleEnter()
		}
	}
	return nil
}

func (l *Library) updateFilterMode(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		if l.filterText != "" {
			l.clearFilter()
		}
		l.filtering = false
		return nil
	case "enter":
		l.filtering = false
		return nil
	case "backspace":
		l.backspaceFilter()
		return l.playlistTrackSearchCmd()
	case "up":
		l.moveUp()
		return nil
	case "down":
		l.moveDown()
		return nil
	case "pgdown":
		l.pageDown()
		return nil
	case "pgup":
		l.pageUp()
		return nil
	case "home":
		l.jumpHome()
		return nil
	case "end":
		l.jumpEnd()
		return nil
	case "ctrl+t":
		l.cycleSource()
		return l.playlistTrackSearchCmd()
	case "ctrl+f":
		l.ToggleFavorites()
		return nil
	case "ctrl+l":
		l.SetSource(SearchLocal)
		l.clearPlaylistSearchResults()
		return nil
	case "ctrl+s":
		l.SetSource(SearchSubsonic)
		return l.playlistTrackSearchCmd()
	default:
		k := msg.Key()
		if k.Text != "" {
			l.appendToFilter(k.Text)
			return l.playlistTrackSearchCmd()
		}
	}
	return nil
}

func (l *Library) updateBrowseMode(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		if l.filterText != "" {
			l.clearFilter()
			return nil
		}
		l.enqueueNextMode = false
		return func() tea.Msg { return LibraryModalMsg{Closed: true} }
	case "q":
		if l.filterText != "" {
			l.clearFilter()
			return nil
		}
		l.enqueueNextMode = false
		return func() tea.Msg { return LibraryModalMsg{Closed: true} }
	case "/", "f":
		l.filtering = true
		if l.focusPane == FocusTracks {
			l.baseTracks = append([]models.Track(nil), l.albumTracks...)
		}
		return nil
	case "up", "k":
		l.moveUp()
	case "down", "j":
		l.moveDown()
	case "pgdown":
		l.pageDown()
	case "pgup":
		l.pageUp()
	case "home":
		l.jumpHome()
	case "end":
		l.jumpEnd()
	case "h", "left":
		l.focusLeft()
	case "l", "right":
		l.focusRight()
	case "enter":
		return l.handleEnter()
	case "e":
		return l.handleEnqueue()
	case "E":
		l.enqueueNextMode = true
		cmd := l.handleEnqueue()
		l.enqueueNextMode = false
		return cmd
	case "alt+a":
		if !l.separationActive {
			return nil
		}
		if l.favoritesOnly {
			l.exitFavorites()
		}
		l.switchContent(ContentAlbums)
		return nil
	case "alt+p":
		if !l.separationActive {
			return nil
		}
		if l.favoritesOnly {
			l.exitFavorites()
		}
		l.switchContent(ContentPlaylists)
		return nil
	case "g":
		if l.favoritesOnly {
			l.exitFavorites()
			break
		}
		l.toggleBrowseMode()
	case "F":
		if len(l.albumTracks) > 0 && l.trackCursor < len(l.albumTracks) {
			tr := l.albumTracks[l.trackCursor]
			return func() tea.Msg { return LibraryModalMsg{FavoriteToggle: &tr} }
		}
	case "ctrl+f":
		l.ToggleFavorites()
	case "ctrl+t":
		l.cycleSource()
		return l.playlistTrackSearchCmd()
	case "ctrl+l":
		l.SetSource(SearchLocal)
		l.clearPlaylistSearchResults()
	case "ctrl+s":
		l.SetSource(SearchSubsonic)
		return l.playlistTrackSearchCmd()
	default:
		return nil
	}
	return nil
}

func (l *Library) appendToFilter(ch string) {
	l.filterText += ch
	l.applyFilter()
}

func (l *Library) backspaceFilter() {
	if len(l.filterText) > 0 {
		l.filterText = l.filterText[:len(l.filterText)-1]
		l.applyFilter()
	}
}

func (l *Library) clearFilter() {
	l.filterText = ""
	l.baseTracks = nil
	l.clearPlaylistSearchResults()
	if l.favoritesPlaylistLayout() {
		l.resetFavoritesPlaylistFilter()
		return
	}
	switch l.browseMode {
	case BrowseGenres:
		l.applyGenreSourceFilter()
	case BrowsePlaylists:
		l.applyPlaylistSourceFilter()
	default:
		l.applySourceFilter()
	}
	l.albums = l.allAlbums
	l.filteredAlbums = nil
	if l.albumCursor >= len(l.albums) && len(l.albums) > 0 {
		l.albumCursor = 0
		l.albumScrollOffset = 0
	}
}

// Contextual filter (option A): only the focused pane is filtered, then the
// dependent panes are reloaded (cascaded) so they never show stale content.
func (l *Library) applyFilter() {
	if l.filterText == "" {
		l.resetFilteredLists()
		return
	}

	if l.favoritesPlaylistLayout() {
		if l.focusPane == FocusTracks {
			l.filterTrackList()
			return
		}
		l.filteredArtists = filterArtistDisplays(l.allArtists, l.filterText)
		l.artists = l.filteredArtists
		if l.artistCursor >= len(l.artists) {
			l.artistCursor = 0
			l.artistScrollOffset = 0
		}
		if len(l.artists) > 0 {
			l.loadFavoriteArtistTracks()
		} else {
			l.albumTracks = nil
			l.trackCursor = 0
			l.trackScrollOffset = 0
		}
		l.baseTracks = append([]models.Track(nil), l.albumTracks...)
		return
	}

	switch l.browseMode {
	case BrowsePlaylists:
		if l.focusPane == FocusTracks {
			l.filterTrackList()
			return
		}
		l.filteredPlaylists = filterPlaylistDisplays(l.allPlaylists, l.filterText)
		l.filteredPlaylists = l.withPlaylistSearchResults(l.filteredPlaylists)
		l.playlists = l.filteredPlaylists
		if l.playlistCursor >= len(l.playlists) {
			l.playlistCursor = 0
			l.playlistScrollOffset = 0
		}
		if len(l.playlists) > 0 && l.playlistCursor < len(l.playlists) {
			l.loadPlaylistTracks()
		} else {
			l.albumTracks = nil
			l.trackCursor = 0
			l.trackScrollOffset = 0
		}
		l.baseTracks = append([]models.Track(nil), l.albumTracks...)
		return
	case BrowseGenres:
		switch l.focusPane {
		case FocusArtists:
			l.filteredGenres = filterGenreDisplays(l.allGenres, l.filterText)
			l.genres = l.filteredGenres
			if l.genreCursor >= len(l.genres) {
				l.genreCursor = 0
				l.genreScrollOffset = 0
			}
			if len(l.genres) > 0 && l.genreCursor < len(l.genres) {
				l.loadAlbumsForGenre()
			} else {
				l.albums = nil
				l.allAlbums = nil
				l.albumTracks = nil
				l.albumCursor = 0
				l.albumScrollOffset = 0
				l.trackCursor = 0
				l.trackScrollOffset = 0
			}
			l.baseTracks = append([]models.Track(nil), l.albumTracks...)
			return
		case FocusAlbums:
			l.filterAlbumList()
			return
		default:
			l.filterTrackList()
			return
		}
	default:
		switch l.focusPane {
		case FocusArtists:
			l.filteredArtists = filterArtistDisplays(l.allArtists, l.filterText)
			l.artists = l.filteredArtists
			if l.artistCursor >= len(l.artists) {
				l.artistCursor = 0
				l.artistScrollOffset = 0
			}
			if len(l.artists) > 0 && l.artistCursor < len(l.artists) {
				l.LoadAlbumsForArtist()
			} else {
				l.albums = nil
				l.allAlbums = nil
				l.albumTracks = nil
				l.albumCursor = 0
				l.albumScrollOffset = 0
				l.trackCursor = 0
				l.trackScrollOffset = 0
			}
			l.baseTracks = append([]models.Track(nil), l.albumTracks...)
			return
		case FocusAlbums:
			l.filterAlbumList()
			return
		default:
			l.filterTrackList()
			return
		}
	}
}

func (l *Library) resetFilteredLists() {
	if l.favoritesPlaylistLayout() {
		l.resetFavoritesPlaylistFilter()
		return
	}
	switch l.browseMode {
	case BrowseGenres:
		l.applyGenreSourceFilter()
	case BrowsePlaylists:
		l.applyPlaylistSourceFilter()
	default:
		l.applySourceFilter()
	}
	l.albums = l.allAlbums
	l.filteredAlbums = nil
	l.baseTracks = append([]models.Track(nil), l.albumTracks...)
}

func (l *Library) resetFavoritesPlaylistFilter() {
	l.artists = l.allArtists
	l.filteredArtists = nil
	if l.artistCursor >= len(l.artists) {
		l.artistCursor = 0
		l.artistScrollOffset = 0
	}
	if len(l.artists) > 0 {
		l.loadFavoriteArtistTracks()
	} else {
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
	l.baseTracks = append([]models.Track(nil), l.albumTracks...)
}

func (l *Library) filterAlbumList() {
	l.filteredAlbums = filterAlbumEntries(l.allAlbums, l.filterText)
	l.albums = l.filteredAlbums
	if l.albumCursor >= len(l.albums) {
		l.albumCursor = 0
		l.albumScrollOffset = 0
	}
	if len(l.albums) > 0 && l.albumCursor < len(l.albums) {
		l.loadTracksForAlbum()
	} else {
		l.albumTracks = nil
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
	l.baseTracks = append([]models.Track(nil), l.albumTracks...)
}

func (l *Library) filterTrackList() {
	base := l.baseTracks
	if len(base) == 0 {
		base = l.albumTracks
	}
	if l.filterText == "" {
		if len(base) > 0 {
			l.albumTracks = append([]models.Track(nil), base...)
		}
		l.trackCursor = 0
		l.trackScrollOffset = 0
		return
	}
	l.albumTracks = filterTrackEntries(base, l.filterText)
	if l.trackCursor >= len(l.albumTracks) {
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
}

func filterTrackEntries(items []models.Track, query string) []models.Track {
	query = strings.ToLower(query)
	var result []models.Track
	for _, item := range items {
		hay := strings.ToLower(item.Title + " " + item.Artist + " " + item.Album)
		if strings.Contains(hay, query) {
			result = append(result, item)
		}
	}
	return result
}

func filterAlbumEntries(items []models.AlbumEntry, query string) []models.AlbumEntry {
	query = strings.ToLower(query)
	var result []models.AlbumEntry
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Name), query) {
			result = append(result, item)
		}
	}
	return result
}

func filterArtistDisplays(items []artistDisplay, query string) []artistDisplay {
	query = strings.ToLower(query)
	var result []artistDisplay
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Name), query) {
			result = append(result, item)
		}
	}
	return result
}

func filterGenreDisplays(items []genreDisplay, query string) []genreDisplay {
	query = strings.ToLower(query)
	var result []genreDisplay
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Name), query) {
			result = append(result, item)
		}
	}
	return result
}

func filterPlaylistDisplays(items []playlistDisplay, query string) []playlistDisplay {
	query = strings.ToLower(query)
	var result []playlistDisplay
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Name), query) {
			result = append(result, item)
		}
	}
	return result
}

func (l *Library) handleEnter() tea.Cmd {
	switch l.focusPane {
	case FocusArtists:
		if l.browseMode == BrowseGenres {
			if len(l.genres) > 0 && l.genreCursor < len(l.genres) && len(l.albums) > 0 {
				l.focusPane = FocusAlbums
			}
		} else if l.browseMode == BrowsePlaylists {
			if l.favoritesPlaylistLayout() {
				if len(l.artists) > 0 && l.artistCursor < len(l.artists) && len(l.albumTracks) > 0 {
					return func() tea.Msg {
						return LibraryModalMsg{
							PlayTracks: l.albumTracks,
							PlayIndex:  0,
						}
					}
				}
			} else if len(l.playlists) > 0 && l.playlistCursor < len(l.playlists) && len(l.albumTracks) > 0 {
				return func() tea.Msg {
					return LibraryModalMsg{
						PlayTracks: l.albumTracks,
						PlayIndex:  0,
					}
				}
			}
		} else {
			if len(l.artists) > 0 && l.artistCursor < len(l.artists) && len(l.albums) > 0 {
				l.focusPane = FocusAlbums
			}
		}
	case FocusAlbums:
		if len(l.albumTracks) > 0 {
			return func() tea.Msg {
				return LibraryModalMsg{
					PlayTracks: l.albumTracks,
					PlayIndex:  0,
				}
			}
		}
	case FocusTracks:
		if len(l.albumTracks) > 0 && l.trackCursor < len(l.albumTracks) {
			return func() tea.Msg {
				return LibraryModalMsg{
					PlayTracks: []models.Track{l.albumTracks[l.trackCursor]},
					PlayIndex:  0,
				}
			}
		}
	}
	return nil
}

func (l *Library) handleEnqueue() tea.Cmd {
	var tracks []models.Track

	switch l.focusPane {
	case FocusTracks:
		if len(l.albumTracks) > 0 && l.trackCursor < len(l.albumTracks) {
			tracks = []models.Track{l.albumTracks[l.trackCursor]}
		}
	case FocusAlbums:
		if len(l.albums) > 0 && l.albumCursor < len(l.albums) {
			if len(l.albumTracks) > 0 {
				tracks = l.albumTracks
			}
		}
	case FocusArtists:
		if l.browseMode == BrowseGenres {
			if len(l.genres) > 0 && l.genreCursor < len(l.genres) {
				entry := l.genres[l.genreCursor]
				if entry.IsSubsonic {
					for _, albumID := range l.subsonicAlbumIDs {
						if at, ok := l.subsonicTracksByAlbum[albumID]; ok {
							tracks = append(tracks, at...)
						}
					}
				} else if l.db != nil && len(l.albums) > 0 {
					for _, album := range l.albums {
						t, err := l.db.GetTracksByAlbum(album.Name)
						if err == nil {
							tracks = append(tracks, t...)
						}
					}
				}
			}
		} else if l.browseMode == BrowsePlaylists {
			if l.favoritesPlaylistLayout() {
				if len(l.artists) > 0 && l.artistCursor < len(l.artists) {
					tracks = l.albumTracks
				}
			} else if len(l.playlists) > 0 && l.playlistCursor < len(l.playlists) {
				tracks = l.albumTracks
			}
		} else if len(l.artists) > 0 && l.artistCursor < len(l.artists) {
			entry := l.artists[l.artistCursor]
			if entry.IsSubsonic {
				for _, albumID := range l.subsonicAlbumIDs {
					if at, ok := l.subsonicTracksByAlbum[albumID]; ok {
						tracks = append(tracks, at...)
					}
				}
			} else if l.db != nil {
				t, err := l.db.GetTracksByArtist(entry.Name)
				if err == nil && len(t) > 0 {
					tracks = t
				}
			}
		}
	}

	if len(tracks) == 0 {
		return nil
	}

	if l.enqueueNextMode {
		return func() tea.Msg { return LibraryModalMsg{EnqueueNext: tracks} }
	}
	return func() tea.Msg { return LibraryModalMsg{Enqueue: tracks} }
}

func (l *Library) moveDown() {
	switch l.focusPane {
	case FocusArtists:
		switch l.browseMode {
		case BrowseGenres:
			if len(l.genres) > 0 && l.genreCursor < len(l.genres)-1 {
				l.genreCursor++
				ensureVisible(&l.genreCursor, &l.genreScrollOffset, len(l.genres), l.paneHeight())
				l.loadAlbumsForGenre()
			}
		case BrowsePlaylists:
			if l.favoritesPlaylistLayout() {
				if len(l.artists) > 0 && l.artistCursor < len(l.artists)-1 {
					l.artistCursor++
					ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
					l.loadFavoriteArtistTracks()
				}
				break
			}
			if len(l.playlists) > 0 && l.playlistCursor < len(l.playlists)-1 {
				l.playlistCursor++
				ensureVisible(&l.playlistCursor, &l.playlistScrollOffset, len(l.playlists), l.paneHeight())
				l.loadPlaylistTracks()
			}
		default:
			if len(l.artists) > 0 && l.artistCursor < len(l.artists)-1 {
				l.artistCursor++
				ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
				l.LoadAlbumsForArtist()
			}
		}
	case FocusAlbums:
		if len(l.albums) > 0 && l.albumCursor < len(l.albums)-1 {
			l.albumCursor++
			ensureVisible(&l.albumCursor, &l.albumScrollOffset, len(l.albums), l.paneHeight())
			l.loadTracksForAlbum()
		}
	case FocusTracks:
		if len(l.albumTracks) > 0 && l.trackCursor < len(l.albumTracks)-1 {
			l.trackCursor++
			ensureVisible(&l.trackCursor, &l.trackScrollOffset, len(l.albumTracks), l.paneHeight())
		}
	}
}

func (l *Library) moveUp() {
	switch l.focusPane {
	case FocusArtists:
		switch l.browseMode {
		case BrowseGenres:
			if l.genreCursor > 0 {
				l.genreCursor--
				ensureVisible(&l.genreCursor, &l.genreScrollOffset, len(l.genres), l.paneHeight())
				l.loadAlbumsForGenre()
			}
		case BrowsePlaylists:
			if l.favoritesPlaylistLayout() {
				if l.artistCursor > 0 {
					l.artistCursor--
					ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
					l.loadFavoriteArtistTracks()
				}
				break
			}
			if l.playlistCursor > 0 {
				l.playlistCursor--
				ensureVisible(&l.playlistCursor, &l.playlistScrollOffset, len(l.playlists), l.paneHeight())
				l.loadPlaylistTracks()
			}
		default:
			if l.artistCursor > 0 {
				l.artistCursor--
				ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
				l.LoadAlbumsForArtist()
			}
		}
	case FocusAlbums:
		if l.albumCursor > 0 {
			l.albumCursor--
			ensureVisible(&l.albumCursor, &l.albumScrollOffset, len(l.albums), l.paneHeight())
			l.loadTracksForAlbum()
		}
	case FocusTracks:
		if l.trackCursor > 0 {
			l.trackCursor--
			ensureVisible(&l.trackCursor, &l.trackScrollOffset, len(l.albumTracks), l.paneHeight())
		}
	}
}

func (l *Library) pageDown() {
	ps := max(l.paneHeight()-1, 1)
	switch l.focusPane {
	case FocusArtists:
		switch l.browseMode {
		case BrowseGenres:
			if len(l.genres) > 0 {
				l.genreCursor = min(l.genreCursor+ps, len(l.genres)-1)
				ensureVisible(&l.genreCursor, &l.genreScrollOffset, len(l.genres), l.paneHeight())
				l.loadAlbumsForGenre()
			}
		case BrowsePlaylists:
			if l.favoritesPlaylistLayout() {
				if len(l.artists) > 0 {
					l.artistCursor = min(l.artistCursor+ps, len(l.artists)-1)
					ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
					l.loadFavoriteArtistTracks()
				}
				break
			}
			if len(l.playlists) > 0 {
				l.playlistCursor = min(l.playlistCursor+ps, len(l.playlists)-1)
				ensureVisible(&l.playlistCursor, &l.playlistScrollOffset, len(l.playlists), l.paneHeight())
				l.loadPlaylistTracks()
			}
		default:
			if len(l.artists) > 0 {
				l.artistCursor = min(l.artistCursor+ps, len(l.artists)-1)
				ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
				l.LoadAlbumsForArtist()
			}
		}
	case FocusAlbums:
		if len(l.albums) > 0 {
			l.albumCursor = min(l.albumCursor+ps, len(l.albums)-1)
			ensureVisible(&l.albumCursor, &l.albumScrollOffset, len(l.albums), l.paneHeight())
			l.loadTracksForAlbum()
		}
	case FocusTracks:
		if len(l.albumTracks) > 0 {
			l.trackCursor = min(l.trackCursor+ps, len(l.albumTracks)-1)
			ensureVisible(&l.trackCursor, &l.trackScrollOffset, len(l.albumTracks), l.paneHeight())
		}
	}
}

func (l *Library) pageUp() {
	ps := max(l.paneHeight()-1, 1)
	switch l.focusPane {
	case FocusArtists:
		switch l.browseMode {
		case BrowseGenres:
			l.genreCursor = max(l.genreCursor-ps, 0)
			ensureVisible(&l.genreCursor, &l.genreScrollOffset, len(l.genres), l.paneHeight())
			l.loadAlbumsForGenre()
		case BrowsePlaylists:
			if l.favoritesPlaylistLayout() {
				l.artistCursor = max(l.artistCursor-ps, 0)
				ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
				l.loadFavoriteArtistTracks()
				break
			}
			l.playlistCursor = max(l.playlistCursor-ps, 0)
			ensureVisible(&l.playlistCursor, &l.playlistScrollOffset, len(l.playlists), l.paneHeight())
			l.loadPlaylistTracks()
		default:
			l.artistCursor = max(l.artistCursor-ps, 0)
			ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
			l.LoadAlbumsForArtist()
		}
	case FocusAlbums:
		l.albumCursor = max(l.albumCursor-ps, 0)
		ensureVisible(&l.albumCursor, &l.albumScrollOffset, len(l.albums), l.paneHeight())
		l.loadTracksForAlbum()
	case FocusTracks:
		l.trackCursor = max(l.trackCursor-ps, 0)
		ensureVisible(&l.trackCursor, &l.trackScrollOffset, len(l.albumTracks), l.paneHeight())
	}
}

func (l *Library) jumpHome() {
	switch l.focusPane {
	case FocusArtists:
		switch l.browseMode {
		case BrowseGenres:
			l.genreCursor = 0
			l.genreScrollOffset = 0
			l.loadAlbumsForGenre()
		case BrowsePlaylists:
			if l.favoritesPlaylistLayout() {
				l.artistCursor = 0
				l.artistScrollOffset = 0
				l.loadFavoriteArtistTracks()
				break
			}
			l.playlistCursor = 0
			l.playlistScrollOffset = 0
			l.loadPlaylistTracks()
		default:
			l.artistCursor = 0
			l.artistScrollOffset = 0
			l.LoadAlbumsForArtist()
		}
	case FocusAlbums:
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.loadTracksForAlbum()
	case FocusTracks:
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
}

func (l *Library) jumpEnd() {
	switch l.focusPane {
	case FocusArtists:
		switch l.browseMode {
		case BrowseGenres:
			if len(l.genres) > 0 {
				l.genreCursor = len(l.genres) - 1
				ensureVisible(&l.genreCursor, &l.genreScrollOffset, len(l.genres), l.paneHeight())
				l.loadAlbumsForGenre()
			}
		case BrowsePlaylists:
			if l.favoritesPlaylistLayout() {
				if len(l.artists) > 0 {
					l.artistCursor = len(l.artists) - 1
					ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
					l.loadFavoriteArtistTracks()
				}
				break
			}
			if len(l.playlists) > 0 {
				l.playlistCursor = len(l.playlists) - 1
				ensureVisible(&l.playlistCursor, &l.playlistScrollOffset, len(l.playlists), l.paneHeight())
				l.loadPlaylistTracks()
			}
		default:
			if len(l.artists) > 0 {
				l.artistCursor = len(l.artists) - 1
				ensureVisible(&l.artistCursor, &l.artistScrollOffset, len(l.artists), l.paneHeight())
				l.LoadAlbumsForArtist()
			}
		}
	case FocusAlbums:
		if len(l.albums) > 0 {
			l.albumCursor = len(l.albums) - 1
			ensureVisible(&l.albumCursor, &l.albumScrollOffset, len(l.albums), l.paneHeight())
			l.loadTracksForAlbum()
		}
	case FocusTracks:
		if len(l.albumTracks) > 0 {
			l.trackCursor = len(l.albumTracks) - 1
			ensureVisible(&l.trackCursor, &l.trackScrollOffset, len(l.albumTracks), l.paneHeight())
		}
	}
}

func (l *Library) focusLeft() {
	if l.focusPane > FocusArtists {
		if l.browseMode == BrowsePlaylists && l.focusPane == FocusTracks {
			l.focusPane = FocusArtists
			return
		}
		l.focusPane--
	}
}

func (l *Library) focusRight() {
	if l.focusPane < FocusTracks {
		switch l.focusPane {
		case FocusArtists:
			if l.browseMode == BrowsePlaylists {
				if len(l.albumTracks) > 0 {
					l.focusPane = FocusTracks
				}
			} else if len(l.albums) > 0 {
				l.focusPane = FocusAlbums
			}
		case FocusAlbums:
			if len(l.albumTracks) > 0 {
				l.focusPane = FocusTracks
			}
		}
	}
}

func (l *Library) toggleBrowseMode() {
	if l.separationActive {
		if l.Content() == ContentPlaylists {
			return
		}
		l.filterText = ""
		l.filtering = false
		l.baseTracks = nil
		l.focusPane = FocusArtists
		l.albums = nil
		l.allAlbums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.trackCursor = 0
		l.trackScrollOffset = 0
		if l.browseMode == BrowseGenres {
			l.browseMode = BrowseArtists
			l.filteredArtists = nil
			l.applySourceFilter()
		} else {
			l.browseMode = BrowseGenres
			l.loadGenres()
		}
		return
	}

	l.filterText = ""
	l.filtering = false
	l.baseTracks = nil
	l.focusPane = FocusArtists
	l.albums = nil
	l.allAlbums = nil
	l.albumTracks = nil
	l.albumCursor = 0
	l.albumScrollOffset = 0
	l.trackCursor = 0
	l.trackScrollOffset = 0

	switch l.browseMode {
	case BrowseArtists:
		l.browseMode = BrowseGenres
		l.loadGenres()
	case BrowseGenres:
		l.browseMode = BrowsePlaylists
		l.filteredArtists = nil
		l.loadPlaylists()
	default:
		l.browseMode = BrowseArtists
		l.filteredArtists = nil
		l.applySourceFilter()
	}
}

func (l *Library) loadGenres() {
	if l.db == nil {
		return
	}
	names, err := l.db.GetGenres()
	if err != nil {
		l.localGenreNames = nil
	} else {
		l.localGenreNames = names
	}
	l.rebuildGenreDisplay()
	if len(l.genres) > 0 {
		l.loadAlbumsForGenre()
	} else {
		l.albums = nil
		l.allAlbums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.trackCursor = 0
		l.trackScrollOffset = 0
	}
}

func (l *Library) loadAlbumsForGenre() {
	if l.genreCursor >= len(l.genres) {
		return
	}
	entry := l.genres[l.genreCursor]
	if entry.IsSubsonic {
		l.loadSubsonicAlbumsForGenre(entry.Name)
		return
	}
	if l.db == nil {
		return
	}
	sortMode := l.albumSort
	if sortMode == "" {
		sortMode = config.SortAlpha
	}
	albums, err := l.db.GetAlbumsByGenreSorted(entry.Name, sortMode)
	if err != nil || len(albums) == 0 {
		l.albums = nil
		l.allAlbums = nil
		l.albumTracks = nil
		l.albumCursor = 0
		l.albumScrollOffset = 0
		l.trackCursor = 0
		l.trackScrollOffset = 0
		return
	}
	l.allAlbums = albums
	l.albums = albums
	l.filteredAlbums = nil
	l.albumCursor = 0
	l.albumScrollOffset = 0
	l.albumTracks = nil
	l.trackCursor = 0
	l.trackScrollOffset = 0
	l.loadTracksForAlbum()
}

func (l *Library) paneHeight() int {
	return l.height - 4
}

func (l Library) columnWidths() (int, int, int) {
	available := l.width - 4
	var first, second, third int
	switch l.browseMode {
	case BrowseGenres:
		first = available * 25 / 100
		second = available * 45 / 100
		third = available - first - second
	case BrowsePlaylists:
		// Playlist view uses two columns. Split them roughly 50/50 so
		// Artist - Title rows have room in the track column.
		first = available * 25 / 100
		second = available * 25 / 100
		third = available - first - second
	default:
		first = available / 3
		second = available / 3
		third = available / 3
	}
	return max(first, 10), max(second, 10), max(third, 10)
}

func (l Library) paneBounds() []libraryPaneBounds {
	first, second, third := l.columnWidths()
	if l.browseMode == BrowsePlaylists {
		playlistWidth := first + second
		return []libraryPaneBounds{
			{pane: FocusArtists, x: 0, width: playlistWidth},
			{pane: FocusTracks, x: playlistWidth + 3, width: third},
		}
	}
	return []libraryPaneBounds{
		{pane: FocusArtists, x: 0, width: first},
		{pane: FocusAlbums, x: first + 3, width: second},
		{pane: FocusTracks, x: first + second + 6, width: third},
	}
}

func (l Library) mouseTarget(x, y int) (FocusPane, int, bool) {
	height := max(l.paneHeight(), 3)
	if y < libraryContentStartRow || y >= libraryContentStartRow+height {
		return FocusArtists, 0, false
	}
	for _, bounds := range l.paneBounds() {
		if x >= bounds.x && x < bounds.x+bounds.width {
			return bounds.pane, y - libraryContentStartRow, true
		}
	}
	return FocusArtists, 0, false
}

func (l Library) View() string {
	if l.favoritesOnly && len(l.allArtists) == 0 {
		if l.favNotice != "" {
			return l.styles.MutedStyle.Render(l.favNotice)
		}
		return l.styles.MutedStyle.Render("No favorites yet — highlight a track and press F to star it")
	}
	if l.browseMode == BrowseArtists && len(l.allArtists) == 0 {
		return l.styles.MutedStyle.Render("Library empty - press R to rescan")
	}
	if l.browseMode == BrowseGenres && len(l.allGenres) == 0 {
		return l.styles.MutedStyle.Render("Library empty - press R to rescan")
	}

	col1Width, col2Width, col3Width := l.columnWidths()
	height := l.paneHeight()
	if height < 3 {
		height = 3
	}

	if l.favoritesPlaylistLayout() {
		return l.renderFavoritesPlaylistView(col1Width+col2Width, col3Width, height)
	}
	if l.browseMode == BrowsePlaylists {
		return l.renderPlaylistView(col1Width+col2Width, col3Width, height)
	}

	var col1, col2, col3 string
	if l.browseMode == BrowseGenres {
		col1 = l.renderGenreList(col1Width, height)
	} else {
		col1 = l.renderArtistList(col1Width, height)
	}
	col2 = l.renderAlbumColumn(col2Width, height)
	col3 = l.renderTrackColumn(col3Width, height)

	sep1 := l.styles.MutedStyle.Render("│")
	if l.focusPane == FocusArtists {
		sep1 = l.styles.AccentStyle.Render("│")
	}
	sep2 := l.styles.MutedStyle.Render("│")
	if l.focusPane == FocusAlbums || l.focusPane == FocusTracks {
		sep2 = l.styles.AccentStyle.Render("│")
	}

	col1Lines := strings.Split(col1, "\n")
	col2Lines := strings.Split(col2, "\n")
	col3Lines := strings.Split(col3, "\n")
	maxLines := max(len(col1Lines), len(col2Lines), len(col3Lines), height)

	var b strings.Builder
	for i := 0; i < maxLines; i++ {
		var c1, c2, c3 string
		if i < len(col1Lines) {
			c1 = col1Lines[i]
		}
		if i < len(col2Lines) {
			c2 = col2Lines[i]
		}
		if i < len(col3Lines) {
			c3 = col3Lines[i]
		}
		c1 = l.padOrTruncateLine(c1, col1Width)
		c2 = l.padOrTruncateLine(c2, col2Width)
		c3 = l.padOrTruncateLine(c3, col3Width)
		b.WriteString(c1)
		b.WriteString(" ")
		b.WriteString(sep1)
		b.WriteString(" ")
		b.WriteString(c2)
		b.WriteString(" ")
		b.WriteString(sep2)
		b.WriteString(" ")
		b.WriteString(c3)
		if i < maxLines-1 {
			b.WriteString("\n")
		}
	}

	topBar := l.renderTopBar()
	sourceBar := l.renderSourceBar()
	helpLine := l.renderHelpLine()
	inner := topBar + sourceBar + b.String() + "\n" + helpLine
	return lipgloss.NewStyle().Width(l.width).Render(inner)
}

func (l Library) padOrTruncateLine(line string, width int) string {
	visualWidth := lipgloss.Width(line)
	if visualWidth > width {
		return ansi.Truncate(line, width, "")
	}
	if visualWidth < width {
		return line + strings.Repeat(" ", width-visualWidth)
	}
	return line
}

func (l Library) renderTopBar() string {
	modeLabel := "artists"
	if l.browseMode == BrowseGenres {
		modeLabel = "genres"
	} else if l.browseMode == BrowsePlaylists {
		modeLabel = "playlists"
	}

	prefix := ""
	if l.separationActive {
		prefix = renderContentTabs(l.styles, l.Content(), l.width)
	}
	suffix := ""
	if !l.separationActive || l.Content() != ContentPlaylists {
		suffix = fmt.Sprintf("   [%s]", modeLabel)
	}

	if l.favoritesOnly {
		return prefix + l.styles.AccentStyle.Render("[\u2b50 favorites]") +
			l.styles.MutedStyle.Render(suffix+" (ctrl+f to leave)") + "\n"
	}
	if l.filtering {
		filterDisplay := l.filterText
		if len(filterDisplay) > 30 {
			filterDisplay = filterDisplay[:30] + "…"
		}
		return prefix + l.styles.AccentStyle.Render(fmt.Sprintf("filter: %s▏", filterDisplay)) +
			l.styles.MutedStyle.Render(suffix) + "\n"
	}
	if l.filterText != "" {
		filterDisplay := l.filterText
		if len(filterDisplay) > 30 {
			filterDisplay = filterDisplay[:30] + "…"
		}
		return prefix + l.styles.AccentStyle.Render(fmt.Sprintf("filter: %s", filterDisplay)) +
			l.styles.MutedStyle.Render(suffix) + "\n"
	}
	modePart := strings.TrimPrefix(suffix, "   ")
	if modePart != "" {
		modePart += " "
	}
	return prefix + l.styles.MutedStyle.Render(modePart+"(/-f filter)") + "\n"
}

func (l Library) renderSourceBar() string {
	labels := []string{"Local", "Both", "Subsonic"}
	var parts []string
	for i, label := range labels {
		if SearchSource(i) == l.source {
			parts = append(parts, l.styles.AccentStyle.Render("["+label+"]"))
		} else {
			parts = append(parts, l.styles.MutedStyle.Render(label))
		}
	}
	return strings.Join(parts, "  ") + "\n"
}

func (l Library) renderHelpLine() string {
	type helpItem struct{ key, desc string }
	helpPairs := []helpItem{
		{"↑/↓", "nav"},
		{"←/→", "focus"},
		{"enter", "play"},
		{"e", "enqueue"},
		{"^t", "source"},
		{"^f", "favs"},
		{"F", "star"},
	}
	if l.separationActive {
		helpPairs = append(helpPairs, helpItem{"alt+a/p", "content"})
		if l.Content() == ContentAlbums {
			helpPairs = append(helpPairs, helpItem{"g", "genre"})
		}
	} else {
		helpPairs = append(helpPairs, helpItem{"g", "genre/playlists"})
	}
	helpPairs = append(helpPairs,
		helpItem{"/", "filter"},
		helpItem{"esc", "close"},
	)

	if l.filtering {
		helpPairs = []helpItem{
			{"type", "filter"},
			{"bksp", "del"},
			{"enter", "done"},
			{"esc", "clear"},
		}
	} else if l.filterText != "" {
		helpPairs = []helpItem{
			{"esc", "clear filter"},
			{"enter", "play"},
			{"/", "refilter"},
		}
	}
	focusName := "artists"
	if l.favoritesPlaylistLayout() {
		focusName = "artists"
	} else if l.browseMode == BrowseGenres {
		focusName = "genres"
	} else if l.browseMode == BrowsePlaylists {
		focusName = "playlists"
	}
	switch l.focusPane {
	case FocusAlbums:
		focusName = "albums"
	case FocusTracks:
		focusName = "tracks"
	}

	var b strings.Builder
	for i, p := range helpPairs {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(l.styles.AccentStyle.Render(p.key))
		b.WriteString(" ")
		b.WriteString(l.styles.MutedStyle.Render(p.desc))
	}
	b.WriteString(" ")
	b.WriteString(l.styles.MutedStyle.Render(fmt.Sprintf("[%s]", focusName)))
	return b.String()
}

func (l Library) renderPlaylistView(playlistWidth, trackWidth, height int) string {
	return l.renderTwoPaneView(
		l.renderPlaylistColumn(playlistWidth, height),
		l.renderTrackColumn(trackWidth, height),
		playlistWidth, trackWidth, height,
	)
}

func (l Library) renderFavoritesPlaylistView(leftWidth, trackWidth, height int) string {
	return l.renderTwoPaneView(
		l.renderArtistList(leftWidth, height),
		l.renderTrackColumn(trackWidth, height),
		leftWidth, trackWidth, height,
	)
}

func (l Library) renderTwoPaneView(col1, col2 string, leftWidth, trackWidth, height int) string {
	sep1 := l.styles.MutedStyle.Render("│")
	if l.focusPane == FocusArtists || l.focusPane == FocusTracks {
		sep1 = l.styles.AccentStyle.Render("│")
	}

	col1Lines := strings.Split(col1, "\n")
	col2Lines := strings.Split(col2, "\n")
	maxLines := max(len(col1Lines), len(col2Lines), height)

	var b strings.Builder
	for i := 0; i < maxLines; i++ {
		var c1, c2 string
		if i < len(col1Lines) {
			c1 = col1Lines[i]
		}
		if i < len(col2Lines) {
			c2 = col2Lines[i]
		}
		c1 = l.padOrTruncateLine(c1, leftWidth)
		c2 = l.padOrTruncateLine(c2, trackWidth)
		b.WriteString(c1)
		b.WriteString(" ")
		b.WriteString(sep1)
		b.WriteString(" ")
		b.WriteString(c2)
		if i < maxLines-1 {
			b.WriteString("\n")
		}
	}

	topBar := l.renderTopBar()
	sourceBar := l.renderSourceBar()
	helpLine := l.renderHelpLine()
	inner := topBar + sourceBar + b.String() + "\n" + helpLine
	return lipgloss.NewStyle().Width(l.width).Render(inner)
}

func (l Library) renderPlaylistColumn(width, height int) string {
	var b strings.Builder
	items := l.playlists
	if len(items) == 0 {
		return l.styles.MutedStyle.Render("  No playlists")
	}
	maxRows := min(height, len(items)-l.playlistScrollOffset)
	if maxRows < 1 {
		maxRows = 1
	}
	focused := l.focusPane == FocusArtists
	for i := 0; i < maxRows; i++ {
		idx := l.playlistScrollOffset + i
		if idx >= len(items) {
			break
		}
		entry := items[idx]
		display := entry.Name
		if entry.IsSearchResults {
			display = entry.Name
		} else if entry.IsSubsonic {
			badge := l.subsonicBadge
			if badge == "" {
				badge = "S"
			}
			display = "[" + badge + "] " + display
		}
		if entry.TrackCount > 0 {
			display = fmt.Sprintf("%s (%d)", display, entry.TrackCount)
		}
		display = ansi.Truncate(display, width-2, "…")
		if idx == l.playlistCursor && focused {
			display = l.styles.CursorStyle.Render("> " + display)
		} else if idx == l.playlistCursor {
			display = l.styles.AccentStyle.Render(" " + display)
		} else {
			display = l.styles.MutedStyle.Render(" " + display)
		}
		b.WriteString(display)
		if i < maxRows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (l Library) renderArtistList(width, height int) string {
	var b strings.Builder
	items := l.artists
	maxRows := min(height, len(items)-l.artistScrollOffset)
	if maxRows < 1 {
		if len(items) == 0 {
			return l.styles.MutedStyle.Render("  No artists")
		}
		maxRows = 1
	}
	focused := l.focusPane == FocusArtists
	for i := 0; i < maxRows; i++ {
		idx := l.artistScrollOffset + i
		if idx >= len(items) {
			break
		}
		entry := items[idx]
		display := entry.Name
		if entry.IsSubsonic {
			badge := l.subsonicBadge
			if badge == "" {
				badge = "S"
			}
			display = "[" + badge + "] " + display
		}
		display = ansi.Truncate(display, width-2, "…")
		if idx == l.artistCursor && focused {
			display = l.styles.CursorStyle.Render("> " + display)
		} else if idx == l.artistCursor {
			display = l.styles.AccentStyle.Render(" " + display)
		} else {
			display = l.styles.MutedStyle.Render(" " + display)
		}
		b.WriteString(display)
		if i < maxRows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (l Library) renderGenreList(width, height int) string {
	var b strings.Builder
	items := l.genres
	maxRows := min(height, len(items)-l.genreScrollOffset)
	if maxRows < 1 {
		if len(items) == 0 {
			return l.styles.MutedStyle.Render("  No genres")
		}
		maxRows = 1
	}
	focused := l.focusPane == FocusArtists
	for i := 0; i < maxRows; i++ {
		idx := l.genreScrollOffset + i
		if idx >= len(items) {
			break
		}
		entry := items[idx]
		display := entry.Name
		if entry.IsSubsonic {
			badge := l.subsonicBadge
			if badge == "" {
				badge = "S"
			}
			display = "[" + badge + "] " + display
		}
		display = ansi.Truncate(display, width-2, "…")
		if idx == l.genreCursor && focused {
			display = l.styles.CursorStyle.Render("> " + display)
		} else if idx == l.genreCursor {
			display = l.styles.AccentStyle.Render(" " + display)
		} else {
			display = l.styles.MutedStyle.Render(" " + display)
		}
		b.WriteString(display)
		if i < maxRows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (l Library) renderAlbumColumn(width, height int) string {
	if len(l.albums) == 0 {
		if l.browseMode == BrowseGenres {
			return l.styles.MutedStyle.Render("  Select a genre")
		}
		return l.styles.MutedStyle.Render("  Select an artist")
	}

	var b strings.Builder
	items := l.albums
	maxRows := min(height, len(items)-l.albumScrollOffset)
	if maxRows < 1 {
		maxRows = 1
	}
	focused := l.focusPane == FocusAlbums
	for i := 0; i < maxRows; i++ {
		idx := l.albumScrollOffset + i
		if idx >= len(items) {
			break
		}
		entry := items[idx]
		displayName := entry.Name
		if l.browseMode == BrowseGenres {
			if parts := strings.SplitN(displayName, " - ", 2); len(parts) == 2 {
				artistMax := width/2 - 3
				if artistMax < 5 {
					artistMax = 5
				}
				artist := ansi.Truncate(parts[0], artistMax, "…")
				displayName = artist + " - " + parts[1]
			}
		}
		year := ""
		if entry.Year > 0 {
			year = fmt.Sprintf(" (%d)", entry.Year)
		}
		contentWidth := max(width-2, 0)
		if ansi.StringWidth(year) > contentWidth {
			year = ansi.Truncate(year, contentWidth, "")
		}
		displayName = ansi.Truncate(displayName, max(contentWidth-ansi.StringWidth(year), 0), "…")
		year = l.styles.MutedStyle.Render(year)
		if idx == l.albumCursor && focused {
			displayName = l.styles.CursorStyle.Render("> "+displayName) + year
		} else if idx == l.albumCursor {
			displayName = l.styles.AccentStyle.Render(" "+displayName) + year
		} else {
			displayName = l.styles.ForegroundStyle.Render(" "+displayName) + year
		}
		b.WriteString(displayName)
		if i < maxRows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (l Library) renderTrackColumn(width, height int) string {
	if len(l.albumTracks) == 0 {
		if l.favoritesPlaylistLayout() {
			return l.styles.MutedStyle.Render("  Select an artist")
		}
		if l.browseMode == BrowsePlaylists {
			return l.styles.MutedStyle.Render("  Select a playlist")
		}
		if len(l.albums) > 0 {
			return l.styles.MutedStyle.Render("  Select an album")
		}
		return ""
	}

	focused := l.focusPane == FocusTracks
	tracks := l.albumTracks
	start := l.trackScrollOffset
	maxRows := min(height, len(tracks)-start)
	if maxRows < 1 {
		maxRows = 1
	}
	var b strings.Builder
	for i := 0; i < maxRows; i++ {
		idx := start + i
		if idx >= len(tracks) {
			break
		}
		t := tracks[idx]
		dur := t.GetDurationFormatted()
		title := t.Title
		label := ""
		if l.favoritesPlaylistLayout() {
			if t.Starred {
				title = "\u2b50 " + title
			}
			label = fmt.Sprintf("%2d. %s", idx+1, title)
		} else if l.browseMode == BrowsePlaylists {
			artist := t.Artist
			if artist == "" {
				artist = t.AlbumArtist
			}
			if artist != "" {
				title = artist + " - " + title
			}
			if t.Starred {
				title = "\u2b50 " + title
			}
			label = fmt.Sprintf("%2d. %s", idx+1, title)
		} else {
			if t.Starred {
				title = "\u2b50 " + title
			}
			label = fmt.Sprintf("%2d. %s", t.TrackNum, title)
		}
		avail := width - len(dur) - 5
		if avail < 10 {
			avail = 10
		}
		label = ansi.Truncate(label, avail, "…")
		var prefix string
		if idx == l.trackCursor && focused {
			prefix = l.styles.CursorStyle.Render("> ")
		} else if idx == l.trackCursor {
			prefix = l.styles.AccentStyle.Render(" ")
		} else {
			prefix = " "
		}
		line := fmt.Sprintf("%s%s %s", prefix, label, l.styles.MutedStyle.Render(dur))
		if idx == l.trackCursor && focused {
			b.WriteString(line)
		} else {
			b.WriteString(l.styles.ForegroundStyle.Render(line))
		}
		if i < maxRows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func sortSubsonicAlbums(entries []models.AlbumEntry, ids []string, sortMode string) {
	if len(entries) == 0 {
		return
	}
	perm := make([]int, len(entries))
	for i := range perm {
		perm[i] = i
	}
	sort.SliceStable(perm, func(i, j int) bool {
		a, b := entries[perm[i]], entries[perm[j]]
		switch sortMode {
		case config.SortYearDesc:
			if a.Year != b.Year {
				if a.Year == 0 {
					return false
				}
				if b.Year == 0 {
					return true
				}
				return a.Year > b.Year
			}
		case config.SortYearAsc:
			if a.Year != b.Year {
				if a.Year == 0 {
					return false
				}
				if b.Year == 0 {
					return true
				}
				return a.Year < b.Year
			}
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	newEntries := make([]models.AlbumEntry, len(entries))
	newIDs := make([]string, len(ids))
	for i, p := range perm {
		newEntries[i] = entries[p]
		newIDs[i] = ids[p]
	}
	copy(entries, newEntries)
	copy(ids, newIDs)
}

func ensureVisible(cursor, offset *int, total, visibleHeight int) {
	if visibleHeight < 1 {
		visibleHeight = 1
	}
	if *cursor < *offset {
		*offset = *cursor
	}
	if *cursor >= *offset+visibleHeight {
		*offset = *cursor - visibleHeight + 1
	}
	if *offset < 0 {
		*offset = 0
	}
}
