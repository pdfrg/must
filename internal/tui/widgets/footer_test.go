package widgets

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestFooterCentersIndicatorsWithinWidth(t *testing.T) {
	style := lipgloss.NewStyle()
	f := NewFooter(style, style, style)
	f.SetScrobbleServices([]string{"fm", "lf", "lb"})
	f.SetLidarrConfigured(true)
	f.SetLidarrState(LidarrStateMonitored)

	const width = 130
	f.SetWidth(width)
	view := f.View()

	lines := strings.Split(view, "\n")
	for _, line := range lines {
		if w := lipgloss.Width(line); w > width {
			t.Errorf("line %q width %d exceeds footer width %d", line, w, width)
		}
	}

	top := lines[0]
	if !strings.HasPrefix(top, " ") {
		t.Errorf("footer top line is not centered: %q", top)
	}
	for _, ind := range []string{"[fm][lf][lb]", "[L]"} {
		if !strings.Contains(top, ind) {
			t.Errorf("footer top line missing indicator %q: %q", ind, top)
		}
	}
}
