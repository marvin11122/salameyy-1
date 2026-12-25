package main

// FACE — the animated OMNI core. A block-glyph AI face whose eyes and mouth
// react to what the machine is doing (idle, scanning, thinking, streaming,
// agent work, alert). Rendered with a per-rune neon gradient.

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	faceW = 27
	faceH = 10
)

// faceCanvas builds a blank faceW x faceH grid of spaces.
func faceCanvas() [][]rune {
	g := make([][]rune, faceH)
	for i := range g {
		g[i] = []rune(strings.Repeat(" ", faceW))
	}
	return g
}

func put(g [][]rune, row, col int, s string) {
	if row < 0 || row >= len(g) {
		return
	}
	rs := []rune(s)
	for i, r := range rs {
		if col+i >= 0 && col+i < len(g[row]) {
			g[row][col+i] = r
		}
	}
}

var faceEyes = map[string][3]string{
	"open":  {"████", "█  █", "████"},
	"blink": {"    ", "▁▁▁▁", "    "},
	"wide":  {"▄▄▄▄", "█  █", "▀▀▀▀"},
	"happy": {"▄▄▄▄", "▀  ▀", "    "},
}

var faceMouths = map[string]string{
	"idle":       "╲▁▁▁▁▁▁▁╱",
	"smile":      " ╲▁▁▁▁▁╱ ",
	"flat":       "▁▁▁▁▁▁▁▁▁",
	"talk0":      "▄▄▄▄▄▄▄▄▄",
	"talk1":      "█████████",
	"talk2":      "▀▀▀▀▀▀▀▀▀",
	"open":       "▄███████▄",
	"think0":     "  ▁▁▁▁▁  ",
	"think1":     " ▁▁▁▁▁▁▁ ",
	"think2":     "▁▁▁▁▁▁▁▁▁",
	"wobble0":    "╲▁▁▁▁▁▁▁╱",
	"wobble1":    " ╲▁▁▁▁▁╱ ",
	"o":          "   ▄▄▄▄▄   ",
	"smallsmile": " ╲▁▁▁▁▁╱ ",
}

// faceFrame returns the raw face art for a state + tick.
// state: idle | scan | think | talk | agent | alert | happy
func faceFrame(state string, tick int) string {
	g := faceCanvas()
	// antenna
	put(g, 0, 12, "▟█▙")
	put(g, 1, 11, "▐███▌")
	// head shell
	put(g, 2, 5, "╭───────────────╮")
	put(g, 3, 4, "╱")
	put(g, 3, 22, "╲")
	put(g, 4, 4, "│")
	put(g, 4, 22, "│")
	put(g, 5, 4, "│")
	put(g, 5, 22, "│")
	put(g, 6, 4, "│")
	put(g, 6, 22, "│")
	put(g, 7, 4, "│")
	put(g, 7, 22, "│")
	put(g, 8, 4, "╲")
	put(g, 8, 22, "╱")
	put(g, 9, 5, "╰───────────────╯")

	eyes := "open"
	mouth := "idle"
	switch state {
	case "scan":
		eyes = "open"
		if tick%8 < 2 {
			eyes = "blink"
		}
		mouth = []string{"think0", "think1", "think2", "think1"}[tick%4]
	case "think":
		eyes = "open"
		if tick%10 == 0 {
			eyes = "blink"
		}
		mouth = []string{"think0", "think1", "think2", "think2", "think1", "think0"}[tick%6]
	case "talk":
		eyes = "wide"
		mouth = []string{"talk0", "talk1", "talk2", "talk1", "open", "talk1", "talk2", "talk0"}[tick%8]
	case "agent":
		eyes = "wide"
		mouth = []string{"talk1", "talk0", "flat", "talk2", "talk1", "open"}[tick%6]
	case "alert":
		eyes = "wide"
		mouth = []string{"open", "talk0", "open", "talk1"}[tick%4]
	case "happy":
		eyes = "happy"
		mouth = "smile"
	default: // idle
		if tick%16 < 2 {
			eyes = "blink"
		} else if tick%16 == 8 {
			eyes = "happy"
		}
		switch {
		case tick%24 == 0:
			mouth = "smile"
		case tick%24 == 12:
			mouth = "wobble1"
		default:
			mouth = "idle"
		}
	}

	e := faceEyes[eyes]
	// left eye at col 8, right eye at col 15
	put(g, 3, 8, e[0])
	put(g, 4, 8, e[1])
	put(g, 5, 8, e[2])
	put(g, 3, 15, e[0])
	put(g, 4, 15, e[1])
	put(g, 5, 15, e[2])
	put(g, 7, 9, faceMouths[mouth])

	lines := make([]string, faceH)
	for i, row := range g {
		lines[i] = strings.TrimRight(string(row), " ")
	}
	return strings.Join(lines, "\n")
}

// faceStops picks the gradient for a mood.
func faceStops(state string) []string {
	switch state {
	case "alert":
		return []string{hexAmber, "#FB923C", hexRed}
	case "agent":
		return []string{hexPink, "#F472B6", hexViolet, hexCyan}
	case "happy":
		return []string{hexGreen, hexCyan, hexIndigo}
	default:
		return gradientStops
	}
}

// renderFace returns the gradient-colored face art, horizontally centered in
// width w and vertically padded to h lines.
func renderFace(state string, tick, w, h int) string {
	raw := faceFrame(state, tick)
	stops := faceStops(state)
	rows := strings.Split(raw, "\n")
	out := make([]string, 0, max(len(rows), h))
	for _, r := range rows {
		// center within w using plain spaces first, then gradient only glyphs
		pad := max(0, (w-lipgloss.Width(r))/2)
		out = append(out, strings.Repeat(" ", pad)+gradText(strings.TrimLeft(r, " "), stops...))
	}
	// vertical centering
	if h > len(out) {
		top := (h - len(out)) / 2
		var padded []string
		for i := 0; i < top; i++ {
			padded = append(padded, strings.Repeat(" ", w))
		}
		padded = append(padded, out...)
		for len(padded) < h {
			padded = append(padded, strings.Repeat(" ", w))
		}
		out = padded
	}
	if len(out) > h {
		out = out[:h]
	}
	return strings.Join(out, "\n")
}

// or build a clean 4-letter OMNI block: O(6) N(6) M(9) I(6) + gaps → 33 wide.
func blockWordmark() string {
	O := []string{" ████ ", "██  ██", "██  ██", "██  ██", " ████ "}
	N := []string{"██   ██", "███  ██", "██ █ ██", "██  ███", "██   ██"}
	M := []string{"███   ███", "████ ████", "██ ███ ██", "██  █  ██", "██     ██"}
	I := []string{"██████", "  ██  ", "  ██  ", "  ██  ", "██████"}
	var lines []string
	for i := 0; i < 5; i++ {
		plain := O[i] + "  " + N[i] + "  " + M[i] + "  " + I[i]
		lines = append(lines, gradText(plain))
	}
	return strings.Join(lines, "\n")
}
