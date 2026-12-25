package main

// THEME — SALAMEY OMNI design system.
// Neon-dusk palette, per-rune gradient type, pills, keycaps, cards, ANSI-aware
// clipping. Everything here is dependency-free besides lipgloss.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

const (
	hexBg       = "#0B0A12"
	hexPanel    = "#13121C"
	hexPanel2   = "#1B1A28"
	hexPanel3   = "#242235"
	hexBorder   = "#2D2B40"
	hexBorderHi = "#5B4B9A"
	hexText     = "#E9E7F2"
	hexDim      = "#8B88A6"
	hexFaint    = "#5E5B78"
	hexPink     = "#FF6B9D"
	hexViolet   = "#A78BFA"
	hexIndigo   = "#818CF8"
	hexCyan     = "#22D3EE"
	hexGreen    = "#4ADE80"
	hexAmber    = "#FBBF24"
	hexRed      = "#FB7185"
	hexInk      = "#0B0A12"
)

// gradientStops is the signature SALAMEY OMNI fade: pink → violet → indigo → cyan.
var gradientStops = []string{hexPink, "#C084FC", hexIndigo, hexCyan}

var (
	cAccent = lipgloss.Color(hexPink)
	cCyan   = lipgloss.Color(hexCyan)
	cGreen  = lipgloss.Color(hexGreen)
	cAmber  = lipgloss.Color(hexAmber)
	cRed    = lipgloss.Color(hexRed)
	cDim    = lipgloss.Color(hexDim)
	cPanel  = lipgloss.Color(hexPanel)
	cBorder = lipgloss.Color(hexBorder)

	cWhite  = lipgloss.Color(hexText)
	cFaint  = lipgloss.Color(hexFaint)
	cPink   = lipgloss.Color(hexPink)
	cViolet = lipgloss.Color(hexViolet)
	cIndigo = lipgloss.Color(hexIndigo)
	cPanel2 = lipgloss.Color(hexPanel2)
	cInkC   = lipgloss.Color(hexInk)

	stBrand  = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	stTitle  = lipgloss.NewStyle().Foreground(cCyan).Bold(true)
	stDim    = lipgloss.NewStyle().Foreground(cDim)
	stFaint  = lipgloss.NewStyle().Foreground(cFaint)
	stGood   = lipgloss.NewStyle().Foreground(cGreen).Bold(true)
	stWarn   = lipgloss.NewStyle().Foreground(cAmber).Bold(true)
	stBad    = lipgloss.NewStyle().Foreground(cRed).Bold(true)
	stText   = lipgloss.NewStyle().Foreground(cWhite)
	stBold   = lipgloss.NewStyle().Foreground(cWhite).Bold(true)
	stPink   = lipgloss.NewStyle().Foreground(cPink).Bold(true)
	stViolet = lipgloss.NewStyle().Foreground(cViolet).Bold(true)
	stCyan   = lipgloss.NewStyle().Foreground(cCyan).Bold(true)
	stPanel  = lipgloss.NewStyle().Background(cPanel).Border(lipgloss.RoundedBorder()).BorderForeground(cBorder).Padding(1, 2)
	stInput  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#23232F")).Padding(0, 1)
	stUser   = lipgloss.NewStyle().Foreground(cCyan).Bold(true)
	stAI     = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
)

// ---------- color math ----------

func parseHex(h string) (float64, float64, float64) {
	h = strings.TrimPrefix(h, "#")
	if len(h) != 6 {
		return 0.5, 0.5, 0.5
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0.5, 0.5, 0.5
	}
	return float64((v>>16)&0xff) / 255, float64((v>>8)&0xff) / 255, float64(v&0xff) / 255
}

func toHex(r, g, b float64) string {
	cl := func(f float64) int {
		return int(math.Round(math.Max(0, math.Min(1, f)) * 255))
	}
	return fmt.Sprintf("#%02X%02X%02X", cl(r), cl(g), cl(b))
}

// sampleGradient returns the interpolated hex color at t ∈ [0,1].
func sampleGradient(t float64, stops []string) string {
	if len(stops) == 0 {
		return hexText
	}
	if len(stops) == 1 {
		return stops[0]
	}
	if t <= 0 {
		return stops[0]
	}
	if t >= 1 {
		return stops[len(stops)-1]
	}
	seg := t * float64(len(stops)-1)
	i := int(seg)
	f := seg - float64(i)
	r1, g1, b1 := parseHex(stops[i])
	r2, g2, b2 := parseHex(stops[i+1])
	return toHex(r1+(r2-r1)*f, g1+(g2-g1)*f, b1+(b2-b1)*f)
}

// gradText colors every visible rune of s along the gradient.
func gradText(s string, stops ...string) string {
	if len(stops) == 0 {
		stops = gradientStops
	}
	runes := []rune(s)
	// positions of visible runes drive the gradient so trailing/leading spaces
	// don't skew it
	first, last := -1, -1
	for i, r := range runes {
		if r != ' ' {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return s
	}
	var sb strings.Builder
	span := float64(last - first)
	for i, r := range runes {
		if r == ' ' {
			sb.WriteRune(r)
			continue
		}
		t := 0.0
		if span > 0 {
			t = float64(i-first) / span
		}
		st := lipgloss.NewStyle().Foreground(lipgloss.Color(sampleGradient(t, stops))).Bold(true)
		sb.WriteString(st.Render(string(r)))
	}
	return sb.String()
}

// gradRule renders a horizontal rule with a moving gradient.
func gradRule(w int, phase int) string {
	if w < 1 {
		return ""
	}
	var sb strings.Builder
	for i := 0; i < w; i++ {
		t := float64((i+phase)%max(1, w)) / float64(max(1, w))
		// keep the wave soft: two symmetric sweeps
		t = 0.5 - 0.5*math.Cos(2*math.Pi*t)
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(sampleGradient(t, gradientStops))).Render("─"))
	}
	return sb.String()
}

// ---------- atomic UI pieces ----------

func pill(text, bg, fg string, bold bool) string {
	st := lipgloss.NewStyle().Background(lipgloss.Color(bg)).Foreground(lipgloss.Color(fg)).Padding(0, 1)
	if bold {
		st = st.Bold(true)
	}
	return st.Render(text)
}

func pillPink(text string) string  { return pill(text, hexPink, hexInk, true) }
func pillCyan(text string) string  { return pill(text, hexCyan, hexInk, true) }
func pillGreen(text string) string { return pill("● "+text, hexGreen, hexInk, true) }
func pillRed(text string) string   { return pill("● "+text, hexRed, hexInk, true) }
func pillAmber(text string) string { return pill("● "+text, hexAmber, hexInk, true) }
func pillGhost(text string) string {
	return lipgloss.NewStyle().Foreground(cDim).Background(lipgloss.Color(hexPanel2)).Padding(0, 1).Render(text)
}

// kbd renders a keycap + label: [c] chat
func kbd(key, label string) string {
	k := lipgloss.NewStyle().Foreground(cInkC).Background(cCyan).Bold(true).Padding(0, 0).Render(" " + key + " ")
	l := lipgloss.NewStyle().Foreground(cDim).Render(" " + label)
	return k + l
}

func iconForKind(kind string) (string, string) {
	switch strings.ToUpper(kind) {
	case "THINK":
		return "◆", hexViolet
	case "TOOL":
		return "⚡", hexPink
	case "RESULT":
		return "✓", hexGreen
	case "ANSWER":
		return "★", hexAmber
	case "ERROR":
		return "✖", hexRed
	default:
		return "•", hexCyan
	}
}

// stripANSI removes ANSI CSI/ESC sequences (for width-safe plain truncation).
func stripANSI(s string) string {
	var sb strings.Builder
	const (
		stNormal = iota
		stEsc
		stCSI
	)
	state := stNormal
	for _, r := range s {
		switch state {
		case stNormal:
			if r == '\x1b' {
				state = stEsc
			} else {
				sb.WriteRune(r)
			}
		case stEsc:
			if r == '[' {
				state = stCSI
			} else {
				state = stNormal
			}
		case stCSI:
			if r >= '@' && r <= '~' {
				state = stNormal
			}
		}
	}
	return sb.String()
}

// clipANSI truncates s to at most w display cells, preserving escape codes,
// and appends an ellipsis when truncated.
func clipANSI(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	var sb strings.Builder
	used := 0
	// state: 0 normal, 1 after ESC, 2 inside CSI
	state := 0
	for _, r := range s {
		switch state {
		case 0:
			if r == '\x1b' {
				sb.WriteRune(r)
				state = 1
				continue
			}
			rw := lipgloss.Width(string(r))
			if used+rw > w-1 {
				sb.WriteString("\x1b[0m…")
				return sb.String()
			}
			sb.WriteRune(r)
			used += rw
		case 1:
			sb.WriteRune(r)
			if r == '[' {
				state = 2
			} else {
				state = 0
			}
		case 2:
			sb.WriteRune(r)
			if r >= '@' && r <= '~' {
				state = 0
			}
		}
	}
	return sb.String()
}

// fitWidth right-pads s with spaces to exactly w display cells (clipping if needed).
func fitWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = clipANSI(s, w)
	if d := w - lipgloss.Width(s); d > 0 {
		s += strings.Repeat(" ", d)
	}
	return s
}

// justify puts left and right on one line of exactly w cells.
func justify(left, right string, w int) string {
	rw := lipgloss.Width(right)
	lw := lipgloss.Width(left)
	if lw+rw+1 > w {
		left = clipANSI(left, max(0, w-rw-1))
		lw = lipgloss.Width(left)
	}
	gap := max(1, w-lw-rw)
	res := left + strings.Repeat(" ", gap) + right
	if lipgloss.Width(res) > w {
		res = clipANSI(res, w)
	}
	return res
}

// cardBox renders a rounded panel with a title row and fixed total width.
// focused cards get a gradient border; others a subtle hairline.
func cardBox(w int, title, right, body string, focused bool) string {
	if w < 12 {
		w = 12
	}
	inner := w - 4 // border (2) + padding (2)
	var head string
	bar := lipgloss.NewStyle().Foreground(cPink).Bold(true).Render("▎")
	ts := lipgloss.NewStyle().Foreground(cWhite).Bold(true).Render(title)
	rs := lipgloss.NewStyle().Foreground(cDim).Render(right)
	head = justify(bar+ts, rs, inner)

	var lines []string
	lines = append(lines, head)
	for _, ln := range strings.Split(body, "\n") {
		lines = append(lines, clipANSI(ln, inner))
	}
	content := strings.Join(lines, "\n")

	base := lipgloss.NewStyle().
		Background(lipgloss.Color(hexPanel)).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cBorder).
		Padding(0, 1).
		Width(w)
	if focused {
		base = base.BorderForegroundBlend(lipgloss.Color(hexPink), lipgloss.Color(hexViolet), lipgloss.Color(hexCyan)).BorderForegroundBlendOffset(len(lines) + 2)
	}
	return base.Render(content)
}

// padBody pads/truncates body lines so the card content has exactly h lines.
func padBody(body string, h int) string {
	lines := strings.Split(body, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func healthStyle(s int) lipgloss.Style {
	switch {
	case s >= 75:
		return stGood
	case s >= 50:
		return stWarn
	default:
		return stBad
	}
}

// gaugeBar renders a neon progress bar of the given cell width.
func gaugeBar(score, width int) string {
	if width < 1 {
		width = 1
	}
	score = max(0, min(100, score))
	filled := score * width / 100
	col := hexGreen
	if score < 50 {
		col = hexRed
	} else if score < 75 {
		col = hexAmber
	}
	full := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(strings.Repeat("█", filled))
	rest := lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("░", width-filled))
	return full + rest
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func clockNow() string { return time.Now().Format("15:04:05") }

// equalizer renders a tiny animated spectrum for the sidebar / status bar.
func equalizer(tick, bars int) string {
	if bars < 1 {
		bars = 6
	}
	glyphs := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	var sb strings.Builder
	for i := 0; i < bars; i++ {
		// deterministic pseudo-wave: mix tick and bar index
		h := (tick*37 + i*53 + (tick*i*17)%29) % 8
		if (tick+i)%5 == 0 {
			h = 0
		}
		col := sampleGradient(float64(i)/float64(max(1, bars-1)), gradientStops)
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(string(glyphs[h])))
	}
	return sb.String()
}
