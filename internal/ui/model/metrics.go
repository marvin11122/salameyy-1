package model

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/salamey/salamey/internal/ui/styles"
)

// MetricsDisplay provides verbose metrics display for the TUI.
type MetricsDisplay struct {
	startTime     time.Time
	tokenCount    int
	lastTokenTime time.Time
	tokenRate     float64
	queueSize     int
	isProcessing  bool
	memoryUsed    uint64
	memoryTotal   uint64
}

// NewMetricsDisplay creates a new MetricsDisplay instance.
func NewMetricsDisplay() *MetricsDisplay {
	return &MetricsDisplay{
		startTime: time.Now(),
	}
}

// Reset starts a fresh metrics window.
func (m *MetricsDisplay) Reset() {
	m.startTime = time.Now()
	m.tokenCount = 0
	m.lastTokenTime = time.Time{}
	m.tokenRate = 0
	m.queueSize = 0
	m.isProcessing = false
	m.memoryUsed = 0
	m.memoryTotal = 0
}

// UpdateTokenRate updates the token rate calculation.
func (m *MetricsDisplay) UpdateTokenRate(count int) {
	if count <= 0 {
		return
	}
	now := time.Now()
	if !m.lastTokenTime.IsZero() {
		elapsed := now.Sub(m.lastTokenTime).Seconds()
		if elapsed > 0 {
			m.tokenRate = float64(count) / elapsed
		}
	}
	m.tokenCount += count
	m.lastTokenTime = now
}

// AddTokenCount adds tokens without changing the current rate window.
func (m *MetricsDisplay) AddTokenCount(count int) {
	if count > 0 {
		m.tokenCount += count
	}
}

// SetQueueSize sets the current queue size.
func (m *MetricsDisplay) SetQueueSize(size int) {
	m.queueSize = size
}

// SetProcessing sets whether the agent is currently processing.
func (m *MetricsDisplay) SetProcessing(processing bool) {
	m.isProcessing = processing
	if processing {
		m.lastTokenTime = time.Now()
	}
}

// SetMemoryUsage sets the memory usage statistics.
func (m *MetricsDisplay) SetMemoryUsage(used, total uint64) {
	m.memoryUsed = used
	m.memoryTotal = total
}

// SessionDuration returns the duration of the current session.
func (m *MetricsDisplay) SessionDuration() time.Duration {
	return time.Since(m.startTime)
}

// Render renders the metrics display.
func (m *MetricsDisplay) Render(t *styles.Styles, width int) string {
	if width < 20 {
		return ""
	}

	var parts []string

	// Session duration
	duration := m.SessionDuration()
	durationStr := formatDuration(duration)
	parts = append(parts, t.Metrics.TokenRate.Render("◷ ")+t.Base.Render(durationStr))

	// Token rate
	if m.tokenRate > 0 {
		rateStr := fmt.Sprintf("%.1f tok/s", m.tokenRate)
		parts = append(parts, t.Metrics.TokenRate.Render("↯ ")+t.Base.Render(rateStr))
	}

	// Queue size
	if m.queueSize > 0 {
		queueStr := fmt.Sprintf("QUEUE %d", m.queueSize)
		icon := "·"
		if m.isProcessing {
			icon = "◌"
		}
		parts = append(parts, t.Metrics.QueueSize.Render(icon+" ")+t.Base.Render(queueStr))
	}

	// Total tokens
	if m.tokenCount > 0 {
		tokenStr := fmt.Sprintf("%d TOK", m.tokenCount)
		parts = append(parts, t.Base.Render(tokenStr))
	}

	// Memory usage (if available)
	if m.memoryTotal > 0 {
		usedMB := float64(m.memoryUsed) / 1024 / 1024
		totalMB := float64(m.memoryTotal) / 1024 / 1024
		memStr := fmt.Sprintf("%.0f/%.0f MB", usedMB, totalMB)
		parts = append(parts, t.Metrics.MemoryBar.Render("MEM ")+t.Base.Render(memStr))
	}

	if len(parts) == 0 {
		return ""
	}

	separator := t.Subtle.Render("  ·  ")
	return strings.Join(parts, separator)
}

// formatDuration formats a duration into a human-readable string.
func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		mins := int(d.Minutes())
		secs := int(d.Seconds()) % 60
		return fmt.Sprintf("%dm %ds", mins, secs)
	}
	hours := int(d.Hours())
	mins := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh %dm", hours, mins)
}

// RenderStatusBar renders a compact status bar with key metrics.
func (m *MetricsDisplay) RenderStatusBar(t *styles.Styles, width int) string {
	var b strings.Builder

	// Left side: session duration
	duration := formatDuration(m.SessionDuration())
	b.WriteString(t.Metrics.TokenRate.Render(duration))

	// Center: fill with separator
	centerWidth := width - lipgloss.Width(duration) - 20
	if centerWidth > 10 {
		b.WriteString(strings.Repeat("─", centerWidth))
	}

	// Right side: token count and rate
	right := ""
	if m.tokenRate > 0 {
		right = fmt.Sprintf("%.1f tok/s", m.tokenRate)
	}
	if m.tokenCount > 0 {
		if right != "" {
			right += " │ "
		}
		right += fmt.Sprintf("%d tokens", m.tokenCount)
	}
	b.WriteString(t.Base.Render(right))

	return b.String()
}

// RenderMiniMetrics renders a minimal metrics display for headers.
func (m *MetricsDisplay) RenderMiniMetrics(t *styles.Styles) string {
	var parts []string

	if m.tokenCount > 0 {
		parts = append(parts, fmt.Sprintf("T:%d", m.tokenCount))
	}
	if m.tokenRate > 0 {
		parts = append(parts, fmt.Sprintf("%.0f/s", m.tokenRate))
	}
	if m.queueSize > 0 {
		parts = append(parts, fmt.Sprintf("Q:%d", m.queueSize))
	}

	if len(parts) == 0 {
		return ""
	}

	return t.Metrics.QueueSize.Render(strings.Join(parts, " "))
}
