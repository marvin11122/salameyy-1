// Package effects provides visual effects for the TUI.
package effects

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	fps = 20
)

// Particle represents a single particle in an effect.
type Particle struct {
	X, Y    float64
	VX, VY  float64
	Life    float64
	MaxLife float64
	Char    rune
	Color   color.Color
}

// SparkleEffect creates sparkle animations for tool completions.
type SparkleEffect struct {
	id        string
	step      atomic.Int64
	particles []Particle
	width     int
	height    int
	active    bool
	colorA    color.Color
	colorB    color.Color
}

// SparkleSettings defines settings for the sparkle effect.
type SparkleSettings struct {
	ID     string
	Width  int
	Height int
	ColorA color.Color
	ColorB color.Color
}

// NewSparkle creates a new sparkle effect.
func NewSparkle(opts SparkleSettings) *SparkleEffect {
	if opts.Width <= 0 {
		opts.Width = 20
	}
	if opts.Height <= 0 {
		opts.Height = 5
	}
	if opts.ColorA == nil {
		opts.ColorA = color.RGBA{R: 255, G: 215, B: 0, A: 255} // Gold
	}
	if opts.ColorB == nil {
		opts.ColorB = color.RGBA{R: 255, G: 255, B: 255, A: 255} // White
	}

	s := &SparkleEffect{
		id:     opts.ID,
		width:  opts.Width,
		height: opts.Height,
		colorA: opts.ColorA,
		colorB: opts.ColorB,
	}

	if s.id == "" {
		s.id = fmt.Sprintf("sparkle-%d", rand.Uint64())
	}

	return s
}

// SparkleStepMsg is a message for sparkle animation steps.
type SparkleStepMsg struct{ ID string }

// Burst creates a burst of particles at the given position.
func (s *SparkleEffect) Burst(x, y int, count int) {
	s.active = true
	s.particles = make([]Particle, 0, count)

	chars := []rune("✦✧★☆✨⭐💫🌟")
	for i := 0; i < count; i++ {
		angle := rand.Float64() * 2 * math.Pi
		speed := 0.5 + rand.Float64()*2.0
		p := Particle{
			X:       float64(x),
			Y:       float64(y),
			VX:      math.Cos(angle) * speed,
			VY:      math.Sin(angle)*speed - 1, // Bias upward
			Life:    1.0,
			MaxLife: 1.0,
			Char:    chars[rand.IntN(len(chars))],
			Color:   s.interpolateColor(rand.Float64()),
		}
		s.particles = append(s.particles, p)
	}
}

// Start starts the sparkle animation.
func (s *SparkleEffect) Start() tea.Cmd {
	return s.Step()
}

// Animate advances the sparkle animation.
func (s *SparkleEffect) Animate(msg SparkleStepMsg) tea.Cmd {
	if msg.ID != s.id || !s.active {
		return nil
	}

	s.step.Add(1)

	// Update particles
	for i := range s.particles {
		p := &s.particles[i]
		p.X += p.VX
		p.Y += p.VY
		p.VY += 0.1  // Gravity
		p.VX *= 0.98 // Friction
		p.Life -= 0.05
	}

	// Remove dead particles
	alive := make([]Particle, 0, len(s.particles))
	for _, p := range s.particles {
		if p.Life > 0 {
			alive = append(alive, p)
		}
	}
	s.particles = alive

	if len(s.particles) == 0 {
		s.active = false
		return nil
	}

	return s.Step()
}

// Render renders the sparkle effect.
func (s *SparkleEffect) Render(width, height int) string {
	if !s.active || len(s.particles) == 0 {
		return ""
	}

	// Create grid
	grid := make([][]string, height)
	for i := range grid {
		grid[i] = make([]string, width)
		for j := range grid[i] {
			grid[i][j] = " "
		}
	}

	// Place particles
	for _, p := range s.particles {
		x := int(p.X)
		y := int(p.Y)
		if x >= 0 && x < width && y >= 0 && y < height {
			intensity := p.Life / p.MaxLife
			r, g, b, _ := p.Color.RGBA()
			c := color.RGBA{
				R: uint8(float64(r>>8) * intensity),
				G: uint8(float64(g>>8) * intensity),
				B: uint8(float64(b>>8) * intensity),
				A: 255,
			}
			grid[y][x] = lipgloss.NewStyle().Foreground(c).Render(string(p.Char))
		}
	}

	var b strings.Builder
	for _, row := range grid {
		b.WriteString(strings.Join(row, ""))
		b.WriteString("\n")
	}

	return b.String()
}

// Step triggers the next animation frame.
func (s *SparkleEffect) Step() tea.Cmd {
	return tea.Tick(time.Second/time.Duration(fps), func(t time.Time) tea.Msg {
		return SparkleStepMsg{ID: s.id}
	})
}

// IsActive returns whether the effect is active.
func (s *SparkleEffect) IsActive() bool {
	return s.active
}

// interpolateColor interpolates between colorA and colorB.
func (s *SparkleEffect) interpolateColor(t float64) color.Color {
	r1, g1, b1, _ := s.colorA.RGBA()
	r2, g2, b2, _ := s.colorB.RGBA()

	return color.RGBA{
		R: uint8(float64(r1>>8)*(1-t) + float64(r2>>8)*t),
		G: uint8(float64(g1>>8)*(1-t) + float64(g2>>8)*t),
		B: uint8(float64(b1>>8)*(1-t) + float64(b2>>8)*t),
		A: 255,
	}
}

// TypewriterEffect creates typewriter-style text reveal animation.
type TypewriterEffect struct {
	id       string
	step     atomic.Int64
	text     string
	position int
	speed    int // Characters per frame
	color    color.Color
}

// TypewriterSettings defines settings for the typewriter effect.
type TypewriterSettings struct {
	ID    string
	Text  string
	Speed int
	Color color.Color
}

// NewTypewriter creates a new typewriter effect.
func NewTypewriter(opts TypewriterSettings) *TypewriterEffect {
	if opts.Speed <= 0 {
		opts.Speed = 2
	}
	if opts.Color == nil {
		opts.Color = color.RGBA{R: 0xcc, G: 0xcc, B: 0xcc, A: 0xff}
	}

	t := &TypewriterEffect{
		id:    opts.ID,
		text:  opts.Text,
		speed: opts.Speed,
		color: opts.Color,
	}

	if t.id == "" {
		t.id = fmt.Sprintf("typewriter-%d", rand.Uint64())
	}

	return t
}

// TypewriterStepMsg is a message for typewriter animation steps.
type TypewriterStepMsg struct{ ID string }

// Start starts the typewriter animation.
func (t *TypewriterEffect) Start() tea.Cmd {
	return t.Step()
}

// Animate advances the typewriter animation.
func (t *TypewriterEffect) Animate(msg TypewriterStepMsg) tea.Cmd {
	if msg.ID != t.id {
		return nil
	}

	t.step.Add(1)
	t.position += t.speed
	if t.position > len(t.text) {
		t.position = len(t.text)
		return nil
	}

	return t.Step()
}

// Render renders the typewriter effect.
func (t *TypewriterEffect) Render() string {
	visible := t.text
	if t.position < len(t.text) {
		visible = t.text[:t.position]
	}

	style := lipgloss.NewStyle().Foreground(t.color)
	rendered := style.Render(visible)

	// Add cursor if still typing
	if t.position < len(t.text) {
		rendered += lipgloss.NewStyle().Foreground(t.color).Render("█")
	}

	return rendered
}

// Step triggers the next animation frame.
func (t *TypewriterEffect) Step() tea.Cmd {
	return tea.Tick(50*time.Millisecond, func(time.Time) tea.Msg {
		return TypewriterStepMsg{ID: t.id}
	})
}

// IsComplete returns whether the typewriter animation is complete.
func (t *TypewriterEffect) IsComplete() bool {
	return t.position >= len(t.text)
}

// Reset resets the typewriter to the beginning.
func (t *TypewriterEffect) Reset() {
	t.position = 0
}

// SetText sets new text for the typewriter.
func (t *TypewriterEffect) SetText(text string) {
	t.text = text
	t.position = 0
}
