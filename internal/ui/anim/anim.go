// Package anim provides an animated spinner.
package anim

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zeebo/xxh3"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/lucasb-eyer/go-colorful"

	"github.com/salamey/salamey/internal/csync"
)

const (
	fps           = 20
	initialChar   = '.'
	labelGap      = " "
	labelGapWidth = 1

	// Periods of ellipsis animation speed in steps.
	//
	// If the FPS is 20 (50 milliseconds) this means that the ellipsis will
	// change every 8 frames (400 milliseconds).
	ellipsisAnimSpeed = 8

	// The maximum amount of time that can pass before a character appears.
	// This is used to create a staggered entrance effect.
	maxBirthOffset = time.Second

	// Number of frames to prerender for the animation. After this number
	// of frames, the animation will loop. This only applies when color
	// cycling is disabled.
	prerenderedFrames = 10

	// Default number of cycling chars.
	defaultNumCyclingChars = 10
)

// Default colors for gradient.
var (
	defaultGradColorA = color.RGBA{R: 0xff, G: 0, B: 0, A: 0xff}
	defaultGradColorB = color.RGBA{R: 0, G: 0, B: 0xff, A: 0xff}
	defaultLabelColor = color.RGBA{R: 0xcc, G: 0xcc, B: 0xcc, A: 0xff}
)

var (
	availableRunes = []rune("0123456789abcdefABCDEF~!@#$£€%^&*()+=_")
	ellipsisFrames = []string{".", "..", "...", ""}
)

// Internal ID management. Used during animating to ensure that frame messages
// are received only by spinner components that sent them.
var lastID int64

func nextID() int {
	return int(atomic.AddInt64(&lastID, 1))
}

// Cache for expensive animation calculations
type animCache struct {
	initialFrames  [][]string
	cyclingFrames  [][]string
	width          int
	labelWidth     int
	label          []string
	ellipsisFrames []string
}

var animCacheMap = csync.NewMap[string, *animCache]()

// settingsHash creates a hash key for the settings to use for caching
func settingsHash(opts Settings) string {
	h := xxh3.New()
	fmt.Fprintf(h, "%d-%s-%v-%v-%v-%t",
		opts.Size, opts.Label, opts.LabelColor, opts.GradColorA, opts.GradColorB, opts.CycleColors)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// StepMsg is a message type used to trigger the next step in the animation.
type StepMsg struct{ ID string }

// Settings defines settings for the animation.
type Settings struct {
	ID          string
	Size        int
	Label       string
	LabelColor  color.Color
	GradColorA  color.Color
	GradColorB  color.Color
	CycleColors bool
}

// Default settings.
const ()

// Anim is a Bubble for an animated spinner.
type Anim struct {
	width            int
	cyclingCharWidth int
	label            *csync.Slice[string]
	labelWidth       int
	labelColor       color.Color
	startTime        time.Time
	birthOffsets     []time.Duration
	initialFrames    [][]string // frames for the initial characters
	initialized      atomic.Bool
	cyclingFrames    [][]string           // frames for the cycling characters
	step             atomic.Int64         // current main frame step
	ellipsisStep     atomic.Int64         // current ellipsis frame step
	ellipsisFrames   *csync.Slice[string] // ellipsis animation frames
	id               string
}

// New creates a new Anim instance with the specified width and label.
func New(opts Settings) *Anim {
	a := &Anim{}
	// Validate settings.
	if opts.Size < 1 {
		opts.Size = defaultNumCyclingChars
	}
	if colorIsUnset(opts.GradColorA) {
		opts.GradColorA = defaultGradColorA
	}
	if colorIsUnset(opts.GradColorB) {
		opts.GradColorB = defaultGradColorB
	}
	if colorIsUnset(opts.LabelColor) {
		opts.LabelColor = defaultLabelColor
	}

	if opts.ID != "" {
		a.id = opts.ID
	} else {
		a.id = fmt.Sprintf("%d", nextID())
	}
	a.startTime = time.Now()
	a.cyclingCharWidth = opts.Size
	a.labelColor = opts.LabelColor

	// Check cache first
	cacheKey := settingsHash(opts)
	cached, exists := animCacheMap.Get(cacheKey)

	if exists {
		// Use cached values
		a.width = cached.width
		a.labelWidth = cached.labelWidth
		a.label = csync.NewSliceFrom(cached.label)
		a.ellipsisFrames = csync.NewSliceFrom(cached.ellipsisFrames)
		a.initialFrames = cached.initialFrames
		a.cyclingFrames = cached.cyclingFrames
	} else {
		// Generate new values and cache them
		a.labelWidth = lipgloss.Width(opts.Label)

		// Total width of anim, in cells.
		a.width = opts.Size
		if opts.Label != "" {
			a.width += labelGapWidth + lipgloss.Width(opts.Label)
		}

		// Render the label
		a.renderLabel(opts.Label)

		// Pre-generate gradient.
		var ramp []color.Color
		numFrames := prerenderedFrames
		if opts.CycleColors {
			ramp = makeGradientRamp(a.width*3, opts.GradColorA, opts.GradColorB, opts.GradColorA, opts.GradColorB)
			numFrames = a.width * 2
		} else {
			ramp = makeGradientRamp(a.width, opts.GradColorA, opts.GradColorB)
		}

		// Pre-render initial characters.
		a.initialFrames = make([][]string, numFrames)
		offset := 0
		for i := range a.initialFrames {
			a.initialFrames[i] = make([]string, a.width+labelGapWidth+a.labelWidth)
			for j := range a.initialFrames[i] {
				if j+offset >= len(ramp) {
					continue // skip if we run out of colors
				}

				var c color.Color
				if j <= a.cyclingCharWidth {
					c = ramp[j+offset]
				} else {
					c = opts.LabelColor
				}

				// Also prerender the initial character with Lip Gloss to avoid
				// processing in the render loop.
				a.initialFrames[i][j] = lipgloss.NewStyle().
					Foreground(c).
					Render(string(initialChar))
			}
			if opts.CycleColors {
				offset++
			}
		}

		// Prerender scrambled rune frames for the animation.
		a.cyclingFrames = make([][]string, numFrames)
		offset = 0
		for i := range a.cyclingFrames {
			a.cyclingFrames[i] = make([]string, a.width)
			for j := range a.cyclingFrames[i] {
				if j+offset >= len(ramp) {
					continue // skip if we run out of colors
				}

				// Also prerender the color with Lip Gloss here to avoid processing
				// in the render loop.
				r := availableRunes[rand.IntN(len(availableRunes))]
				a.cyclingFrames[i][j] = lipgloss.NewStyle().
					Foreground(ramp[j+offset]).
					Render(string(r))
			}
			if opts.CycleColors {
				offset++
			}
		}

		// Cache the results
		labelSlice := make([]string, a.label.Len())
		for i, v := range a.label.Seq2() {
			labelSlice[i] = v
		}
		ellipsisSlice := make([]string, a.ellipsisFrames.Len())
		for i, v := range a.ellipsisFrames.Seq2() {
			ellipsisSlice[i] = v
		}
		cached = &animCache{
			initialFrames:  a.initialFrames,
			cyclingFrames:  a.cyclingFrames,
			width:          a.width,
			labelWidth:     a.labelWidth,
			label:          labelSlice,
			ellipsisFrames: ellipsisSlice,
		}
		animCacheMap.Set(cacheKey, cached)
	}

	// Random assign a birth to each character for a stagged entrance effect.
	a.birthOffsets = make([]time.Duration, a.width)
	for i := range a.birthOffsets {
		a.birthOffsets[i] = time.Duration(rand.N(int64(maxBirthOffset))) * time.Nanosecond
	}

	return a
}

// SetLabel updates the label text and re-renders it.
func (a *Anim) SetLabel(newLabel string) {
	a.labelWidth = lipgloss.Width(newLabel)

	// Update total width
	a.width = a.cyclingCharWidth
	if newLabel != "" {
		a.width += labelGapWidth + a.labelWidth
	}

	// Re-render the label
	a.renderLabel(newLabel)
}

// renderLabel renders the label with the current label color.
func (a *Anim) renderLabel(label string) {
	if a.labelWidth > 0 {
		// Pre-render the label.
		labelRunes := []rune(label)
		a.label = csync.NewSlice[string]()
		for i := range labelRunes {
			rendered := lipgloss.NewStyle().
				Foreground(a.labelColor).
				Render(string(labelRunes[i]))
			a.label.Append(rendered)
		}

		// Pre-render the ellipsis frames which come after the label.
		a.ellipsisFrames = csync.NewSlice[string]()
		for _, frame := range ellipsisFrames {
			rendered := lipgloss.NewStyle().
				Foreground(a.labelColor).
				Render(frame)
			a.ellipsisFrames.Append(rendered)
		}
	} else {
		a.label = csync.NewSlice[string]()
		a.ellipsisFrames = csync.NewSlice[string]()
	}
}

// Width returns the total width of the animation.
func (a *Anim) Width() (w int) {
	w = a.width
	if a.labelWidth > 0 {
		w += labelGapWidth + a.labelWidth

		var widestEllipsisFrame int
		for _, f := range ellipsisFrames {
			fw := lipgloss.Width(f)
			if fw > widestEllipsisFrame {
				widestEllipsisFrame = fw
			}
		}
		w += widestEllipsisFrame
	}
	return w
}

// Start starts the animation.
func (a *Anim) Start() tea.Cmd {
	return a.Step()
}

// Animate advances the animation to the next step.
func (a *Anim) Animate(msg StepMsg) tea.Cmd {
	if msg.ID != a.id {
		return nil
	}

	step := a.step.Add(1)
	if int(step) >= len(a.cyclingFrames) {
		a.step.Store(0)
	}

	if a.initialized.Load() && a.labelWidth > 0 {
		// Manage the ellipsis animation.
		ellipsisStep := a.ellipsisStep.Add(1)
		if int(ellipsisStep) >= ellipsisAnimSpeed*len(ellipsisFrames) {
			a.ellipsisStep.Store(0)
		}
	} else if !a.initialized.Load() && time.Since(a.startTime) >= maxBirthOffset {
		a.initialized.Store(true)
	}
	return a.Step()
}

// Render renders the current state of the animation.
func (a *Anim) Render() string {
	var b strings.Builder
	step := int(a.step.Load())
	for i := range a.width {
		switch {
		case !a.initialized.Load() && i < len(a.birthOffsets) && time.Since(a.startTime) < a.birthOffsets[i]:
			// Birth offset not reached: render initial character.
			b.WriteString(a.initialFrames[step][i])
		case i < a.cyclingCharWidth:
			// Render a cycling character.
			b.WriteString(a.cyclingFrames[step][i])
		case i == a.cyclingCharWidth:
			// Render label gap.
			b.WriteString(labelGap)
		case i > a.cyclingCharWidth:
			// Label.
			if labelChar, ok := a.label.Get(i - a.cyclingCharWidth - labelGapWidth); ok {
				b.WriteString(labelChar)
			}
		}
	}
	// Render animated ellipsis at the end of the label if all characters
	// have been initialized.
	if a.initialized.Load() && a.labelWidth > 0 {
		ellipsisStep := int(a.ellipsisStep.Load())
		if ellipsisFrame, ok := a.ellipsisFrames.Get(ellipsisStep / ellipsisAnimSpeed); ok {
			b.WriteString(ellipsisFrame)
		}
	}

	return b.String()
}

// Step is a command that triggers the next step in the animation.
func (a *Anim) Step() tea.Cmd {
	return tea.Tick(time.Second/time.Duration(fps), func(t time.Time) tea.Msg {
		return StepMsg{ID: a.id}
	})
}

// makeGradientRamp() returns a slice of colors blended between the given keys.
// Blending is done as Hcl to stay in gamut.
func makeGradientRamp(size int, stops ...color.Color) []color.Color {
	if len(stops) < 2 {
		return nil
	}

	points := make([]colorful.Color, len(stops))
	for i, k := range stops {
		points[i], _ = colorful.MakeColor(k)
	}

	numSegments := len(stops) - 1
	if numSegments == 0 {
		return nil
	}
	blended := make([]color.Color, 0, size)

	// Calculate how many colors each segment should have.
	segmentSizes := make([]int, numSegments)
	baseSize := size / numSegments
	remainder := size % numSegments

	// Distribute the remainder across segments.
	for i := range numSegments {
		segmentSizes[i] = baseSize
		if i < remainder {
			segmentSizes[i]++
		}
	}

	// Generate colors for each segment.
	for i := range numSegments {
		c1 := points[i]
		c2 := points[i+1]
		segmentSize := segmentSizes[i]

		for j := range segmentSize {
			if segmentSize == 0 {
				continue
			}
			t := float64(j) / float64(segmentSize)
			c := c1.BlendHcl(c2, t)
			blended = append(blended, c)
		}
	}

	return blended
}

func colorIsUnset(c color.Color) bool {
	if c == nil {
		return true
	}
	_, _, _, a := c.RGBA()
	return a == 0
}

// PulseAnim provides a pulsing glow animation effect.
type PulseAnim struct {
	id           string
	step         atomic.Int64
	width        int
	label        string
	labelColor   color.Color
	glowColor    color.Color
	intensity    float64 // Current glow intensity (0.0 to 1.0)
	maxIntensity float64
	minIntensity float64
	pulseSpeed   float64 // How fast the pulse animates
}

// PulseSettings defines settings for the pulse animation.
type PulseSettings struct {
	ID           string
	Width        int
	Label        string
	LabelColor   color.Color
	GlowColor    color.Color
	MaxIntensity float64
	MinIntensity float64
	PulseSpeed   float64
}

// NewPulse creates a new PulseAnim instance.
func NewPulse(opts PulseSettings) *PulseAnim {
	p := &PulseAnim{}

	if opts.Width < 1 {
		opts.Width = defaultNumCyclingChars
	}
	if colorIsUnset(opts.LabelColor) {
		opts.LabelColor = defaultLabelColor
	}
	if colorIsUnset(opts.GlowColor) {
		opts.GlowColor = color.RGBA{R: 0x00, G: 0xff, B: 0xff, A: 0xff} // Cyan default
	}
	if opts.MaxIntensity <= 0 {
		opts.MaxIntensity = 1.0
	}
	if opts.MinIntensity < 0 {
		opts.MinIntensity = 0.0
	}
	if opts.PulseSpeed <= 0 {
		opts.PulseSpeed = 2.0 // Pulses per second
	}

	if opts.ID != "" {
		p.id = opts.ID
	} else {
		p.id = fmt.Sprintf("pulse-%d", nextID())
	}

	p.width = opts.Width
	p.label = opts.Label
	p.labelColor = opts.LabelColor
	p.glowColor = opts.GlowColor
	p.maxIntensity = opts.MaxIntensity
	p.minIntensity = opts.MinIntensity
	p.pulseSpeed = opts.PulseSpeed
	p.intensity = opts.MinIntensity

	return p
}

// PulseStepMsg is a message type used to trigger the next step in the pulse animation.
type PulseStepMsg struct{ ID string }

// Start starts the pulse animation.
func (p *PulseAnim) Start() tea.Cmd {
	return p.Step()
}

// Animate advances the pulse animation to the next step.
func (p *PulseAnim) Animate(msg PulseStepMsg) tea.Cmd {
	if msg.ID != p.id {
		return nil
	}

	// Calculate pulse intensity using sine wave
	step := p.step.Add(1)
	t := float64(step) / float64(fps)                          // Time in seconds
	pulseValue := (math.Sin(2*math.Pi*p.pulseSpeed*t) + 1) / 2 // Normalize to 0-1
	p.intensity = p.minIntensity + (p.maxIntensity-p.minIntensity)*pulseValue

	return p.Step()
}

// Render renders the current state of the pulse animation.
func (p *PulseAnim) Render() string {
	var b strings.Builder

	// Get base color components
	r, g, b2, a := p.glowColor.RGBA()
	// Convert from 16-bit to 8-bit
	r8 := uint8(r >> 8)
	g8 := uint8(g >> 8)
	b8 := uint8(b2 >> 8)
	a8 := uint8(a >> 8)

	// Render pulsing glow effect
	for i := 0; i < p.width; i++ {
		// Calculate local intensity with slight variation
		localIntensity := p.intensity * (0.8 + 0.2*math.Sin(float64(i)/float64(p.width)*math.Pi))

		// Interpolate color based on intensity
		r := uint8(float64(r8) * localIntensity)
		g := uint8(float64(g8) * localIntensity)
		ba := uint8(float64(a8) * localIntensity)

		glowColor := color.RGBA{R: r, G: g, B: b8, A: ba}
		rendered := lipgloss.NewStyle().
			Foreground(glowColor).
			Render("█")
		b.WriteString(rendered)
	}

	// Render label if present
	if p.label != "" {
		b.WriteString(labelGap)
		labelRendered := lipgloss.NewStyle().
			Foreground(p.labelColor).
			Render(p.label)
		b.WriteString(labelRendered)
	}

	return b.String()
}

// Step is a command that triggers the next step in the pulse animation.
func (p *PulseAnim) Step() tea.Cmd {
	return tea.Tick(time.Second/time.Duration(fps), func(t time.Time) tea.Msg {
		return PulseStepMsg{ID: p.id}
	})
}

// WaveAnim provides a wave animation effect for progress indication.
type WaveAnim struct {
	id         string
	step       atomic.Int64
	width      int
	label      string
	labelColor color.Color
	waveColor  color.Color
	amplitude  float64 // Wave height
	frequency  float64 // Wave frequency
	progress   float64 // Current progress (0.0 to 1.0)
	waveType   string  // "sine", "triangle", "square"
}

// WaveSettings defines settings for the wave animation.
type WaveSettings struct {
	ID         string
	Width      int
	Label      string
	LabelColor color.Color
	WaveColor  color.Color
	Amplitude  float64
	Frequency  float64
	Progress   float64
	WaveType   string
}

// NewWave creates a new WaveAnim instance.
func NewWave(opts WaveSettings) *WaveAnim {
	w := &WaveAnim{}

	if opts.Width < 1 {
		opts.Width = defaultNumCyclingChars
	}
	if colorIsUnset(opts.LabelColor) {
		opts.LabelColor = defaultLabelColor
	}
	if colorIsUnset(opts.WaveColor) {
		opts.WaveColor = color.RGBA{R: 0x00, G: 0xff, B: 0x00, A: 0xff} // Green default
	}
	if opts.Amplitude <= 0 {
		opts.Amplitude = 0.5
	}
	if opts.Frequency <= 0 {
		opts.Frequency = 1.0
	}
	if opts.Progress < 0 {
		opts.Progress = 0.0
	} else if opts.Progress > 1.0 {
		opts.Progress = 1.0
	}
	if opts.WaveType == "" {
		opts.WaveType = "sine"
	}

	if opts.ID != "" {
		w.id = opts.ID
	} else {
		w.id = fmt.Sprintf("wave-%d", nextID())
	}

	w.width = opts.Width
	w.label = opts.Label
	w.labelColor = opts.LabelColor
	w.waveColor = opts.WaveColor
	w.amplitude = opts.Amplitude
	w.frequency = opts.Frequency
	w.progress = opts.Progress
	w.waveType = opts.WaveType

	return w
}

// WaveStepMsg is a message type used to trigger the next step in the wave animation.
type WaveStepMsg struct{ ID string }

// Start starts the wave animation.
func (w *WaveAnim) Start() tea.Cmd {
	return w.Step()
}

// Animate advances the wave animation to the next step.
func (w *WaveAnim) Animate(msg WaveStepMsg) tea.Cmd {
	if msg.ID != w.id {
		return nil
	}

	w.step.Add(1)
	return w.Step()
}

// SetProgress updates the progress value for the wave animation.
func (w *WaveAnim) SetProgress(progress float64) {
	if progress < 0 {
		progress = 0.0
	} else if progress > 1.0 {
		progress = 1.0
	}
	w.progress = progress
}

// Render renders the current state of the wave animation.
func (w *WaveAnim) Render() string {
	var b strings.Builder
	step := int(w.step.Load())
	t := float64(step) / float64(fps) // Time in seconds

	// Calculate how many characters to fill based on progress
	filledChars := int(w.progress * float64(w.width))

	// Get base color components
	r, g, b2, a := w.waveColor.RGBA()
	// Convert from 16-bit to 8-bit
	r8 := uint8(r >> 8)
	g8 := uint8(g >> 8)
	b8 := uint8(b2 >> 8)
	a8 := uint8(a >> 8)

	for i := 0; i < w.width; i++ {
		var waveValue float64

		// Calculate wave value based on position and time
		phase := float64(i)/float64(w.width)*2*math.Pi*w.frequency + t*2*math.Pi
		switch w.waveType {
		case "triangle":
			// Triangle wave: (2/π) * arcsin(sin(x))
			waveValue = (2 / math.Pi) * math.Asin(math.Sin(phase))
			waveValue = (waveValue + 1) / 2 // Normalize to 0-1
		case "square":
			// Square wave
			if math.Sin(phase) >= 0 {
				waveValue = 1.0
			} else {
				waveValue = 0.0
			}
		default: // "sine"
			// Sine wave
			waveValue = (math.Sin(phase) + 1) / 2 // Normalize to 0-1
		}

		// Apply amplitude
		waveValue = waveValue * w.amplitude

		// Determine if this position should be filled based on progress
		if i < filledChars {
			// Filled portion - show wave effect
			intensity := 0.5 + 0.5*waveValue // Scale to 0.5-1.0 range
			r := uint8(float64(r8) * intensity)
			g := uint8(float64(g8) * intensity)
			ba := uint8(float64(a8) * intensity)

			waveColor := color.RGBA{R: r, G: g, B: b8, A: ba}
			rendered := lipgloss.NewStyle().
				Foreground(waveColor).
				Render("▓")
			b.WriteString(rendered)
		} else {
			// Unfilled portion - show dimmer wave
			intensity := 0.2 + 0.1*waveValue // Scale to 0.2-0.3 range
			r := uint8(float64(r8) * intensity)
			g := uint8(float64(g8) * intensity)
			ba := uint8(float64(a8) * intensity)

			dimColor := color.RGBA{R: r, G: g, B: b8, A: ba}
			rendered := lipgloss.NewStyle().
				Foreground(dimColor).
				Render("░")
			b.WriteString(rendered)
		}
	}

	// Render label if present
	if w.label != "" {
		b.WriteString(labelGap)
		labelRendered := lipgloss.NewStyle().
			Foreground(w.labelColor).
			Render(w.label)
		b.WriteString(labelRendered)
	}

	return b.String()
}

// Step is a command that triggers the next step in the wave animation.
func (w *WaveAnim) Step() tea.Cmd {
	return tea.Tick(time.Second/time.Duration(fps), func(t time.Time) tea.Msg {
		return WaveStepMsg{ID: w.id}
	})
}
