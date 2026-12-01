package tui

import (
	"testing"
	"time"

	"github.com/pdfrg/must/internal/api"
	"github.com/pdfrg/must/internal/config"
	"github.com/pdfrg/must/internal/tui/modals"
)

func testMultiLibraryModel(mode string, albumIDs, singlesIDs []int, folders []api.MusicFolder) Model {
	return testMultiLibraryModelWithSingle(mode, albumIDs, singlesIDs, nil, folders)
}

func testMultiLibraryModelWithSingle(mode string, albumIDs, singlesIDs, singleIDs []int, folders []api.MusicFolder) Model {
	cfg := config.DefaultConfig()
	cfg.Subsonic.MultiLibrary = mode
	cfg.Subsonic.AlbumLibraryIDs = albumIDs
	cfg.Subsonic.SinglesLibraryIDs = singlesIDs
	cfg.Subsonic.SingleLibraryIDs = singleIDs
	client, _ := api.NewSubsonicClient("http://localhost:4533", "u", "p", "Navidrome", "ND")
	return Model{
		cfg:                cfg,
		subsonicClient:     client,
		musicFolders:       folders,
		musicFoldersLoaded: true,
	}
}

func TestComputeSeparationActive(t *testing.T) {
	both := []api.MusicFolder{{ID: 1, Name: "Music"}, {ID: 2, Name: "Playlists"}}
	one := []api.MusicFolder{{ID: 1, Name: "Music"}}

	tests := []struct {
		name    string
		mode    string
		albums  []int
		singles []int
		folders []api.MusicFolder
		want    bool
	}{
		{"auto no IDs", "auto", nil, nil, both, false},
		{"auto one library", "auto", []int{1}, []int{2}, one, false},
		{"auto valid", "auto", []int{1}, []int{2}, both, true},
		{"auto invalid ID", "auto", []int{1}, []int{9}, both, false},
		{"on invalid ID", "on", []int{1}, []int{9}, both, true},
		{"off", "off", []int{1}, []int{2}, both, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testMultiLibraryModel(tt.mode, tt.albums, tt.singles, tt.folders)
			if got := m.computeSeparationActive(); got != tt.want {
				t.Fatalf("computeSeparationActive() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLibraryIDsForContent(t *testing.T) {
	m := testMultiLibraryModel("auto", []int{1}, []int{2}, []api.MusicFolder{{ID: 1}, {ID: 2}})
	m.separationActive = true

	if got, want := m.libraryIDsForContent(modals.ContentAlbums), []int{1}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("albums IDs = %v, want %v", got, want)
	}
	if got, want := m.libraryIDsForContent(modals.ContentPlaylists), []int{2}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("singles IDs = %v, want %v", got, want)
	}

	m.separationActive = false
	if got := m.libraryIDsForContent(modals.ContentAlbums); got != nil {
		t.Fatalf("inactive albums IDs = %v, want nil", got)
	}
}

func TestMusicFoldersPromptOpensSetupWhenUnconfigured(t *testing.T) {
	m := testMultiLibraryModel("auto", nil, nil, nil)
	m.styles = &config.ThemeStyles{}
	got, _ := m.handleMusicFoldersMsg(subsonicMusicFoldersMsg{
		folders: []api.MusicFolder{{ID: 1, Name: "Music Library"}, {ID: 2, Name: "Singles and Playlists"}},
	})
	updated := got.(Model)
	if updated.activeModal != ModalMultiLibrary || updated.multiLibraryModal == nil {
		t.Fatalf("setup modal not opened: activeModal=%v modal=%v", updated.activeModal, updated.multiLibraryModal)
	}
}

func TestSingleLibraryMode(t *testing.T) {
	folders := []api.MusicFolder{{ID: 1, Name: "Music"}, {ID: 2, Name: "Playlists"}}
	m := testMultiLibraryModelWithSingle("single", nil, nil, []int{1}, folders)

	if m.computeSeparationActive() {
		t.Fatal("single mode should not activate split content tabs")
	}
	if !m.singleLibraryActive() {
		t.Fatal("single mode should be active with a valid library ID")
	}
	if !m.albumContentFiltered() {
		t.Fatal("single mode should still filter album/artist results")
	}
	if got := m.libraryIDsForContent(modals.ContentAlbums); len(got) != 1 || got[0] != 1 {
		t.Fatalf("albums IDs = %v, want [1]", got)
	}
	if got := m.libraryIDsForContent(modals.ContentPlaylists); len(got) != 1 || got[0] != 1 {
		t.Fatalf("playlists IDs = %v, want [1]", got)
	}
	if got := m.albumIndexLibraryIDs(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("album index IDs = %v, want [1]", got)
	}
}

func TestInvalidateAlbumIndexClearsCachedState(t *testing.T) {
	m := testMultiLibraryModel("auto", []int{1}, []int{2}, []api.MusicFolder{{ID: 1}, {ID: 2}})
	m.separationActive = true
	m.albumIndex = map[string]struct{}{"a": {}}
	m.albumIndexLoaded = true
	m.albumIndexAt = time.Now()
	m.albumIndexScan = "old-scan"
	m.deferredArtistID = "artist"

	m.invalidateAlbumIndex()

	if m.albumIndexLoaded || m.albumIndex != nil || !m.albumIndexAt.IsZero() || m.albumIndexScan != "" {
		t.Fatalf("album index state not cleared: %+v", m)
	}
	if m.albumIndexFresh() {
		t.Fatal("empty album index reported fresh")
	}
	if m.deferredArtistID != "" {
		t.Fatalf("deferred artist not cleared: %q", m.deferredArtistID)
	}
}

func TestScanStatusMsgInvalidatesIndexAfterScan(t *testing.T) {
	folders := []api.MusicFolder{{ID: 1, Name: "Music"}, {ID: 2, Name: "Playlists"}}
	m := testMultiLibraryModel("auto", []int{1}, []int{2}, folders)
	m.separationActive = true
	m.activeModal = ModalLibrary
	m.scanPolling = true
	m.navidromeScanning = true
	m.albumIndex = map[string]struct{}{"a": {}}
	m.albumIndexLoaded = true
	m.albumIndexAt = time.Now()
	m.albumIndexScan = "old-scan"

	got, cmd := m.handleScanStatusMsg(subsonicScanStatusMsg{
		status: &api.ScanStatus{Scanning: false, LastScan: "new-scan"},
	})
	updated := got.(Model)
	if cmd == nil {
		t.Fatal("expected follow-up index/poll commands")
	}
	if updated.albumIndexLoaded || updated.albumIndex != nil {
		t.Fatalf("stale album index survived scan completion: %+v", updated.albumIndex)
	}
	if updated.albumIndexScan != "" {
		t.Fatalf("albumIndexScan = %q, want cleared", updated.albumIndexScan)
	}
}

func TestScanStatusMsgKeepsIndexWhenScanUnchanged(t *testing.T) {
	folders := []api.MusicFolder{{ID: 1, Name: "Music"}, {ID: 2, Name: "Playlists"}}
	m := testMultiLibraryModel("auto", []int{1}, []int{2}, folders)
	m.separationActive = true
	m.activeModal = ModalLibrary
	m.scanPolling = true
	m.albumIndex = map[string]struct{}{"a": {}}
	m.albumIndexLoaded = true
	m.albumIndexAt = time.Now()
	m.albumIndexScan = "same-scan"

	got, _ := m.handleScanStatusMsg(subsonicScanStatusMsg{
		status: &api.ScanStatus{Scanning: false, LastScan: "same-scan"},
	})
	updated := got.(Model)
	if !updated.albumIndexLoaded {
		t.Fatal("album index invalidated without a scan change")
	}
}

func TestRescanClearsAlbumIndex(t *testing.T) {
	m := testMultiLibraryModel("auto", []int{1}, []int{2}, []api.MusicFolder{{ID: 1}, {ID: 2}})
	m.separationActive = true
	m.albumIndex = map[string]struct{}{"a": {}}
	m.albumIndexLoaded = true
	m.albumIndexAt = time.Now()

	got, _ := m.rescanLibrary()
	updated := got.(Model)
	if updated.albumIndexLoaded || updated.albumIndex != nil {
		t.Fatal("explicit rescan did not invalidate the album index")
	}
}
