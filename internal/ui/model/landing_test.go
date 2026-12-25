package model

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/salamey/salamey/internal/ui/styles"
)

func TestLandingPanelFitsRequestedWidth(t *testing.T) {
	t.Parallel()

	theme := styles.DefaultStyles()
	for _, width := range []int{40, 68, 80, 120} {
		panel := landingPanel(&theme, width, "WORKSPACE", "workspace body")
		if got := lipgloss.Width(panel); got != width {
			t.Errorf("landing panel width = %d, want %d", got, width)
		}
	}
}

func TestLandingCommandRailFitsRequestedWidth(t *testing.T) {
	t.Parallel()

	theme := styles.DefaultStyles()
	for _, width := range []int{24, 40, 80} {
		rail := landingCommandRail(&theme, width)
		if got := lipgloss.Width(rail); got > width {
			t.Errorf("command rail width = %d, want at most %d", got, width)
		}
	}
}
