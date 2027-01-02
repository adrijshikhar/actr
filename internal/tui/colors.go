package tui

import "github.com/charmbracelet/lipgloss"

// Text colours for dark and light terminals; styles with their own background keep fixed colours.
var (
	colorText    = lipgloss.AdaptiveColor{Light: "#1E293B", Dark: "#E2E8F0"}
	colorInput   = lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#FFFFFF"}
	colorMuted   = lipgloss.AdaptiveColor{Light: "#475569", Dark: "#94A3B8"}
	colorDim     = lipgloss.AdaptiveColor{Light: "#475569", Dark: "#64748B"}
	colorFaint   = lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#475569"}
	colorBorder  = lipgloss.AdaptiveColor{Light: "#94A3B8", Dark: "#334155"}
	colorAccent  = lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#38BDF8"}
	colorGreen   = lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#22C55E"}
	colorRunning = lipgloss.AdaptiveColor{Light: "#047857", Dark: "#10B981"}
	colorRed     = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#EF4444"}
	colorNoMatch = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#F87171"}
	colorYellow  = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#F59E0B"}
	colorPurple  = lipgloss.AdaptiveColor{Light: "#7E22CE", Dark: "#A855F7"}
	colorViolet  = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#8B5CF6"}
	colorCyan    = lipgloss.AdaptiveColor{Light: "#0E7490", Dark: "#06B6D4"}
)

// gradientStop resolves a colour for progress.WithGradient, which takes only strings.
func gradientStop(c lipgloss.AdaptiveColor) string {
	if lipgloss.HasDarkBackground() {
		return c.Dark
	}
	return c.Light
}
