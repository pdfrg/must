package modals

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/pdfrg/must/internal/api"
	"github.com/pdfrg/must/internal/config"
)

type MultiLibrarySetupMsg struct {
	Closed     bool
	Disable    bool
	AlbumIDs   []int
	SinglesIDs []int
	SingleIDs  []int
}

type libraryAssignment int

const (
	assignIgnore libraryAssignment = iota
	assignAlbums
	assignSingles
	assignSingle
)

type multiLibraryRow struct {
	ID         int
	Name       string
	Assignment libraryAssignment
}

type MultiLibrarySetup struct {
	styles *config.ThemeStyles
	width  int
	height int
	cursor int
	rows   []multiLibraryRow
	notice string
}

func NewMultiLibrarySetup(styles *config.ThemeStyles) *MultiLibrarySetup {
	return &MultiLibrarySetup{styles: styles}
}

func (m *MultiLibrarySetup) SetSize(width, height int) {
	m.width = width
	m.height = height
}

func (m *MultiLibrarySetup) SetLibraries(folders []api.MusicFolder, albumIDs, singlesIDs, singleIDs []int) {
	m.rows = m.rows[:0]
	albumSet := make(map[int]bool, len(albumIDs))
	singleSet := make(map[int]bool, len(singlesIDs))
	singleLibrarySet := make(map[int]bool, len(singleIDs))
	for _, id := range albumIDs {
		albumSet[id] = true
	}
	for _, id := range singlesIDs {
		singleSet[id] = true
	}
	for _, id := range singleIDs {
		singleLibrarySet[id] = true
	}

	explicit := len(albumIDs) > 0 || len(singlesIDs) > 0 || len(singleIDs) > 0
	for _, f := range folders {
		assignment := assignIgnore
		if explicit {
			if albumSet[f.ID] {
				assignment = assignAlbums
			} else if singleSet[f.ID] {
				assignment = assignSingles
			} else if singleLibrarySet[f.ID] {
				assignment = assignSingle
			}
		} else {
			assignment = heuristicAssignment(f.Name)
		}
		m.rows = append(m.rows, multiLibraryRow{ID: f.ID, Name: f.Name, Assignment: assignment})
	}

	if !explicit {
		m.fillMissingAssignments()
	}
	m.cursor = 0
	m.notice = ""
}

func heuristicAssignment(name string) libraryAssignment {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "playlist"),
		strings.Contains(lower, "single"),
		strings.Contains(lower, "download"):
		return assignSingles
	case strings.Contains(lower, "album"),
		strings.Contains(lower, "music"),
		strings.Contains(lower, "library"):
		return assignAlbums
	default:
		return assignIgnore
	}
}

func (m *MultiLibrarySetup) fillMissingAssignments() {
	hasAlbums, hasSingles := false, false
	for _, row := range m.rows {
		if row.Assignment == assignAlbums {
			hasAlbums = true
		}
		if row.Assignment == assignSingles {
			hasSingles = true
		}
	}
	for i := range m.rows {
		if m.rows[i].Assignment != assignIgnore {
			continue
		}
		if !hasAlbums {
			m.rows[i].Assignment = assignAlbums
			hasAlbums = true
			continue
		}
		if !hasSingles {
			m.rows[i].Assignment = assignSingles
			hasSingles = true
		}
	}
}

func (m *MultiLibrarySetup) Update(msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch key.String() {
	case "esc", "q":
		return func() tea.Msg { return MultiLibrarySetupMsg{Closed: true} }
	case "d":
		return func() tea.Msg { return MultiLibrarySetupMsg{Closed: true, Disable: true} }
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
		return nil
	case "down", "j":
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}
		return nil
	case "home":
		m.cursor = 0
		return nil
	case "end":
		if len(m.rows) > 0 {
			m.cursor = len(m.rows) - 1
		}
		return nil
	case "a", "1":
		m.assignCurrent(assignAlbums)
		return nil
	case "p", "2":
		m.assignCurrent(assignSingles)
		return nil
	case "s", "3":
		m.assignCurrent(assignSingle)
		return nil
	case "i", "0":
		m.assignCurrent(assignIgnore)
		return nil
	case "enter":
		albumIDs, singlesIDs, singleIDs := m.selectedIDs()
		if len(singleIDs) > 0 {
			if len(albumIDs) > 0 || len(singlesIDs) > 0 {
				m.notice = "Choose either a Single library or an Albums / Playlists & Singles split."
				return nil
			}
			return func() tea.Msg {
				return MultiLibrarySetupMsg{SingleIDs: singleIDs}
			}
		}
		if len(albumIDs) == 0 || len(singlesIDs) == 0 {
			m.notice = "Assign a Single library, or at least one Albums and one Playlists & Singles library."
			return nil
		}
		return func() tea.Msg {
			return MultiLibrarySetupMsg{AlbumIDs: albumIDs, SinglesIDs: singlesIDs}
		}
	}
	return nil
}

func (m *MultiLibrarySetup) assignCurrent(assignment libraryAssignment) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return
	}
	switch assignment {
	case assignSingle:
		for i := range m.rows {
			m.rows[i].Assignment = assignIgnore
		}
	case assignAlbums, assignSingles:
		for i := range m.rows {
			if m.rows[i].Assignment == assignSingle {
				m.rows[i].Assignment = assignIgnore
			}
		}
	}
	m.rows[m.cursor].Assignment = assignment
	m.notice = ""
}

func (m MultiLibrarySetup) selectedIDs() (albumIDs, singlesIDs, singleIDs []int) {
	for _, row := range m.rows {
		switch row.Assignment {
		case assignAlbums:
			albumIDs = append(albumIDs, row.ID)
		case assignSingles:
			singlesIDs = append(singlesIDs, row.ID)
		case assignSingle:
			singleIDs = append(singleIDs, row.ID)
		}
	}
	return albumIDs, singlesIDs, singleIDs
}

func (m MultiLibrarySetup) View() string {
	contentWidth := 70
	if m.width-8 < contentWidth {
		contentWidth = m.width - 8
	}
	if contentWidth < 40 {
		contentWidth = 40
	}

	var b strings.Builder
	b.WriteString(centerStyled(m.styles.AccentStyle.Render("NAVIDROME MULTI-LIBRARY"), contentWidth))
	b.WriteString("\n\n")
	b.WriteString(m.styles.MutedStyle.Render("Choose a single library, or split libraries into albums and playlists/singles."))
	b.WriteString("\n")
	b.WriteString(m.styles.MutedStyle.Render("You can change this later in ~/.config/must/config.toml."))
	b.WriteString("\n\n")

	maxRows := m.height - 13
	if maxRows < 3 {
		maxRows = 3
	}
	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	for i := 0; i < maxRows && start+i < len(m.rows); i++ {
		row := m.rows[start+i]
		assignment := "ignore"
		switch row.Assignment {
		case assignAlbums:
			assignment = "Albums"
		case assignSingles:
			assignment = "Playlists & Singles"
		case assignSingle:
			assignment = "Single library"
		}
		line := fmt.Sprintf("%d  %-34s  %s", row.ID, row.Name, assignment)
		line = ansi.Truncate(line, contentWidth-4, "…")
		if start+i == m.cursor {
			line = m.styles.CursorStyle.Render("> " + line)
		} else {
			line = m.styles.MutedStyle.Render("  " + line)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}

	if m.notice != "" {
		b.WriteString("\n")
		b.WriteString(m.styles.AccentStyle.Render(m.notice))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	help := m.styles.AccentStyle.Render("↑/↓") + m.styles.MutedStyle.Render(" select  ") +
		m.styles.AccentStyle.Render("a") + m.styles.MutedStyle.Render(" albums  ") +
		m.styles.AccentStyle.Render("p") + m.styles.MutedStyle.Render(" playlists/singles  ") +
		m.styles.AccentStyle.Render("s") + m.styles.MutedStyle.Render(" single  ") +
		m.styles.AccentStyle.Render("i") + m.styles.MutedStyle.Render(" ignore")
	b.WriteString(centerStyled(help, contentWidth))
	b.WriteString("\n")
	help2 := m.styles.AccentStyle.Render("enter") + m.styles.MutedStyle.Render(" save  ") +
		m.styles.AccentStyle.Render("d") + m.styles.MutedStyle.Render(" don't ask again  ") +
		m.styles.AccentStyle.Render("esc") + m.styles.MutedStyle.Render(" later")
	b.WriteString(centerStyled(help2, contentWidth))

	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.styles.AccentStyle.GetForeground()).
		Padding(1, 2).
		Width(contentWidth + 4)

	rendered := modalStyle.Render(b.String())
	visWidth := lipgloss.Width(rendered)
	visHeight := lipgloss.Height(rendered)
	padLeft := max(0, (m.width-visWidth)/2)
	padTop := max(0, (m.height-visHeight)/2)
	if padTop == 0 && padLeft == 0 {
		return rendered
	}
	padStr := strings.Repeat(" ", padLeft)
	var sb strings.Builder
	for i := 0; i < padTop; i++ {
		sb.WriteString("\n")
	}
	for i, line := range strings.Split(rendered, "\n") {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(padStr)
		sb.WriteString(line)
	}
	return sb.String()
}
