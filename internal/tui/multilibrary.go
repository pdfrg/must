package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/pdfrg/must/internal/tui/modals"
)

const (
	albumLibraryIndexTTL            = 10 * time.Minute
	navidromeScanPollInterval       = 60 * time.Second
	navidromeScanActivePollInterval = 5 * time.Second
)

func (m *Model) invalidateAlbumIndex() {
	m.albumIndexSeq++
	m.albumIndex = nil
	m.albumIndexLoaded = false
	m.albumIndexLoading = false
	m.albumIndexErr = nil
	m.albumIndexAt = time.Time{}
	m.albumIndexScan = ""
	m.deferredArtistID = ""
	if m.libraryModal != nil {
		m.libraryModal.InvalidateSubsonicAlbumCache()
	}
}

func (m Model) multiLibraryMode() string {
	mode := strings.ToLower(strings.TrimSpace(m.cfg.Subsonic.MultiLibrary))
	switch mode {
	case "single", "on", "off":
		return mode
	default:
		return "auto"
	}
}

func (m Model) albumLibraryIDs() []int {
	return m.cfg.Subsonic.AlbumLibraryIDs
}

func (m Model) singlesLibraryIDs() []int {
	return m.cfg.Subsonic.SinglesLibraryIDs
}

func (m Model) singleLibraryIDs() []int {
	return m.cfg.Subsonic.SingleLibraryIDs
}

func (m Model) idsValid(ids []int) bool {
	if len(ids) == 0 || !m.musicFoldersLoaded || m.musicFoldersErr != nil {
		return false
	}
	known := make(map[int]bool, len(m.musicFolders))
	for _, f := range m.musicFolders {
		known[f.ID] = true
	}
	for _, id := range ids {
		if !known[id] {
			return false
		}
	}
	return true
}

func (m Model) libraryIDsValid() bool {
	return m.idsValid(m.albumLibraryIDs()) && m.idsValid(m.singlesLibraryIDs())
}

func (m Model) singleLibraryActive() bool {
	return m.subsonicClient != nil && m.multiLibraryMode() == "single" && m.idsValid(m.singleLibraryIDs())
}

func (m Model) contentLibraryUsable(content modals.ContentKind) bool {
	if m.multiLibraryMode() == "single" {
		return m.singleLibraryActive()
	}
	if !m.separationActive {
		return true
	}
	ids := m.albumLibraryIDs()
	if content == modals.ContentPlaylists {
		ids = m.singlesLibraryIDs()
	}
	return m.idsValid(ids)
}

func (m Model) libraryIDsForContent(content modals.ContentKind) []int {
	if m.multiLibraryMode() == "single" {
		if m.singleLibraryActive() {
			return m.singleLibraryIDs()
		}
		return nil
	}
	if !m.separationActive || !m.contentLibraryUsable(content) {
		return nil
	}
	if content == modals.ContentPlaylists {
		return m.singlesLibraryIDs()
	}
	return m.albumLibraryIDs()
}

func (m Model) albumContentFiltered() bool {
	return m.separationActive || m.singleLibraryActive()
}

func (m Model) albumIndexLibraryIDs() []int {
	if m.multiLibraryMode() == "single" {
		return m.singleLibraryIDs()
	}
	return m.albumLibraryIDs()
}

func (m Model) computeSeparationActive() bool {
	if m.subsonicClient == nil {
		return false
	}
	mode := m.multiLibraryMode()
	if mode == "off" || mode == "single" {
		return false
	}
	if len(m.albumLibraryIDs()) == 0 || len(m.singlesLibraryIDs()) == 0 {
		return false
	}
	if !m.musicFoldersLoaded {
		return false
	}
	if mode == "on" {
		return true
	}
	if m.musicFoldersErr != nil || len(m.musicFolders) < 2 {
		return false
	}
	return m.libraryIDsValid()
}

func (m *Model) refreshSeparation() bool {
	old := m.separationActive
	m.separationActive = m.computeSeparationActive()
	if m.searchModal != nil {
		m.searchModal.SetSeparation(m.separationActive)
	}
	if m.libraryModal != nil {
		m.libraryModal.SetSeparation(m.separationActive)
	}
	if old != m.separationActive && !m.separationActive {
		m.deferredArtistID = ""
	}
	return old != m.separationActive
}

func (m Model) albumIndexFresh() bool {
	return m.albumIndexLoaded && m.albumIndexErr == nil && time.Since(m.albumIndexAt) < albumLibraryIndexTTL
}

func (m *Model) startAlbumIndexIfNeeded() tea.Cmd {
	if m.subsonicClient == nil || !m.albumContentFiltered() || m.albumIndexLoading || m.albumIndexFresh() {
		return nil
	}
	if !m.contentLibraryUsable(modals.ContentAlbums) {
		return nil
	}
	if m.albumIndexErr != nil && time.Since(m.albumIndexAt) < albumLibraryIndexTTL {
		return nil
	}
	m.albumIndexLoading = true
	m.albumIndexSeq++
	return subsonicAlbumIndexCmd(m.subsonicClient, m.albumIndexLibraryIDs(), m.albumIndexSeq)
}

func (m Model) libraryName(id int) string {
	for _, f := range m.musicFolders {
		if f.ID == id {
			return f.Name
		}
	}
	return ""
}

func (m Model) libraryListSummary() string {
	if len(m.musicFolders) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(m.musicFolders))
	for _, f := range m.musicFolders {
		parts = append(parts, fmt.Sprintf("%d %s", f.ID, f.Name))
	}
	return strings.Join(parts, ", ")
}

func (m Model) configuredLibrarySummary(ids []int) string {
	if len(ids) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		name := m.libraryName(id)
		if name == "" {
			parts = append(parts, fmt.Sprintf("%d (not found)", id))
		} else {
			parts = append(parts, fmt.Sprintf("%d (%s)", id, name))
		}
	}
	return strings.Join(parts, ", ")
}

func (m Model) handleMusicFoldersMsg(msg subsonicMusicFoldersMsg) (tea.Model, tea.Cmd) {
	m.musicFolders = msg.folders
	m.musicFoldersLoaded = true
	m.musicFoldersErr = msg.err
	changed := m.refreshSeparation()

	var cmds []tea.Cmd
	if m.albumContentFiltered() {
		if cmd := m.startAlbumIndexIfNeeded(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	needsSetup := m.multiLibraryMode() == "auto" &&
		m.musicFoldersErr == nil &&
		len(m.musicFolders) > 1 &&
		(len(m.albumLibraryIDs()) == 0 || len(m.singlesLibraryIDs()) == 0 || !m.libraryIDsValid())
	if needsSetup && !m.multiLibraryPrompted {
		m.multiLibraryPrompted = true
		if m.activeModal == ModalNone {
			m.multiLibraryModal = modals.NewMultiLibrarySetup(m.styles)
			m.multiLibraryModal.SetLibraries(m.musicFolders, m.albumLibraryIDs(), m.singlesLibraryIDs(), m.singleLibraryIDs())
			m.multiLibraryModal.SetSize(m.width, m.height)
			m.activeModal = ModalMultiLibrary
			cmds = append(cmds, clearKittyImagesCmdIf(m.imageProtocol))
			return m, tea.Batch(cmds...)
		}
	}

	if m.musicFoldersErr != nil {
		if m.multiLibraryMode() == "on" && m.separationActive {
			cmds = append(cmds, setStatus(&m, "Subsonic library discovery failed: "+msg.err.Error(), true))
		}
	} else if m.multiLibraryMode() == "on" && !m.libraryIDsValid() {
		if !m.multiLibraryHinted {
			m.multiLibraryHinted = true
			cmds = append(cmds, setStatus(&m, "Subsonic multi-library error: configured library ID not found", true))
		}
	} else if m.multiLibraryMode() == "single" && !m.singleLibraryActive() {
		if !m.multiLibraryHinted {
			m.multiLibraryHinted = true
			cmds = append(cmds, setStatus(&m, "Subsonic single-library mode needs a valid single_library_ids entry", true))
		}
	} else if !m.separationActive && m.multiLibraryMode() == "auto" && len(m.musicFolders) > 1 {
		if len(m.albumLibraryIDs()) == 0 || len(m.singlesLibraryIDs()) == 0 {
			if !m.multiLibraryHinted {
				m.multiLibraryHinted = true
				hint := fmt.Sprintf("Subsonic: %d libraries found (%s). Set album_library_ids and singles_library_ids to separate them.", len(m.musicFolders), m.libraryListSummary())
				cmds = append(cmds, setStatus(&m, hint, false))
			}
		} else if !m.libraryIDsValid() {
			if !m.multiLibraryHinted {
				m.multiLibraryHinted = true
				cmds = append(cmds, setStatus(&m, "Subsonic multi-library disabled: configured library ID not found", true))
			}
		}
	}

	if m.libraryModal != nil && (changed || m.musicFoldersErr != nil) {
		if m.subsonicClient != nil {
			if m.contentLibraryUsable(modals.ContentAlbums) {
				cmds = append(cmds,
					subsonicArtistsCmd(m.subsonicClient, m.libraryIDsForContent(modals.ContentAlbums)),
					subsonicGenresCmd(m.subsonicClient),
				)
			}
			cmds = append(cmds, subsonicPlaylistsCmd(m.subsonicClient))
		}
	}
	if m.activeModal == ModalSearch && m.searchModal != nil && m.searchModal.Query() != "" {
		cmds = append(cmds, modals.DebounceSearchModalCmd(m.searchModal.Query()))
	}

	return m, tea.Batch(cmds...)
}

func (m Model) scanStatusPollingNeeded() bool {
	if m.subsonicClient == nil || !m.albumContentFiltered() {
		return false
	}
	return m.activeModal == ModalLibrary || m.activeModal == ModalSearch
}

// startScanStatusPolling watches Navidrome's scan state while a library-aware
// modal is open. A finished scan can regroup albums and change album IDs, so
// the cached album-ID index has to be rebuilt when one completes.
func (m *Model) startScanStatusPolling() tea.Cmd {
	if !m.scanStatusPollingNeeded() || m.scanPolling {
		return nil
	}
	m.scanPolling = true
	return subsonicScanStatusCmd(m.subsonicClient)
}

func (m Model) handleScanStatusPollMsg() (tea.Model, tea.Cmd) {
	if !m.scanStatusPollingNeeded() {
		m.scanPolling = false
		return m, nil
	}
	return m, subsonicScanStatusCmd(m.subsonicClient)
}

func (m Model) handleScanStatusMsg(msg subsonicScanStatusMsg) (tea.Model, tea.Cmd) {
	if !m.scanStatusPollingNeeded() {
		m.scanPolling = false
		return m, nil
	}
	if msg.err != nil || msg.status == nil {
		// Servers without getScanStatus (or a transient failure) simply fall
		// back to TTL/manual invalidation. The next modal open retries once.
		m.scanPolling = false
		return m, nil
	}

	invalidated := m.navidromeScanning && !msg.status.Scanning
	if msg.status.LastScan != "" && m.albumIndexScan != "" && msg.status.LastScan != m.albumIndexScan {
		invalidated = true
	}
	m.navidromeScanning = msg.status.Scanning

	var cmds []tea.Cmd
	if invalidated {
		m.invalidateAlbumIndex()
		if cmd := m.startAlbumIndexIfNeeded(); cmd != nil {
			cmds = append(cmds, cmd)
		}
		cmds = append(cmds, setStatus(&m, "Navidrome scan finished; refreshing album index", false))
	}

	delay := navidromeScanPollInterval
	if m.navidromeScanning {
		delay = navidromeScanActivePollInterval
	}
	cmds = append(cmds, subsonicScanStatusPollCmd(delay))
	return m, tea.Batch(cmds...)
}

func (m Model) handleAlbumIndexMsg(msg subsonicAlbumIndexMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.albumIndexSeq {
		// A rescan/config change invalidated this request while it was in
		// flight; never let the stale result win.
		return m, nil
	}
	m.albumIndexLoading = false
	if msg.err != nil {
		m.albumIndexErr = msg.err
		m.albumIndexLoaded = false
		m.albumIndexAt = time.Now()
		m.deferredArtistID = ""
		return m, setStatus(&m, "Subsonic album library index unavailable: "+msg.err.Error(), true)
	}

	m.albumIndex = msg.ids
	m.albumIndexLoaded = true
	m.albumIndexErr = nil
	m.albumIndexAt = time.Now()
	if msg.scan != nil {
		m.albumIndexScan = msg.scan.LastScan
		m.navidromeScanning = msg.scan.Scanning
	}

	var cmds []tea.Cmd
	if cmd := m.startScanStatusPolling(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if m.deferredArtistID == "" || m.subsonicClient == nil {
		return m, tea.Batch(cmds...)
	}
	artistID := m.deferredArtistID
	m.deferredArtistID = ""
	cmds = append(cmds, subsonicArtistAlbumsCmd(m.subsonicClient, artistID, m.albumIndex))
	return m, tea.Batch(cmds...)
}

func (m Model) albumIndexForContent(content modals.ContentKind) map[string]struct{} {
	if content != modals.ContentAlbums || !m.albumContentFiltered() {
		return nil
	}
	if !m.albumIndexLoaded || m.albumIndexErr != nil {
		return nil
	}
	return m.albumIndex
}

func (m Model) handleMultiLibrarySetupMsg(msg modals.MultiLibrarySetupMsg) (tea.Model, tea.Cmd) {
	m.activeModal = ModalNone
	m.multiLibraryModal = nil

	if msg.Closed && msg.Disable {
		m.cfg.Subsonic.MultiLibrary = "off"
		if err := m.cfg.Save(); err != nil {
			m.refreshSeparation()
			return m, setStatus(&m, "Could not save multi-library setting: "+err.Error(), true)
		}
		m.invalidateAlbumIndex()
		m.refreshSeparation()
		return m, setStatus(&m, "Navidrome multi-library prompts disabled", false)
	}
	if msg.Closed {
		return m, setStatus(&m, "Multi-library setup skipped for now", false)
	}

	singleMode := len(msg.SingleIDs) > 0
	splitMode := len(msg.AlbumIDs) > 0 || len(msg.SinglesIDs) > 0
	if singleMode && splitMode {
		m.refreshSeparation()
		return m, setStatus(&m, "Choose either a single library or an Albums / Playlists & Singles split", true)
	}
	if !singleMode && (len(msg.AlbumIDs) == 0 || len(msg.SinglesIDs) == 0) {
		m.refreshSeparation()
		return m, setStatus(&m, "Multi-library setup needs at least one Albums and one Playlists & Singles library", true)
	}

	if singleMode {
		m.cfg.Subsonic.MultiLibrary = "single"
		m.cfg.Subsonic.SingleLibraryIDs = msg.SingleIDs
		m.cfg.Subsonic.AlbumLibraryIDs = nil
		m.cfg.Subsonic.SinglesLibraryIDs = nil
	} else {
		m.cfg.Subsonic.MultiLibrary = "auto"
		m.cfg.Subsonic.AlbumLibraryIDs = msg.AlbumIDs
		m.cfg.Subsonic.SinglesLibraryIDs = msg.SinglesIDs
		m.cfg.Subsonic.SingleLibraryIDs = nil
	}
	saveErr := m.cfg.Save()
	// The configured libraries may have changed, so any cached album-ID
	// index now belongs to the old selection and must be rebuilt.
	m.invalidateAlbumIndex()
	m.refreshSeparation()

	var cmds []tea.Cmd
	if m.albumContentFiltered() {
		if cmd := m.startAlbumIndexIfNeeded(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	label := "Navidrome multi-library enabled"
	if singleMode {
		label = "Navidrome single-library mode enabled"
	}
	if saveErr != nil {
		cmds = append(cmds, setStatus(&m, label+" for this session, but config save failed: "+saveErr.Error(), true))
	} else {
		cmds = append(cmds, setStatus(&m, label, false))
	}
	return m, tea.Batch(cmds...)
}
